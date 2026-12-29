package com.pesacast.android.service

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.net.ConnectivityManager
import android.net.Network
import android.os.IBinder
import android.util.Log
import androidx.core.app.NotificationCompat
import com.pesacast.android.R
import com.pesacast.android.payments.HomeMonitor
import com.pesacast.android.transport.TransportManager
import com.pesacast.android.ui.HomeText
import com.pesacast.android.ui.MainActivity
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch

/**
 * Foreground service that keeps the BLE transport alive when the app is backgrounded
 * or the screen is off. A persistent notification is shown as required by Android.
 *
 * The activity binds to no interface; all control is done via start-command actions.
 */
class MirrorService : Service() {

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
    private lateinit var transport: TransportManager
    private lateinit var nm: NotificationManager
    private var stateJob: Job? = null
    private var networkCallback: ConnectivityManager.NetworkCallback? = null

    // MARK: - Lifecycle

    override fun onCreate() {
        super.onCreate()
        nm = getSystemService(NotificationManager::class.java)
        transport = TransportManager.getInstance(applicationContext)
        createNotificationChannel()
        _runningState.value = true
        startedAt = System.currentTimeMillis()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_STOP) {
            stopForeground(STOP_FOREGROUND_REMOVE)
            stopSelf()
            return START_NOT_STICKY
        }

        // Promote to foreground immediately so Android doesn't kill us. The system can refuse (for
        // example a foreground service type whose prerequisites are not met); stop cleanly instead
        // of crashing the app.
        try {
            startForeground(NOTIFICATION_ID, buildNotification(getString(R.string.notif_transport_starting)))
        } catch (e: SecurityException) {
            Log.e("MirrorService", "Foreground service refused: ${e.javaClass.simpleName}")
            stopSelf()
            return START_NOT_STICKY
        }

        transport.start()
        watchNetwork()

        // Keep the notification text in sync with the status shown in the app. onStartCommand runs on every
        // start request, so cancel the previous collector instead of stacking another one.
        stateJob?.cancel()
        stateJob = scope.launch {
            HomeMonitor(applicationContext).snapshots(tickMs = STATUS_TICK_MS)
                .map { HomeText.title(this@MirrorService, it.status) }
                .distinctUntilChanged()
                .collect { nm.notify(NOTIFICATION_ID, buildNotification(it)) }
        }

        return START_STICKY
    }

    /** Retries queued webhook deliveries as soon as a network is available again. */
    private fun watchNetwork() {
        if (networkCallback != null) return
        val cm = getSystemService(ConnectivityManager::class.java) ?: return
        val callback = object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: Network) {
                transport.webhook.kick()
            }
        }
        try {
            cm.registerDefaultNetworkCallback(callback)
            networkCallback = callback
        } catch (_: RuntimeException) {
            // Registration can fail on some OEM builds; deliveries still retry on their backoff.
        }
    }

    override fun onDestroy() {
        networkCallback?.let { cb ->
            try {
                getSystemService(ConnectivityManager::class.java)?.unregisterNetworkCallback(cb)
            } catch (_: RuntimeException) {
            }
        }
        networkCallback = null
        _runningState.value = false
        super.onDestroy()
        scope.cancel()
        transport.stop()
    }

    override fun onBind(intent: Intent?): IBinder? = null

    // MARK: - Notification

    private fun createNotificationChannel() {
        val channel = NotificationChannel(
            CHANNEL_ID,
            getString(R.string.notif_channel_name),
            NotificationManager.IMPORTANCE_LOW
        ).apply {
            description = getString(R.string.notif_channel_desc)
            setShowBadge(false)
        }
        nm.createNotificationChannel(channel)
    }

    private fun buildNotification(contentText: String): Notification {
        val openPi = PendingIntent.getActivity(
            this, 0,
            Intent(this, MainActivity::class.java).apply {
                flags = Intent.FLAG_ACTIVITY_SINGLE_TOP
            },
            PendingIntent.FLAG_IMMUTABLE
        )

        val stopPi = PendingIntent.getService(
            this, 0,
            Intent(this, MirrorService::class.java).apply { action = ACTION_STOP },
            PendingIntent.FLAG_IMMUTABLE
        )

        return NotificationCompat.Builder(this, CHANNEL_ID)
            .setContentTitle(getString(R.string.app_name))
            .setContentText(contentText)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentIntent(openPi)
            .addAction(0, getString(R.string.notif_action_stop), stopPi)
            .setOngoing(true)
            .setPriority(NotificationCompat.PRIORITY_LOW)
            .setForegroundServiceBehavior(NotificationCompat.FOREGROUND_SERVICE_IMMEDIATE)
            .build()
    }

    // MARK: - Companion

    companion object {
        /** True while the service is alive; read by the setup checklist. */
        val running: Boolean get() = _runningState.value

        private val _runningState = MutableStateFlow(false)
        val runningState: StateFlow<Boolean> = _runningState.asStateFlow()

        /** When the running service was started; meaningful only while [running]. */
        var startedAt = 0L
            private set

        private const val STATUS_TICK_MS = 15L * 60 * 1000

        const val ACTION_STOP = "com.pesacast.android.action.STOP"
        const val CHANNEL_ID = "pesacast_transport"
        const val NOTIFICATION_ID = 1001

        fun startIntent(context: Context) = Intent(context, MirrorService::class.java)
        fun stopIntent(context: Context) =
            Intent(context, MirrorService::class.java).apply { action = ACTION_STOP }
    }
}
