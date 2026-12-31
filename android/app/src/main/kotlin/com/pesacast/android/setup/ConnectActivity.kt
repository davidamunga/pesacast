package com.pesacast.android.setup

import android.content.Intent
import android.os.Bundle
import android.os.SystemClock
import android.view.MotionEvent
import androidx.activity.addCallback
import androidx.activity.viewModels
import androidx.appcompat.app.AppCompatActivity
import androidx.core.app.TaskStackBuilder
import androidx.core.view.isVisible
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import com.pesacast.android.R
import com.pesacast.android.databinding.ActivityConnectBinding
import com.pesacast.android.setup.ConnectViewModel.Step
import com.pesacast.android.ui.DestinationText
import com.pesacast.android.ui.MainActivity
import com.pesacast.android.ui.SmsAccess
import com.pesacast.android.ui.padForSystemBars
import com.pesacast.android.ui.showText
import com.pesacast.android.webhook.Servers
import kotlinx.coroutines.launch

/**
 * Opens a setup link, `https://pesacast.com/connect#to=…&code=…` (ADR-0044).
 *
 * Any website, message or app can open this screen, and whoever gets a phone connected sees every
 * payment on it. What makes that safe: **nothing is sent or changed until the user taps Connect**;
 * the screen shows the host that is really connected to and nothing else from the link; a tap does
 * not count while another app draws over the screen, or right after it appeared; and a server is
 * only saved after a test. Do not weaken any of these.
 */
class ConnectActivity : AppCompatActivity() {

    private lateinit var binding: ActivityConnectBinding
    private val model: ConnectViewModel by viewModels()
    private val sms = SmsAccess(this) {}
    private var covered = false
    private var shownAt = 0L

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        binding = ActivityConnectBinding.inflate(layoutInflater)
        setContentView(binding.root)
        binding.root.padForSystemBars()
        model.open(intent.dataString)
        onBackPressedDispatcher.addCallback(this) { leave() }
        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.STARTED) { model.step.collect(::show) }
        }
    }

    override fun onResume() {
        super.onResume()
        shownAt = SystemClock.uptimeMillis()
        // Access to messages may have changed since.
        if (model.step.value == Step.Connected) show(Step.Connected)
    }

    override fun onPause() {
        super.onPause()
        if (isFinishing) model.stop()
    }

    override fun dispatchTouchEvent(event: MotionEvent): Boolean {
        if (event.actionMasked == MotionEvent.ACTION_DOWN) covered = false
        // The second flag is only set by Android 10 and newer.
        if (event.flags and (MotionEvent.FLAG_WINDOW_IS_OBSCURED or MotionEvent.FLAG_WINDOW_IS_PARTIALLY_OBSCURED) != 0) covered = true
        return super.dispatchTouchEvent(event)
    }

    private fun leave() {
        if (model.stop()) finish()
    }

    private fun connect() {
        // A page can get someone to tap quickly in one place, and then open this screen under it.
        if (SystemClock.uptimeMillis() - shownAt < SETTLE_MS) return
        if (covered) binding.result.showText(getString(R.string.connect_covered))
        else model.connect()
    }

    private fun show(step: Step) {
        val host = model.link?.host.orEmpty()
        binding.accepted.isVisible = step == Step.Connected
        binding.hostBox.isVisible = host.isNotEmpty() && step != Step.Connected
        binding.host.text = host
        binding.result.showText(null)
        binding.btnFirst.isEnabled = step !is Step.Working
        binding.btnSecond.isEnabled = !(step is Step.Working && step.testing)
        when (step) {
            is Step.Ask -> {
                // Another question than the one before it, so a tap that was meant for that one does not count.
                if (step.failed == ConnectOutcome.Another) shownAt = SystemClock.uptimeMillis()
                val retry = step.failed != null && step.failed != ConnectOutcome.Another
                showQuestion(step.again, problem(step.failed, host), if (retry) R.string.connect_retry else null)
            }
            is Step.Working -> showQuestion(step.again, getString(R.string.connect_working), null)
            Step.Broken -> showEnd(R.string.connect_broken_title, R.string.connect_broken_body)
            Step.Ended -> showEnd(R.string.connect_ended_title, R.string.connect_ended_body)
            Step.Full -> showEnd(R.string.connect_full_title, R.string.connect_full_body)
            Step.Connected -> showConnected(host)
        }
    }

    private fun showQuestion(again: Boolean, result: String?, retry: Int?) {
        binding.title.setText(if (again) R.string.connect_again_title else R.string.connect_title)
        binding.hostLabel.setText(if (again) R.string.connect_again_host else R.string.connect_host)
        binding.body.setText(if (again) R.string.connect_again_body else R.string.connect_body)
        binding.others.isVisible = !again
        val warning = getString(if (again) R.string.connect_again_warning else R.string.connect_warning)
        val unusual = if (model.link?.isPunycode == true) "\n\n" + getString(R.string.provision_punycode) else ""
        showWarning(warning + unusual)
        binding.result.showText(result)
        binding.btnFirst.setText(retry ?: if (again) R.string.connect_again_confirm else R.string.connect_confirm)
        binding.btnFirst.setOnClickListener { connect() }
        binding.btnSecond.isVisible = true
        binding.btnSecond.setText(R.string.connect_cancel)
        binding.btnSecond.setOnClickListener { leave() }
    }

    private fun showEnd(title: Int, body: Int) {
        binding.title.setText(title)
        binding.hostLabel.setText(R.string.connect_ended_host)
        binding.body.text = if (body == R.string.connect_full_body) getString(body, Servers.MAX) else getString(body)
        binding.others.isVisible = false
        showWarning(null)
        binding.btnFirst.setText(R.string.connect_close)
        binding.btnFirst.setOnClickListener { finish() }
        binding.btnSecond.isVisible = false
    }

    private fun showConnected(host: String) {
        binding.acceptedText.text = getString(R.string.connect_accepted, host)
        binding.title.setText(R.string.connect_done_title)
        binding.body.setText(R.string.connect_done_body)
        binding.others.isVisible = false
        sms.startService()
        showWarning(if (sms.granted) null else getString(R.string.connect_sms_off))
        val payments = Intent(this, MainActivity::class.java)
        val setup = Intent(this, SetupActivity::class.java)
        binding.btnFirst.setText(if (sms.granted) R.string.connect_payments else R.string.connect_setup)
        binding.btnFirst.setOnClickListener { goTo(if (sms.granted) payments else setup) }
        binding.btnSecond.isVisible = !sms.granted
        binding.btnSecond.setText(R.string.connect_payments)
        binding.btnSecond.setOnClickListener { goTo(payments) }
    }

    /** With Payments under it, also if the link was what opened the app. */
    private fun goTo(screen: Intent) {
        TaskStackBuilder.create(this).addNextIntentWithParentStack(screen).startActivities()
        finish()
    }

    private fun showWarning(text: String?) {
        binding.warning.isVisible = text != null
        binding.warningText.text = text
    }

    private fun problem(failed: ConnectOutcome?, host: String): String? = when (failed) {
        ConnectOutcome.Another -> getString(R.string.connect_another, host)
        ConnectOutcome.Unreachable -> getString(R.string.connect_unreachable, host)
        ConnectOutcome.Busy -> getString(R.string.connect_busy, host)
        ConnectOutcome.Unusable -> getString(R.string.connect_unusable, host)
        is ConnectOutcome.TestFailed -> getString(R.string.connect_test_failed, host, DestinationText.sentence(failed.message))
        else -> null
    }

    private companion object {
        const val SETTLE_MS = 700L
    }
}
