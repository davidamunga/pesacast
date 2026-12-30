package com.pesacast.android.ui

import android.content.Intent
import android.content.res.ColorStateList
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.os.Bundle
import android.provider.Settings
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import androidx.core.view.isVisible
import androidx.core.widget.doAfterTextChanged
import androidx.lifecycle.lifecycleScope
import com.pesacast.android.R
import com.pesacast.android.payments.PaymentStore
import com.pesacast.android.databinding.ActivityThisPhoneBinding
import com.pesacast.android.databinding.ItemCheckBinding
import com.pesacast.android.payments.HomeSnapshot
import com.pesacast.android.payments.PaymentSound
import com.pesacast.android.payments.Tone
import com.pesacast.android.service.MirrorService
import com.pesacast.android.setup.AndroidDeviceState
import com.pesacast.android.setup.SetupActivity
import com.pesacast.android.updates.UpdateCheck
import com.pesacast.android.util.PreferencesManager
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** Whether this phone can do its job, one check at a time, each with its fix. */
class ThisPhoneActivity : AppCompatActivity() {

    private lateinit var binding: ActivityThisPhoneBinding
    private lateinit var home: HomeWatcher
    private val prefs by lazy { PreferencesManager(this) }
    private val sms = SmsAccess(this) { home.refresh() }
    private val updates by lazy { UpdateCheck(this) }
    private var shown: List<Check>? = null

    private enum class Fix(val label: Int) {
        AllowSms(R.string.status_allow_sms),
        Start(R.string.check_start),
        Battery(R.string.setup_battery_action),
        Wifi(R.string.check_open_wifi),
    }

