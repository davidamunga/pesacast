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
import com.pesacast.android.setup.ServerTest
import com.pesacast.android.service.CheckInReceiver
import com.pesacast.android.setup.TestReport
import com.pesacast.android.util.PermissionPlan
import com.pesacast.android.util.PreferencesManager
import com.pesacast.android.webhook.DeviceId
import com.pesacast.android.webhook.KeystoreSecretCipher
import com.pesacast.android.webhook.PhoneState
import com.pesacast.android.webhook.Servers
import com.pesacast.android.webhook.TestResult
import com.pesacast.android.webhook.UrlConnectionPoster
import com.pesacast.android.webhook.WebhookConfig
import com.pesacast.android.webhook.WebhookDelivery
import com.pesacast.android.webhook.WebhookPayload
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeoutOrNull

private const val TAG = "TransportManager"

/** Told by a desktop link whether each transaction's JSON went out or was given up on. */
interface DeliveryListener {
    fun sent(json: String)
    fun lost(json: String)
}

/** A desktop that has not connected for this long is not reported as missing. */
private const val DESKTOP_IN_USE_MS = 7L * 24 * 60 * 60 * 1000

/** Android gives a broadcast a minute, and a server that does not answer can take most of it. */
private const val CHECK_IN_TIMEOUT_MS = 45_000L

