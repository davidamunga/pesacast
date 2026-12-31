package com.pesacast.android.service

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import androidx.core.content.ContextCompat
import com.pesacast.android.transport.TransportManager
import com.pesacast.android.util.PreferencesManager

/**
 * Restarts [MirrorService] after the device boots or the app is updated, so mirroring resumes
 * without the user having to open the app manually. Android allows a foreground service to start
 * from the background for both.
 */
class BootReceiver : BroadcastReceiver() {

    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action !in ACTIONS) return

        val prefs = PreferencesManager(context)
        if (prefs.mirroringEnabled || TransportManager.getInstance(context).servers.anyOn) {
            ContextCompat.startForegroundService(context, MirrorService.startIntent(context))
        }
    }

    companion object {
        /** The manifest has to name the same ones. */
        internal val ACTIONS = setOf(
            Intent.ACTION_BOOT_COMPLETED,
            "android.intent.action.QUICKBOOT_POWERON",
            Intent.ACTION_MY_PACKAGE_REPLACED,
        )
    }
}
