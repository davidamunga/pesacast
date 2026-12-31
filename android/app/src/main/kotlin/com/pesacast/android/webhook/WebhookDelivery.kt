package com.pesacast.android.webhook

import android.util.Log
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull
import java.io.IOException
import java.util.UUID

private const val TAG = "WebhookDelivery"

/** What the sender needs to know to deliver. [token] and [secret] are optional. */
data class WebhookConfig(
    val enabled: Boolean,
    val url: String,
    val token: String? = null,
    val secret: String? = null,
    /** Per-install identifier sent as `device_id` (see [DeviceId]). */
    val deviceId: String = "",
) {
    /** The same configuration with [id] as the device id, unless it already has one. */
    fun withDeviceIdIfMissing(id: String): WebhookConfig = if (deviceId.isBlank()) copy(deviceId = id) else this
}

data class WebhookStatus(
    val pending: Int = 0,
    val lastSuccessAt: Long? = null,
    val lastError: String? = null,
    /** True while delivery is stopped waiting for the user to fix something (bad credential or URL). */
    val paused: Boolean = false,
    /** When the current run of failures started, and when the next attempt is due. Null if there is none. */
    val failingSince: Long? = null,
    val nextTryAt: Long? = null,
)

sealed class TestResult {
    data class Success(val httpCode: Int, val wantsCheckIns: Boolean = false) : TestResult()
    data class Failure(val message: String) : TestResult()
}

/**
 * Delivers queued transactions to the webhook, one at a time and in order (ADR-0013).
 *
 * Semantics: at-least-once. 2xx removes the item. Network errors, 5xx, redirects (never followed)
 * and the 4xx in [mayPass] retry with exponential backoff. 401/403 or a disallowed URL pause delivery
 * and keep the queue. Other 4xx drop that item and record the error. A [kick] retries immediately.
 */
