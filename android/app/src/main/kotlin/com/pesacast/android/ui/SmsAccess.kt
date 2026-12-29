package com.pesacast.android.ui

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import androidx.activity.ComponentActivity
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.app.ActivityCompat
import androidx.core.content.ContextCompat
import com.pesacast.android.service.MirrorService
import com.pesacast.android.setup.SmsBlockedActivity

/**
 * Asks for the SMS permission and starts the service once it is granted. Create it with the activity.
 * If Android will not show its prompt, the user is sent to the screen that explains the way around it.
 */
class SmsAccess(private val activity: ComponentActivity, private val onAnswer: () -> Unit) {

    private val request = activity.registerForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        when {
            granted -> startService()
            // No reason to explain means Android is not going to ask again, or has blocked the app.
            !ActivityCompat.shouldShowRequestPermissionRationale(activity, Manifest.permission.RECEIVE_SMS) -> openWayAround()
        }
        onAnswer()
    }

    val granted: Boolean
        get() = ContextCompat.checkSelfPermission(activity, Manifest.permission.RECEIVE_SMS) == PackageManager.PERMISSION_GRANTED

    fun ask() = request.launch(Manifest.permission.RECEIVE_SMS)

    /** Does nothing without SMS access: there would be no payments to send. */
    fun startService() {
        if (granted) ContextCompat.startForegroundService(activity, MirrorService.startIntent(activity))
    }

    private fun openWayAround() {
        val intent = if (Build.VERSION.SDK_INT >= 33) Intent(activity, SmsBlockedActivity::class.java) else activity.appInfoIntent()
        activity.startActivity(intent)
    }
}
