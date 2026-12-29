package com.pesacast.android.transport

import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.content.ContextCompat
import android.util.Log
import com.google.gson.Gson
import com.pesacast.android.model.MpesaTransaction
import com.pesacast.android.payments.Destination
import com.pesacast.android.payments.NotSentReason
import com.pesacast.android.payments.PaymentStore
import com.pesacast.android.setup.TestReport
import com.pesacast.android.util.PermissionPlan
import com.pesacast.android.util.PreferencesManager
import com.pesacast.android.webhook.DeviceId
import com.pesacast.android.webhook.TestResult
import com.pesacast.android.webhook.UrlConnectionPoster
import com.pesacast.android.webhook.WebhookConfig
import com.pesacast.android.webhook.WebhookDelivery
import com.pesacast.android.webhook.WebhookPayload
import com.pesacast.android.webhook.WebhookQueue
import com.pesacast.android.webhook.WebhookSettings
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch

private const val TAG = "TransportManager"

/** Told by a desktop link whether each transaction's JSON went out or was given up on. */
interface DeliveryListener {
    fun sent(json: String)
    fun lost(json: String)
}

/** A desktop that has not connected for this long is not reported as missing. */
private const val DESKTOP_IN_USE_MS = 7L * 24 * 60 * 60 * 1000

/** Combined connection state across BLE and WiFi transports. */
sealed class TransportState {
    data object Disconnected : TransportState()
    data object Connecting : TransportState()
    data class Connected(val deviceCount: Int = 1) : TransportState()
}

/**
 * Manages both the [BleTransport] and [WifiTransport].
 *
 * Both run only while mirroring is enabled; WiFi also needs [PreferencesManager.wifiEnabled]. They
 * report connection state independently; [combinedState] merges them so the UI reflects the overall picture. [sendTransaction] fans out to all active transports.
 */
class TransportManager(private val context: Context) {