class WebhookDelivery(
    private val queue: WebhookQueue,
    private val config: () -> WebhookConfig?,
    private val poster: HttpPoster,
    private val scope: CoroutineScope,
    private val clock: () -> Long = System::currentTimeMillis,
    private val validateUrl: (String) -> String? = WebhookUrl::validate,
    private val backoffMs: (attempts: Int) -> Long = ::defaultBackoffMs,
    /** Told the idempotency key of each item that leaves the queue, and whether the server accepted it. */
    private val onFinished: (key: String, accepted: Boolean) -> Unit = { _, _ -> },
    /** Told after each answer that accepted something whether the server wants check-ins (ADR-0045). */
    private val onAccepted: (wantsCheckIns: Boolean) -> Unit = {},
) {
    private val wake = Channel<Unit>(Channel.CONFLATED)
    private val _status = MutableStateFlow(WebhookStatus(pending = queue.size()))
    val status: StateFlow<WebhookStatus> = _status.asStateFlow()
    private var worker: kotlinx.coroutines.Job? = null

    /** When the server last accepted anything from this run of the app, or null. */
    @Volatile var lastContactAt: Long? = null
        private set

    private sealed class Outcome {
        data object Delivered : Outcome()
        data class Retry(val reason: String) : Outcome()
        data class Pause(val reason: String) : Outcome()
        data class Drop(val reason: String) : Outcome()
    }

    /** Persists [txnJson] and wakes the worker. No-op while the webhook is disabled. */
    fun enqueue(txnJson: String) = enqueueAll(listOf(txnJson))

    /** The same for several, in this order. */
    fun enqueueAll(txnJsons: List<String>) {
        val cfg = config()
        if (cfg == null || !cfg.enabled) return
        queue.addAll(
            txnJsons.map {
                val key = WebhookPayload.idempotencyKey(it) ?: UUID.randomUUID().toString()
                QueuedWebhook(UUID.randomUUID().toString(), key, it, clock())
            },
        )
        publish()
        kick()
    }

    /** Starts the worker if needed and makes it retry now (new item, network back, settings changed). */
    @Synchronized fun kick() {
        // Signal first: a freshly started worker discards wake-ups that predate its first attempt,
        // so signalling after launch could leave a stale one behind and cause an immediate second
        // attempt after a pause or retry wait.
        wake.trySend(Unit)
        if (worker?.isActive != true) worker = scope.launch { run() }
    }

    /** Forgets problems with an earlier address or token, and tries what is waiting with the new one. */
    fun settingsChanged() {
        _status.value = WebhookStatus(pending = queue.size())
        kick()
    }

    /**
     * Tells the server that this phone still works. Blocking. False if it did not get through, which
     * needs no other try: the server notices when several in a row are missing.
     */
    fun checkIn(phone: PhoneState): Boolean {
        val cfg = config()?.takeIf { it.enabled && validateUrl(it.url) == null } ?: return false
        val now = clock()
        val body = WebhookPayload.checkIn(cfg.deviceId, phone, queue.size())
        val response = try {
            poster.post(cfg.url.trim(), headers(cfg, "test-check-in-$now", body, now), body)
        } catch (_: IOException) {
            return false
        }
        if (response.code !in 200..299) return false
        accepted(response.wantsCheckIns)
        // It answers, so what waits for the next try can go now.
        if (queue.size() > 0) kick()
        return true
    }

    /** The server took something. Also for a test, which is sent from elsewhere. */
    fun accepted(wantsCheckIns: Boolean) {
        lastContactAt = clock()
        onAccepted(wantsCheckIns)
    }

    /** Drops everything still waiting, because the user removed the server it was meant for. */
    fun discardAll() {
        queue.clear()
        _status.value = WebhookStatus()
    }

    private suspend fun run() {
        while (scope.isActive) {
            val cfg = config()
            if (cfg == null || !cfg.enabled) {
                publish(paused = false)
                wake.receive()
                continue
            }
            queue.purgeExpired()
            val item = queue.peek()
            if (item == null) {
                publish()
                wake.receive()
                continue
            }
            // Discard wake-ups that arrived before this attempt; one that arrives *during* it still
            // cuts the next wait short.
            wake.tryReceive()
            when (val outcome = attempt(item, cfg)) {
                Outcome.Delivered -> {
                    queue.remove(item.id)
                    onFinished(item.key, true)
                    _status.value = _status.value.copy(
                        pending = queue.size(), lastSuccessAt = clock(), lastError = null, paused = false,
                        failingSince = null, nextTryAt = null,
                    )
                }
                is Outcome.Drop -> {
                    Log.w(TAG, "Dropping a transaction: ${outcome.reason}")
                    queue.remove(item.id)
                    onFinished(item.key, false)
                    // The server did answer, so this is not an outage.
                    _status.value = _status.value.copy(
                        pending = queue.size(), lastError = outcome.reason, paused = false, failingSince = null, nextTryAt = null,
                    )
                }
                is Outcome.Pause -> {
                    _status.value = _status.value.copy(pending = queue.size(), lastError = outcome.reason, paused = true, nextTryAt = null)
                    wake.receive() // until the user changes settings or kicks
                }
                is Outcome.Retry -> {
                    queue.recordAttempt(item.id)
                    val wait = backoffMs(item.attempts + 1)
                    val at = clock()
                    _status.value = _status.value.copy(
                        pending = queue.size(), lastError = outcome.reason, paused = false,
                        failingSince = _status.value.failingSince ?: at, nextTryAt = at + wait,
                    )
                    // A kick (network back, settings changed) cuts the wait short.
                    withTimeoutOrNull(wait) { wake.receive() }
                }
            }
        }
    }

    private fun attempt(item: QueuedWebhook, cfg: WebhookConfig): Outcome {
        val url = cfg.url.trim()
        validateUrl(url)?.let { return Outcome.Pause(it) }
        val body = try {
            WebhookPayload.transaction(item.json, cfg.deviceId)
        } catch (e: Exception) {
            return Outcome.Drop("Unreadable queued transaction")
        }
        return try {
            val response = poster.post(url, headers(cfg, item.key, body, clock()), body)
            when (val code = response.code) {
                in 200..299 -> Outcome.Delivered.also { accepted(response.wantsCheckIns) }
                401, 403 -> Outcome.Pause(describe(response))
                in 300..399 -> Outcome.Retry("The server redirected (HTTP $code); redirects are not followed")
                else -> if (code >= 500 || mayPass(code)) Outcome.Retry(describe(response)) else Outcome.Drop(describe(response))
            }
        } catch (e: IOException) {
            Outcome.Retry("Could not reach the server: ${e.javaClass.simpleName}")
        }
    }

    private fun publish(paused: Boolean = _status.value.paused) {
        _status.value = _status.value.copy(pending = queue.size(), paused = paused)
    }

    companion object {
        /**
         * Refusals that are about the address or the moment, not about the payment: a tunnel that is
         * off answers 404, for example (ADR-0037). The server's webhooks use the same list.
         */
        private fun mayPass(code: Int) = code in setOf(404, 405, 408, 410, 425, 429)

        /** Sends a payload with no transaction to check a URL, token and secret, saved or not. Blocking. */
        fun sendTest(
                cfg: WebhookConfig,
            poster: HttpPoster,
            now: Long = System.currentTimeMillis(),
            validateUrl: (String) -> String? = WebhookUrl::validate,
        ): TestResult {
            validateUrl(cfg.url)?.let { return TestResult.Failure(it) }
            val body = WebhookPayload.test(cfg.deviceId)
            return try {
                val response = poster.post(cfg.url.trim(), headers(cfg, "test-$now", body, now), body)
                if (response.code in 200..299) TestResult.Success(response.code, response.wantsCheckIns)
                else TestResult.Failure(describe(response))
            } catch (e: IOException) {
                TestResult.Failure("Could not reach the server: ${e.javaClass.simpleName}")
            }
        }

        private fun headers(cfg: WebhookConfig, key: String, body: ByteArray, now: Long): Map<String, String> {
            val timestamp = now / 1000
            val headers = linkedMapOf(
                "Content-Type" to "application/json",
                "User-Agent" to "PesaCast-Android",
                "Idempotency-Key" to key,
                "X-PesaCast-Timestamp" to timestamp.toString(),
            )
            cfg.deviceId.takeIf { it.isNotBlank() }?.let { headers["X-PesaCast-Device-Id"] = it }
            cfg.token?.takeIf { it.isNotBlank() }?.let { headers["Authorization"] = "Bearer $it" }
            cfg.secret?.takeIf { it.isNotBlank() }?.let {
                headers["X-PesaCast-Signature"] = WebhookSigner.sign(it, timestamp, body)
            }
            return headers
        }

        /** What to tell the user. 401 means bad credentials; 403 is a refusal, which may come from a proxy. */
        private fun describe(response: HttpResponse): String {
            val base = when (response.code) {
                401 -> "The server rejected the credentials (HTTP 401)"
                403 -> "The server refused the request (HTTP 403)"
                else -> "The server answered HTTP ${response.code}"
            }
            return if (response.snippet.isBlank()) base else "$base: ${response.snippet}"
        }
    }
}

/** 5 s, doubling per failed attempt, capped at 15 minutes. */
fun defaultBackoffMs(attempts: Int): Long {
    val exponent = (attempts - 1).coerceIn(0, 10)
    return minOf(5_000L shl exponent, 15 * 60 * 1000L)
}
