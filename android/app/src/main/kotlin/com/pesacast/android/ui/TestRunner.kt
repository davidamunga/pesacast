package com.pesacast.android.ui

import android.widget.TextView
import androidx.activity.ComponentActivity
import androidx.core.content.ContextCompat
import androidx.lifecycle.lifecycleScope
import com.google.android.material.button.MaterialButton
import com.pesacast.android.R
import com.pesacast.android.payments.Destination
import com.pesacast.android.setup.TestReport
import com.pesacast.android.transport.TransportManager
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** Sends a test and shows in [result] what happened. [only] limits it to one destination. */
fun ComponentActivity.runTest(
    button: MaterialButton,
    result: TextView,
    only: Destination? = null,
    onDone: (TestReport) -> Unit = {},
) {
    button.isEnabled = false
    result.setTextColor(ContextCompat.getColor(this, R.color.text_primary))
    result.showText(getString(R.string.test_sending))
    lifecycleScope.launch {
        val report = withContext(Dispatchers.IO) { TransportManager.getInstance(applicationContext).runTest(only) }
        button.isEnabled = true
        val ink = when {
            !report.passed -> R.color.problem
            report.computerMissed -> R.color.text_primary // it passed, but not everywhere
            else -> R.color.brand
        }
        result.setTextColor(ContextCompat.getColor(this@runTest, ink))
        result.showText(DestinationText.test(this@runTest, report))
        onDone(report)
    }
}