    private val prefs = PreferencesManager(context)
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)

    /** Payment history, updated here as deliveries succeed or fail (ADR-0016). */
    val payments = PaymentStore.getInstance(context)

    private val desktopListener = object : DeliveryListener {
        override fun sent(json: String) {
            WebhookPayload.idempotencyKey(json)?.let { payments.markSent(it, Destination.Desktop) }
        }

        override fun lost(json: String) {
            WebhookPayload.idempotencyKey(json)?.let {
                payments.markNotSent(it, Destination.Desktop, NotSentReason.Interrupted)
            }
        }
    }

    val ble = BleTransport(context).also { it.listener = desktopListener }
    val wifi = WifiTransport(context).also { it.listener = desktopListener }

    /** Optional HTTPS webhook sink, independent of the desktop transports (ADR-0013). */
    val webhookSettings = WebhookSettings(context)
    val deviceId = DeviceId(context)
    val webhook = WebhookDelivery(
        queue = WebhookQueue(
            File(context.filesDir, "webhook-queue.json"),
            onDiscarded = { payments.markNotSent(it.key, Destination.Server, NotSentReason.Expired) },
        ),
        config = ::currentWebhookConfig,
        poster = UrlConnectionPoster(),
        scope = scope,
        onFinished = { key, accepted ->
            if (accepted) payments.markSent(key, Destination.Server)
            else payments.markNotSent(key, Destination.Server, NotSentReason.Refused)
        },
    )

    /**
     * Merged state: Connected if any transport has clients, Connecting if any transport is
     * advertising/listening but no clients yet, Disconnected otherwise.
     */
    val combinedState: StateFlow<TransportState> = combine(ble.state, wifi.state) { b, w ->
        val bleCount  = (b as? TransportState.Connected)?.deviceCount ?: 0
        val wifiCount = (w as? TransportState.Connected)?.deviceCount ?: 0
        val total = bleCount + wifiCount
        when {
            total > 0 -> TransportState.Connected(total)
            b is TransportState.Connecting || w is TransportState.Connecting -> TransportState.Connecting
            else -> TransportState.Disconnected
        }
    }.stateIn(scope, SharingStarted.Eagerly, TransportState.Disconnected)

    init {
        scope.launch {
            var wasConnected = false
            combinedState.collect { state ->
                val connected = state is TransportState.Connected
                // Not after the user switched computers off: removing them must stay forgotten.
                if (connected || (wasConnected && prefs.mirroringEnabled)) prefs.desktopLastConnectedAt = System.currentTimeMillis()
                wasConnected = connected
            }
        }
    }

    /** True if a desktop is connected or was recently, so a payment that does not reach it matters. */
    fun desktopInUse(): Boolean = prefs.mirroringEnabled && (
        combinedState.value is TransportState.Connected ||
            System.currentTimeMillis() - prefs.desktopLastConnectedAt < DESKTOP_IN_USE_MS
        )

    private fun grantedPermissions(): Set<String> =
        PermissionPlan.bluetoothPermissions(Build.VERSION.SDK_INT)
            .filter { ContextCompat.checkSelfPermission(context, it) == PackageManager.PERMISSION_GRANTED }
            .toSet()

    // MARK: - Lifecycle

    /**
     * Safe to call again while running (the activity does, on every resume): a live desktop link is
     * left alone, because restarting it would disconnect the desktop and drop what waits for it.
     */
    fun start() {
        if (prefs.mirroringEnabled) startDesktopLinks()
        // Deliver anything left in the webhook queue from before a restart or reboot.
        if (webhookSettings.enabled) webhook.kick()
    }

    private fun startDesktopLinks() {
        if (ble.state.value is TransportState.Connected) {
            Log.d(TAG, "BLE already connected")
        } else if (PermissionPlan.evaluate(grantedPermissions(), Build.VERSION.SDK_INT).bluetoothGranted) {
            Log.i(TAG, "Starting BLE transport")
            ble.start()
        } else {
            // Without Bluetooth permissions the BLE APIs throw SecurityException; keep the rest running.
            Log.w(TAG, "Bluetooth permissions not granted: BLE transport not started")
        }
        if (!prefs.wifiEnabled || wifi.state.value is TransportState.Disconnected) applyWifiSettings()
    }

    /** True once a computer has connected or WiFi was switched on for one. */
    fun computerSetUp(): Boolean = prefs.wifiEnabled || prefs.desktopLastConnectedAt > 0

    /** Off means no computer can connect at all, over any link. */
    fun setComputersEnabled(enabled: Boolean) {
        prefs.mirroringEnabled = enabled
        if (enabled) {
            startDesktopLinks()
        } else {
            // First, so what the links drop as they stop is not reported as a fault.
            payments.giveUp(Destination.Desktop, NotSentReason.TurnedOff)
            stop()
        }
    }

    fun setWifiEnabled(enabled: Boolean) {
        prefs.wifiEnabled = enabled
        if (enabled && !prefs.mirroringEnabled) setComputersEnabled(true) else applyWifiSettings()
    }

    /** Disconnects every computer and replaces the pairing token, so none can come back by itself. */
    fun removeComputers() {
        prefs.wifiEnabled = false
        setComputersEnabled(false)
        prefs.wifiToken = null
        prefs.desktopLastConnectedAt = 0L
    }

    /** Replaces the pairing token, which disconnects every computer on WiFi until it gets the new one. */
    fun renewPairingToken() {
        prefs.wifiToken = WifiTransport.generateToken()
        if (prefs.wifiEnabled) applyWifiSettings()
    }

    /** Starts or stops only the WiFi transport to match preferences; BLE is left untouched. */
    fun applyWifiSettings() {
        if (prefs.wifiEnabled && prefs.mirroringEnabled) {
            val token = prefs.wifiTokenOrRegenerate(WifiTransport::generateToken)
            Log.i(TAG, "Starting WiFi transport on port ${prefs.wifiPort}")
            wifi.start(token, prefs.wifiPort)
        } else {
            wifi.stop()
        }
    }

    fun stop() {
        ble.stop()
        wifi.stop()
    }

    /** One place that builds the webhook configuration, used by delivery and by the setup test. */
    private fun currentWebhookConfig() = webhookSettings.config()?.copy(deviceId = deviceId.get())

    // MARK: - Your server

    /**
     * Tests [url] with these credentials and, only if that works, switches the server on with them
     * (ADR-0013). A failed test changes nothing, so a typing mistake cannot stop a working server.
     * Blocking.
     */
    fun saveServer(url: String, token: String, secret: String): TestResult {
        val result = sendWebhookTest(WebhookConfig(true, url.trim(), token.ifBlank { null }, secret.ifBlank { null }))
        if (result is TestResult.Success) {
            webhookSettings.url = url
            webhookSettings.token = token
            webhookSettings.secret = secret
            webhookSettings.markVerified()
            webhookSettings.enabled = true
            webhook.settingsChanged()
        }
        return result
    }

    /** False (and unchanged) if the server cannot be switched on because its settings were never tested. */
    fun setServerEnabled(enabled: Boolean): Boolean {
        if (enabled && !webhookSettings.canEnable()) return false
        webhookSettings.enabled = enabled
        if (enabled) webhook.kick()
        return true
    }

    /** Forgets the address and credentials, and drops what was waiting so no later server gets it. */
    fun removeServer() {
        webhookSettings.enabled = false
        webhookSettings.url = ""
        webhookSettings.token = ""
        webhookSettings.secret = ""
        webhook.discardAll()
        payments.giveUp(Destination.Server, NotSentReason.TurnedOff)
    }

    // MARK: - Setup test

    /**
     * Sends a clearly labelled test to every destination that is on, or to [only] one of them, and
     * reports each result (ADR-0015). Blocking: the server check is a network call, so call it off
     * the main thread. The server gets a `"test": true` ping with no transaction; a connected desktop
     * gets the usual test transaction. Nothing is queued if no desktop is connected.
     */
    fun runTest(only: Destination? = null): TestReport {
        val cfg = currentWebhookConfig()
        val server = if (only != Destination.Desktop && webhookSettings.enabled && cfg != null) webhook.sendTest(cfg) else null

        val testDesktop = only != Destination.Server && prefs.mirroringEnabled
        val desktops = if (testDesktop) (combinedState.value as? TransportState.Connected)?.deviceCount ?: 0 else 0
        if (desktops > 0) sendTransaction(MpesaTransaction.makeTest())

        return TestReport(server, desktops, desktopExpected = testDesktop && (prefs.wifiEnabled || desktopInUse())).also {
            if (only == null && !it.nothingToTest) {
                prefs.setupLastTestPassed = it.passed
                prefs.setupLastTestAt = System.currentTimeMillis()
            }
        }
    }

    /** Sends the webhook connectivity check for a configuration that may not be saved yet. Blocking. */
    fun sendWebhookTest(config: WebhookConfig): TestResult = webhook.sendTest(config.withDeviceIdIfMissing(deviceId.get()))

    // MARK: - Sending

    /**
     * Saves a payment read from an SMS, then sends it wherever the user has turned on. Returns false
     * if the same message was already saved.
     */
    fun deliver(txn: MpesaTransaction, phone: String?): Boolean {
        val mirror = prefs.mirroringEnabled
        val server = webhookSettings.enabled
        val isNew = payments.add(txn, phone, buildSet {
            if (desktopInUse()) add(Destination.Desktop)
            if (server) add(Destination.Server)
        })
        if (mirror) sendTransaction(txn)
        // Persisted before this returns; the sender delivers it from the service process.
        if (server) webhook.enqueue(Gson().toJson(txn))
        return isNew
    }

    /** Sends one saved payment to one destination again. Receivers drop repeats by reference and time. */
    fun resend(key: String, destination: Destination) {
        val txn = payments.find(key)?.txn ?: return
        when (destination) {
            Destination.Server -> if (webhookSettings.enabled) {
                payments.markWaiting(key, destination)
                webhook.enqueue(Gson().toJson(txn))
            }
            Destination.Desktop -> if (prefs.mirroringEnabled) {
                payments.markWaiting(key, destination)
                sendTransaction(txn)
            }
        }
    }

    fun sendTransaction(txn: MpesaTransaction) {
        Log.d(TAG, "sendTransaction — fanning out to active transports")
        ble.sendTransaction(txn)
        wifi.sendTransaction(txn)
    }

    // MARK: - Singleton

    companion object {
        @Volatile
        private var instance: TransportManager? = null

        fun getInstance(context: Context): TransportManager =
            instance ?: synchronized(this) {
                instance ?: TransportManager(context.applicationContext).also { instance = it }
            }
    }
}