    private data class Check(val tone: Tone, val name: Int, val detail: String, val fix: Fix? = null)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        binding = ActivityThisPhoneBinding.inflate(layoutInflater)
        setContentView(binding.root)
        binding.root.padForSystemBars()
        binding.btnBack.setOnClickListener { finish() }
        binding.btnTest.setOnClickListener { runTest(binding.btnTest, binding.testResult) { home.refresh() } }
        binding.btnSetup.setOnClickListener { startActivity(Intent(this, SetupActivity::class.java)) }
        binding.switchSound.bind(prefs.paymentSound) {
            prefs.paymentSound = it
            if (it) PaymentSound.play(this) // so the user knows what to listen for
        }
        binding.tillBox.isVisible = PaymentStore.getInstance(this).state.value.payments.any { it.txn.isTill } || prefs.tillName != null
        binding.tillName.isSaveEnabled = false
        binding.tillName.setText(prefs.tillName)
        binding.tillName.doAfterTextChanged { prefs.tillName = it?.toString() }
        binding.look.isSaveEnabled = false // the setting is the truth, as for the switch
        binding.look.check(
            when (prefs.look) {
                Look.Auto -> R.id.lookAuto
                Look.Light -> R.id.lookLight
                Look.Dark -> R.id.lookDark
            },
        )
        binding.look.addOnButtonCheckedListener { _, id, checked ->
            if (!checked) return@addOnButtonCheckedListener
            prefs.look = when (id) {
                R.id.lookLight -> Look.Light
                R.id.lookDark -> Look.Dark
                else -> Look.Auto
            }
            prefs.look.apply(this)
        }
        binding.version.text = getString(R.string.this_phone_version, packageManager.getPackageInfo(packageName, 0).versionName)
        binding.switchUpdates.bind(updates.on) { updates.on = it }
        showUpdate()
        home = HomeWatcher(this, ::show)
    }

    override fun onResume() {
        super.onResume()
        home.refresh()
    }

    // MARK: - Newer versions (ADR-0035)

    private fun showUpdate() {
        val newer = updates.newer
        val at = updates.lookedAt
        binding.updateState.showText(
            when {
                newer != null -> getString(R.string.update_found, newer.version.toString())
                at == null -> null
                updates.failed -> getString(R.string.update_failed)
                else -> getString(R.string.update_none, DestinationText.at(this, at))
            },
        )
        binding.btnUpdate.setText(if (newer != null) R.string.update_download else R.string.update_look)
        binding.btnUpdate.setOnClickListener { if (newer != null) openWebPage(newer.url) else lookForUpdate() }
    }

    private fun lookForUpdate() {
        binding.btnUpdate.isEnabled = false
        binding.updateState.showText(getString(R.string.update_looking))
        lifecycleScope.launch {
            withContext(Dispatchers.IO) { updates.look() }
            binding.btnUpdate.isEnabled = true
            showUpdate()
        }
    }

    private fun show(s: HomeSnapshot) {
        binding.stateIcon.showTone(s.status.kind.tone)
        binding.stateText.showText(HomeText.title(this, s.status))
        val lastWorking = prefs.smsAccess.lastWorkingAt?.let { DestinationText.at(this, it) }
        binding.missingNote.showText(
            when {
                !s.inputs.smsGranted ->
                    if (lastWorking == null) getString(R.string.missing_sms) else getString(R.string.missing_sms_since, lastWorking)
                !s.inputs.online -> getString(R.string.missing_offline)
                else -> null
            },
        )
        showChecks(checks(s, lastWorking))
    }

    private fun checks(s: HomeSnapshot, smsLastWorking: String?): List<Check> = buildList {
        if (s.inputs.smsGranted) add(Check(Tone.Ok, R.string.check_sms_ok, getString(R.string.check_sms_ok_detail)))
        else add(
            Check(
                Tone.Problem, R.string.check_sms_off,
                if (smsLastWorking == null) getString(R.string.check_sms_never_detail)
                else getString(R.string.check_sms_off_detail, smsLastWorking),
                Fix.AllowSms,
            ),
        )
        if (s.inputs.serviceRunning) {
            add(Check(Tone.Ok, R.string.check_running, getString(R.string.check_running_since, DestinationText.at(this@ThisPhoneActivity, MirrorService.startedAt))))
        } else {
            // Starting it needs SMS access, which has its own button above.
            add(Check(Tone.Warning, R.string.check_stopped, getString(R.string.check_stopped_detail), Fix.Start.takeIf { s.inputs.smsGranted }))
        }
        if (AndroidDeviceState(this@ThisPhoneActivity).ignoringBatteryOptimizations) {
            add(Check(Tone.Ok, R.string.check_awake, getString(R.string.check_awake_detail)))
        } else {
            add(Check(Tone.Warning, R.string.check_asleep, getString(R.string.check_asleep_detail), Fix.Battery))
        }
        if (s.inputs.online) add(Check(Tone.Ok, R.string.check_online, networkName()))
        else add(Check(Tone.Warning, R.string.check_offline, getString(R.string.check_offline_detail), Fix.Wifi))

        val at = prefs.setupLastTestAt.takeIf { it > 0 }?.let { DestinationText.at(this@ThisPhoneActivity, it) }.orEmpty()
        when (prefs.setupLastTestPassed) {
            true -> add(Check(Tone.Ok, R.string.check_test_passed, at))
            false -> add(Check(Tone.Warning, R.string.check_test_failed, at))
            null -> add(Check(Tone.Warning, R.string.check_test_never, getString(R.string.check_test_never_detail)))
        }
    }

    private fun networkName(): String {
        val connectivity = getSystemService(ConnectivityManager::class.java)
        val network = connectivity?.getNetworkCapabilities(connectivity.activeNetwork)
        return getString(
            when {
                network?.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) == true -> R.string.check_online_wifi
                network?.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) == true -> R.string.check_online_mobile
                else -> R.string.check_online_other
            },
        )
    }

    private fun showChecks(checks: List<Check>) {
        if (checks == shown) return // a rebuild would take focus away from a screen reader
        shown = checks
        binding.checks.removeAllViews()
        val firstFix = checks.firstOrNull { it.fix != null }
        for (check in checks) {
            val row = ItemCheckBinding.inflate(layoutInflater, binding.checks, true)
            row.icon.showTone(check.tone)
            row.name.setText(check.name)
            row.detail.showText(check.detail)
            val fix = check.fix ?: continue
            row.action.isVisible = true
            row.action.setText(fix.label)
            row.action.setOnClickListener { apply(fix) }
            if (check !== firstFix) { // one main button on a screen
                row.action.backgroundTintList = ColorStateList.valueOf(ContextCompat.getColor(this, R.color.surface))
                row.action.setTextColor(ContextCompat.getColor(this, R.color.text_primary))
                row.action.strokeColor = ColorStateList.valueOf(ContextCompat.getColor(this, R.color.control_border))
                row.action.strokeWidth = resources.displayMetrics.density.toInt().coerceAtLeast(1)
            }
        }
    }

    private fun apply(fix: Fix) {
        when (fix) {
            Fix.AllowSms -> sms.ask()
            Fix.Start -> sms.startService()
            Fix.Battery -> openSettings(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS)
            Fix.Wifi -> openSettings(Settings.ACTION_WIFI_SETTINGS)
        }
    }
}
