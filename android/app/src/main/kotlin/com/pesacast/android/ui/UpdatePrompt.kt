package com.pesacast.android.ui

import androidx.activity.ComponentActivity
import androidx.appcompat.app.AlertDialog
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import com.google.android.material.dialog.MaterialAlertDialogBuilder
import com.pesacast.android.R
import com.pesacast.android.updates.UpdateCheck
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** Looks for a newer version when the app is opened, and offers to download it (ADR-0035). */
class UpdatePrompt(private val activity: ComponentActivity) {
    private val check = UpdateCheck(activity)
    private var looking: Job? = null
    private var dialog: AlertDialog? = null

    fun onResume() {
        if (looking?.isActive == true) return
        looking = activity.lifecycleScope.launch {
            if (check.due()) withContext(Dispatchers.IO) { check.look() }
            offer()
        }
    }

    private fun offer() {
        val release = check.toOffer ?: return
        val visible = activity.lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED)
        if (!visible || dialog?.isShowing == true) return
        dialog = MaterialAlertDialogBuilder(activity)
            .setTitle(activity.getString(R.string.update_title, release.version.toString()))
            .setMessage(R.string.update_body)
            .setNegativeButton(R.string.update_later, null)
            .setPositiveButton(R.string.update_download) { _, _ -> activity.openWebPage(release.url) }
            // Also after Download, so that coming back does not ask again before it is installed.
            .setOnDismissListener { if (!activity.isChangingConfigurations) check.notNow(release) }
            .show()
    }

    /** A dialog may not outlive its screen. */
    fun onDestroy() {
        dialog?.setOnDismissListener(null)
        dialog?.dismiss()
    }
}
