package com.pesacast.android.webhook

import android.content.SharedPreferences
import androidx.core.content.edit
import com.google.gson.Gson
import com.pesacast.android.payments.Destination
import com.pesacast.android.payments.DeliveryState
import com.pesacast.android.payments.NotSentReason
import com.pesacast.android.payments.Payment
import com.pesacast.android.payments.PaymentStore
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.flatMapLatest
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.job
import java.io.File
import java.util.UUID

/** One of the user's servers, with settings, a queue and a sender of its own. */
class Server(
    val id: String,
    val settings: WebhookSettings,
    val delivery: WebhookDelivery,
    private val scope: CoroutineScope,
) {
    val destination = Destination(id)

    val wantsCheckIns: Boolean get() = settings.enabled && settings.wantsCheckIns

    internal fun stop() = scope.cancel()
}

/**
 * The servers that this phone sends payments to (ADR-0034). Each has its own files, so a server that
 * is down or removed cannot affect another one.
 *
 * The server from before there could be several is [FIRST]. It keeps the files it always had, so
 * nothing has to be converted.
 */
class Servers(
    private val preferences: (name: String) -> SharedPreferences,
    private val files: File,
    private val cipher: SecretCipher,
    private val poster: HttpPoster,
    private val scope: CoroutineScope,
    private val payments: PaymentStore,
    private val deviceId: () -> String,
    private val validateUrl: (String) -> String? = WebhookUrl::validate,
    /** Told when a server starts or stops asking for check-ins. */
    private val onCheckInsChanged: () -> Unit = {},
) {
    private val list = preferences("pesacast_servers")
    private val _all = MutableStateFlow(savedIds().map(::open))

    /** In the order in which they were added. */
    val all: StateFlow<List<Server>> = _all.asStateFlow()

    /** True if at least one server is switched on. */
    val anyOn: Boolean get() = all.value.any { it.settings.enabled }

    /** True if at least one server that is on asked for check-ins (ADR-0045). */
    val anyWantsCheckIns: Boolean get() = all.value.any { it.wantsCheckIns }

    val canAdd: Boolean get() = all.value.size < MAX

    fun find(id: String?): Server? = all.value.firstOrNull { it.id == id }

    /** The servers with what their senders last reported, again whenever any of it changes. */
    @OptIn(ExperimentalCoroutinesApi::class)
    fun statuses(): Flow<List<Pair<Server, WebhookStatus>>> = all.flatMapLatest { servers ->
        if (servers.isEmpty()) flowOf(emptyList()) // combining nothing would never emit
        else combine(servers.map { it.delivery.status }) { statuses -> servers.zip(statuses) }
    }

    /** Another server than [exceptId] that already gets payments with this address and token. */
    fun same(url: String, token: String, exceptId: String?): Server? = all.value.firstOrNull {
        it.id != exceptId && it.settings.url == url.trim() && it.settings.token.trim() == token.trim()
    }

    /** The server that settings sent from a computer are for, or null if they add a new one. */
    fun withAddress(url: String, token: String): Server? =
        same(url, token, exceptId = null) ?: all.value.firstOrNull { it.settings.url == url.trim() }

    /** Adds a server that is still switched off. Null if there are already [MAX]. */
    @Synchronized
    fun add(name: String, url: String, token: String, secret: String): Server? {
        if (!canAdd) return null
        val server = open("server-" + UUID.randomUUID())
        // Before it is on the list, so a server without an address can never show up.
        server.settings.save(name, url, token, secret)
        commit(all.value + server)
        return server
    }

    /** Forgets a server and its credentials, and drops what waited for it. */
    @Synchronized
    fun remove(id: String) {
        val server = find(id) ?: return
        server.settings.clear()
        commit(all.value - server)
        server.stop()
        server.delivery.discardAll()
        queueFile(id).delete()
        payments.giveUp(server.destination, NotSentReason.TurnedOff)
    }

    /** Tries again now, for example because the network is back. */
    fun kick() = all.value.forEach { if (it.settings.enabled) it.delivery.kick() }

    /** The servers to check in with, except those that took something in the last [recentMs]. */
    fun toCheckIn(recentMs: Long, now: Long = System.currentTimeMillis()): List<Server> = all.value.filter {
        it.wantsCheckIns && (it.delivery.lastContactAt?.let { at -> now - at >= recentMs } ?: true)
    }

    /**
     * Queues every payment in the history that was given up on for this server again, oldest first.
     * Receivers drop repeats by reference and time.
     */
    fun sendUnsent(id: String) {
        val server = find(id)?.takeIf { it.settings.enabled } ?: return
        val unsent = payments.inState(server.destination, DeliveryState.NotSent)
        payments.markWaiting(unsent.mapTo(mutableSetOf()) { it.key }, server.destination)
        server.delivery.enqueueAll(unsent.map { Gson().toJson(it.txn) })
    }

    private fun commit(servers: List<Server>) {
        list.edit(commit = true) { putString(KEY_IDS, servers.joinToString(",") { it.id }) }
        _all.value = servers
    }

    private fun savedIds(): List<String> {
        val saved = list.getString(KEY_IDS, null)
            ?: return if (settings(FIRST).url.isBlank()) emptyList() else listOf(FIRST)
        return saved.split(',').filter { it.isNotEmpty() }
    }

    private fun settings(id: String) =
        WebhookSettings(preferences(if (id == FIRST) "pesacast_webhook" else "pesacast_webhook_$id"), cipher)

    private fun queueFile(id: String) = File(files, if (id == FIRST) "webhook-queue.json" else "webhook-queue-$id.json")

    private fun open(id: String): Server {
        val destination = Destination(id)
        val settings = settings(id)
        val own = CoroutineScope(scope.coroutineContext + SupervisorJob(scope.coroutineContext.job))
        val queue = WebhookQueue(
            queueFile(id),
            onDiscarded = { payments.markNotSent(it.key, destination, NotSentReason.Expired) },
        )
        // What the history says is waiting must be in the queue. It is not if the app was stopped
        // between writing the two files, or if the queue's file could not be read.
        queue.addAll(payments.inState(destination, DeliveryState.Waiting).mapNotNull(::queued))
        val delivery = WebhookDelivery(
            queue = queue,
            config = { settings.config()?.copy(deviceId = deviceId()) },
            poster = poster,
            scope = own,
            validateUrl = validateUrl,
            onFinished = { key, accepted ->
                if (accepted) payments.markSent(key, destination)
                else payments.markNotSent(key, destination, NotSentReason.Refused)
            },
            onAccepted = { wanted ->
                if (wanted != settings.wantsCheckIns) {
                    settings.wantsCheckIns = wanted
                    onCheckInsChanged()
                }
            },
        )
        return Server(id, settings, delivery, own)
    }

    /** Null if it has no code or time to recognise it by, since it could then be sent again and again. */
    private fun queued(payment: Payment): QueuedWebhook? {
        val json = Gson().toJson(payment.txn)
        val key = WebhookPayload.idempotencyKey(json) ?: return null
        return QueuedWebhook(UUID.randomUUID().toString(), key, json, payment.receivedAt)
    }

    companion object {
        const val MAX = 5

        /** Also the word that the payment history used when there was only one server. */
        const val FIRST = "Server"

        private const val KEY_IDS = "ids"
    }
}
