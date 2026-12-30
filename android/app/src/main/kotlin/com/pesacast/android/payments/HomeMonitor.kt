package com.pesacast.android.payments

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import androidx.core.content.ContextCompat
import com.pesacast.android.service.MirrorService
import com.pesacast.android.transport.TransportManager
import com.pesacast.android.transport.TransportState
import com.pesacast.android.util.PreferencesManager
import com.pesacast.android.webhook.Server
import com.pesacast.android.webhook.WebhookStatus
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.callbackFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.emptyFlow
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.merge

data class HomeSnapshot(
    val status: HomeStatus,
    val payments: PaymentsState,
    val gap: SmsAccessLog.Gap?,
    val at: Long,
    val inputs: HomeInputs,
    val computer: ComputerStatus,
    val servers: List<ServerStatus>,
)

/** Watches the phone, the links and the history, and turns them into one status. */
class HomeMonitor(private val context: Context) {
    private val transport = TransportManager.getInstance(context)
    private val prefs = PreferencesManager(context)
    private val connectivity = context.getSystemService(ConnectivityManager::class.java)

    /**
     * Permissions and settings do not announce changes, so they are read again every [tickMs] and
     * whenever [refresh] emits.
     */
    fun snapshots(tickMs: Long, refresh: Flow<Unit> = emptyFlow()): Flow<HomeSnapshot> {
        val ticks = flow {
            while (true) {
                emit(Unit)
                delay(tickMs)
            }
        }
        return combine(
            transport.payments.state,
            transport.combinedState,
            transport.servers.statuses(),
            MirrorService.runningState,
            merge(
                ticks, refresh, networkChanges(),
                transport.ble.state.map { }, transport.wifi.state.map { }, transport.wifi.error.map { },
            ),
        ) { payments, link, servers, running, _ -> snapshot(payments, link, servers, running) }
            .flowOn(Dispatchers.Default)
    }

    private fun snapshot(
        payments: PaymentsState,
        link: TransportState,
        servers: List<Pair<Server, WebhookStatus>>,
        running: Boolean,
    ): HomeSnapshot {
        val now = System.currentTimeMillis()
        val sms = ContextCompat.checkSelfPermission(context, Manifest.permission.RECEIVE_SMS) ==
            PackageManager.PERMISSION_GRANTED
        prefs.smsAccess.note(sms, now)
        val inputs = HomeInputs(
            smsGranted = sms,
            serviceRunning = running,
            online = isOnline(),
            desktopInUse = transport.desktopInUse(),
            desktopConnected = link is TransportState.Connected,
            servers = servers.map { (server, webhook) ->
                ServerInput(
                    server.destination,
                    on = server.settings.enabled,
                    credentialsUnreadable = server.settings.credentialsUnreadable(),
                    failing = webhook.paused || webhook.lastError != null,
                )
            },
        )
        return HomeSnapshot(
            status = HomeStatus.of(inputs, payments, now),
            payments = payments,
            gap = prefs.smsAccess.gap(),
            at = now,
            inputs = inputs,
            computer = ComputerStatus.of(
                setUp = transport.computerSetUp(),
                on = prefs.mirroringEnabled,
                wifi = transport.wifi.state.value is TransportState.Connected,
                bluetooth = transport.ble.state.value is TransportState.Connected,
                wifiFailed = prefs.wifiEnabled && transport.wifi.error.value != null,
                payments = payments,
            ),
            servers = servers.zip(inputs.servers) { (server, webhook), input ->
                ServerStatus.of(
                    destination = server.destination,
                    label = server.settings.label,
                    credentialsUnreadable = input.credentialsUnreadable,
                    on = input.on,
                    webhook = webhook,
                    payments = payments,
                )
            },
        )
    }

    private fun isOnline(): Boolean {
        val cm = connectivity ?: return true
        val caps = cm.activeNetwork?.let(cm::getNetworkCapabilities) ?: return false
        return caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
    }

    private fun networkChanges(): Flow<Unit> = callbackFlow {
        val callback = object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: Network) { trySend(Unit) }
            override fun onLost(network: Network) { trySend(Unit) }
        }
        val registered = try {
            connectivity?.registerDefaultNetworkCallback(callback)
            connectivity != null
        } catch (_: RuntimeException) {
            false // some OEM builds refuse; the regular tick still notices the change
        }
        awaitClose { if (registered) connectivity?.unregisterNetworkCallback(callback) }
    }
}