/** When the network or the service comes back, a server that heard from this phone just before needs no check-in. */
private const val HEARD_RECENTLY_MS = 5L * 60 * 1000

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

    private val poster = UrlConnectionPoster()
    val deviceId = DeviceId(context)

    /** The user's own servers, independent of the desktop transports (ADR-0013, ADR-0034). */
    val servers = Servers(
        preferences = { context.getSharedPreferences(it, Context.MODE_PRIVATE) },
        files = context.filesDir,
        cipher = KeystoreSecretCipher(),
        poster = poster,
        scope = scope,
        payments = payments,
        deviceId = deviceId::get,
        onCheckInsChanged = {
            CheckInReceiver.schedule(context)
            // A server that just asked knows nothing about this phone yet.
            checkIn()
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
        // Deliver anything left in the queues from before a restart or reboot.
        servers.kick()
        CheckInReceiver.schedule(context)
        checkIn(HEARD_RECENTLY_MS)
    }

    /** The network is back: sends what waits, and tells the servers that this phone is there again. */
    fun online() {
        servers.kick()
        checkIn(HEARD_RECENTLY_MS)
    }

    /**
     * Tells the servers that asked for it that this phone still works (ADR-0045), except those that
     * heard from it in the last [recentMs]. Calls [done] after that, or once it takes too long.
     */
    fun checkIn(recentMs: Long = 0, done: () -> Unit = {}) {
        scope.launch {
            try {
                val phone = PhoneState.of(context)
                val sent = servers.toCheckIn(recentMs).map { scope.async(Dispatchers.IO) { it.delivery.checkIn(phone) } }
                withTimeoutOrNull(CHECK_IN_TIMEOUT_MS) { sent.awaitAll() }
            } finally {
                done()
            }
        }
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

    // MARK: - Servers

    /**
     * Tests [url] with these credentials and, only if that works, saves them and switches the server
     * on (ADR-0013). A failed test changes nothing, so a typing mistake cannot stop a working server.
     * [id] is the server to change, or null to add one. Null if there is no room for another.
     * [wanted] is asked right before the test. If the user has left, nothing is sent or saved. A test that
     * was sent counts: the server may have let go of the phone that it replaces.
     */
    fun saveServer(
        id: String?,
        name: String,
        url: String,
        token: String,
        secret: String,
        wanted: () -> Boolean = { true },
    ): TestResult? {
        val existing = servers.find(id)
        if (existing == null && !servers.canAdd) return null
        if (!wanted()) return null
        val result = sendWebhookTest(WebhookConfig(true, url.trim(), token.ifBlank { null }, secret.ifBlank { null }))
        if (result is TestResult.Success) {
            existing?.settings?.save(name, url, token, secret)
            val server = existing ?: servers.add(name, url, token, secret) ?: return null
            server.settings.markVerified()
            server.settings.enabled = true
            server.delivery.settingsChanged()
            server.settings.wantsCheckIns = false // what another address wanted
            server.delivery.accepted(result.wantsCheckIns)
        }
        return result
    }

    /** False (and unchanged) if the server cannot be switched on because its settings were never tested. */
    fun setServerEnabled(server: Destination, enabled: Boolean): Boolean {
        val it = servers.find(server.id) ?: return true
        if (enabled && !it.settings.canEnable()) return false
        it.settings.enabled = enabled
        if (enabled) it.delivery.kick()
        CheckInReceiver.schedule(context)
        if (enabled) checkIn(HEARD_RECENTLY_MS)
        return true
    }

    // MARK: - Setup test

    /**
     * Sends a clearly labelled test to every destination that is on, or to [only] one of them, and
     * reports each result (ADR-0015). Blocking: the server checks are network calls, so call it off
     * the main thread. A server gets a `"test": true` ping with no transaction; a connected desktop
     * gets the usual test transaction. Nothing is queued if no desktop is connected.
     */
    fun runTest(only: Destination? = null): TestReport {
        val tested = servers.all.value.filter { it.settings.enabled && (only == null || only == it.destination) }
        // At the same time, so that one server that does not answer is waited for only once.
        val answers = runBlocking {
            tested.map { server ->
                async(Dispatchers.IO) {
                    server.settings.config()?.let { ServerTest(server.settings.label, sendWebhookTest(it)) }
                        ?.also { (it.result as? TestResult.Success)?.let { ok -> server.delivery.accepted(ok.wantsCheckIns) } }
                }
            }.awaitAll().filterNotNull()
        }

        val testDesktop = (only == null || only == Destination.Desktop) && prefs.mirroringEnabled
        val desktops = if (testDesktop) (combinedState.value as? TransportState.Connected)?.deviceCount ?: 0 else 0
        if (desktops > 0) sendTransaction(MpesaTransaction.makeTest())

        return TestReport(answers, desktops, desktopExpected = testDesktop && (prefs.wifiEnabled || desktopInUse())).also {
            if (only == null && !it.nothingToTest) {
                prefs.setupLastTestPassed = it.passed
                prefs.setupLastTestAt = System.currentTimeMillis()
            }
        }
    }

    /** Sends the webhook connectivity check for a configuration that may not be saved yet. Blocking. */
    fun sendWebhookTest(config: WebhookConfig): TestResult =
        WebhookDelivery.sendTest(config.withDeviceIdIfMissing(deviceId.get()), poster)

    // MARK: - Sending

    /**
     * Saves a payment read from an SMS, then sends it wherever the user has turned on. Returns false
     * if the same message was already saved.
     */
    fun deliver(txn: MpesaTransaction, phone: String?): Boolean {
        val mirror = prefs.mirroringEnabled
        val on = servers.all.value.filter { it.settings.enabled }
        val isNew = payments.add(txn, phone, buildSet {
            if (desktopInUse()) add(Destination.Desktop)
            on.forEach { add(it.destination) }
        })
        if (mirror) sendTransaction(txn)
        // Persisted before this returns; each server's sender delivers it from the service process.
        if (on.isNotEmpty()) Gson().toJson(txn).let { json -> on.forEach { it.delivery.enqueue(json) } }
        return isNew
    }

    /** Sends one saved payment to one destination again. Receivers drop repeats by reference and time. */
    fun resend(key: String, destination: Destination) {
        val txn = payments.find(key)?.txn ?: return
        if (destination == Destination.Desktop) {
            if (!prefs.mirroringEnabled) return
            payments.markWaiting(key, destination)
            sendTransaction(txn)
        } else {
            val server = servers.find(destination.id)?.takeIf { it.settings.enabled } ?: return
            payments.markWaiting(key, destination)
            server.delivery.enqueue(Gson().toJson(txn))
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
