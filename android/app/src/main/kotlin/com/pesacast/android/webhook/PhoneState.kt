package com.pesacast.android.webhook

import android.Manifest
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.os.BatteryManager
import androidx.core.content.ContextCompat

/** What a check-in says about this phone, and all that it says (ADR-0045). */
data class PhoneState(
    /** In percent, or null if Android does not know. */
    val battery: Int?,
    val charging: Boolean,
    val readsMessages: Boolean,
    val appVersion: String,
) {
    companion object {
        fun of(context: Context): PhoneState {
            // Android keeps the last one, so this does not wait for anything.
            val power = ContextCompat.registerReceiver(
                context, null, IntentFilter(Intent.ACTION_BATTERY_CHANGED), ContextCompat.RECEIVER_NOT_EXPORTED,
            )
            return PhoneState(
                battery = percent(power?.getIntExtra(BatteryManager.EXTRA_LEVEL, -1) ?: -1, power?.getIntExtra(BatteryManager.EXTRA_SCALE, -1) ?: -1),
                charging = (power?.getIntExtra(BatteryManager.EXTRA_PLUGGED, 0) ?: 0) != 0,
                readsMessages = ContextCompat.checkSelfPermission(context, Manifest.permission.RECEIVE_SMS) == PackageManager.PERMISSION_GRANTED,
                appVersion = context.packageManager.getPackageInfo(context.packageName, 0).versionName.orEmpty(),
            )
        }

        internal fun percent(level: Int, scale: Int): Int? =
            if (level < 0 || scale <= 0) null else (level * 100 / scale).coerceIn(0, 100)
    }
}
