package com.pesacast.android.service

import android.app.AlarmManager
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.os.SystemClock
import com.pesacast.android.transport.TransportManager

/**
 * Wakes the phone every 15 minutes to tell the servers that asked for it that it still works
 * (ADR-0045). An alarm, because a sleeping phone runs no timers. Android may put it off for some
 * minutes, which needs no permission; the server allows for that.
 */
class CheckInReceiver : BroadcastReceiver() {

    override fun onReceive(context: Context, intent: Intent) {
        schedule(context)
        val transport = TransportManager.getInstance(context)
        if (!transport.servers.anyWantsCheckIns) return
        val waking = goAsync() // keeps the phone awake until it is sent
        transport.checkIn { waking.finish() }
    }

    companion object {
        private const val EVERY_MS = AlarmManager.INTERVAL_FIFTEEN_MINUTES

        private fun alarm(context: Context) =
            PendingIntent.getBroadcast(context, 0, Intent(context, CheckInReceiver::class.java), PendingIntent.FLAG_IMMUTABLE)

        /** Sets the next one, in the place of any other. None is set if no server asked for it. */
        fun schedule(context: Context) {
            val alarms = context.getSystemService(AlarmManager::class.java) ?: return
            if (!TransportManager.getInstance(context).servers.anyWantsCheckIns) return alarms.cancel(alarm(context))
            alarms.setAndAllowWhileIdle(AlarmManager.ELAPSED_REALTIME_WAKEUP, SystemClock.elapsedRealtime() + EVERY_MS, alarm(context))
        }

        /** The user stopped PesaCast, so the server should see that it is off. */
        fun cancel(context: Context) {
            context.getSystemService(AlarmManager::class.java)?.cancel(alarm(context))
        }
    }
}
