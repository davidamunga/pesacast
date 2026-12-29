package com.pesacast.android.setup

import android.Manifest
import android.content.Intent
import android.os.Build
import android.os.Bundle
import android.provider.Settings
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import androidx.core.content.res.ResourcesCompat
import androidx.core.view.isVisible
import com.google.android.material.button.MaterialButton
import com.pesacast.android.R
import com.pesacast.android.databinding.ActivitySetupBinding
import com.pesacast.android.databinding.ItemSetupStepBinding
import com.pesacast.android.ui.AddComputerActivity
import com.pesacast.android.ui.ServerEditActivity
import com.pesacast.android.ui.SmsAccess
import com.pesacast.android.ui.openSettings
import com.pesacast.android.ui.padForSystemBars
import com.pesacast.android.ui.runTest
import com.pesacast.android.ui.showText
import com.pesacast.android.util.PreferencesManager

/**
 * Setup (ADR-0015): what this phone still needs, one open step at a time, each with a button that
 * opens the right system screen. The decisions live in [SetupChecklist]; this class reads the phone,
 * opens screens and shows the result.
 */
class SetupActivity : AppCompatActivity() {

    private lateinit var binding: ActivitySetupBinding
    private val prefs by lazy { PreferencesManager(this) }
    private val sms = SmsAccess(this) { refresh() }
    private val requestNotifications = registerForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        // Android stops asking after two refusals, and the only way left is its settings.
        if (!granted && Build.VERSION.SDK_INT >= 33 && !shouldShowRequestPermissionRationale(Manifest.permission.POST_NOTIFICATIONS)) {
            startActivity(
                Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE, packageName),
            )
        }
        refresh()
    }

    private val later = mutableSetOf<StepId>()
    private var picked: StepId? = null
    private var shown: Any? = null

    /** A button of the open step. */
    private class Action(val label: Int, val run: () -> Unit)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        savedInstanceState?.getStringArrayList(STATE_LATER)?.mapTo(later, StepId::valueOf)
        picked = savedInstanceState?.getString(STATE_PICKED)?.let(StepId::valueOf)
        binding = ActivitySetupBinding.inflate(layoutInflater)
        setContentView(binding.root)
        binding.root.padForSystemBars()
        binding.btnPayments.setOnClickListener { finish() }
        binding.btnTestAgain.setOnClickListener { runTest(binding.btnTestAgain, binding.testResult) { refresh() } }
    }

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        outState.putStringArrayList(STATE_LATER, later.mapTo(ArrayList()) { it.name })
        outState.putString(STATE_PICKED, picked?.name)
    }

    override fun onResume() {
        super.onResume()
        refresh()
    }

    private fun refresh() {
        val state = AndroidDeviceState(this)
        val steps = SetupChecklist.evaluate(state)
        val current = SetupChecklist.current(steps, later, picked)
        // Nothing changed: keep the buttons, their focus and any test result as they are.
        val key = Triple(steps, current, later.toSet())
        if (key == shown) return
        shown = key

        val done = steps.count { it.done }
        binding.summary.showText(
            if (done == 0) getString(R.string.setup_intro, steps.size) else getString(R.string.setup_summary, done, steps.size),
        )
        binding.steps.removeAllViews()
        steps.forEachIndexed { i, step -> addStep(i + 1, step, step.id == current, state) }
        binding.ready.isVisible = done == steps.size
        binding.doneArea.isVisible = current == null
        binding.btnTestAgain.isVisible = steps.any { it.id == StepId.Test }
    }

    private fun addStep(number: Int, step: SetupStep, open: Boolean, state: DeviceState) {
        val row = ItemSetupStepBinding.inflate(layoutInflater, binding.steps, true)
        val title = titleOf(step.id, state)
        row.title.text = title
        row.title.contentDescription = getString(R.string.setup_step_description, number, title)
        row.number.text = number.toString()
        row.number.isVisible = !step.done
        row.doneIcon.isVisible = step.done
        row.number.setBackgroundResource(if (open) R.drawable.bg_step_current else R.drawable.bg_step_todo)
        row.number.setTextColor(ContextCompat.getColor(this, if (open) R.color.surface else R.color.text_muted))
        row.doneIcon.setBackgroundResource(R.drawable.bg_step_done)
        row.state.showText(
            when {
                step.done -> getString(R.string.setup_state_done)
                !open && step.id in later -> getString(R.string.setup_state_later)
                else -> null
            },
        )
        row.state.setTextColor(ContextCompat.getColor(this, if (step.done) R.color.brand else R.color.warning))
        if (open) row.title.typeface = ResourcesCompat.getFont(this, R.font.inter_bold)
        row.expanded.isVisible = open
        if (open) fill(row, step.id, state)
        else if (!step.done) row.row.setOnClickListener {
            picked = step.id
            refresh()
        }
    }

    private fun titleOf(id: StepId, state: DeviceState): String = when (id) {
        StepId.Sms -> getString(R.string.setup_sms_title)
        StepId.Notifications -> getString(R.string.setup_notifications_title)
        StepId.Battery -> getString(R.string.setup_battery_title)
        StepId.OemBackground -> getString(R.string.setup_oem_title, brand(state))
        StepId.Destination -> getString(R.string.setup_destination_title)
        StepId.Test -> getString(R.string.setup_test_title)
    }

    private fun brand(state: DeviceState) = state.manufacturer.replaceFirstChar { it.uppercase() }

    private fun fill(row: ItemSetupStepBinding, id: StepId, state: DeviceState) {
        row.body.text = when (id) {
            StepId.Sms -> getString(R.string.setup_sms_body)
            StepId.Notifications -> getString(R.string.setup_notifications_body)
            StepId.Battery -> getString(R.string.setup_battery_body)
            StepId.OemBackground -> brandHint(state)
            StepId.Destination -> getString(R.string.setup_destination_body)
            StepId.Test -> getString(R.string.setup_test_body)
        }
        val actions: List<Action?> = when (id) {
            StepId.Sms -> listOf(
                Action(R.string.status_allow_sms) { sms.ask() },
                null,
                if (SetupChecklist.smsMayBeBlocked(state)) Action(R.string.setup_sms_blocked) { open(SmsBlockedActivity::class.java) } else null,
            )
            StepId.Notifications -> listOf(Action(R.string.setup_notifications_action, ::askForNotifications))
            StepId.Battery -> listOf(
                Action(R.string.setup_battery_action) { openSettings(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS) },
            )
            StepId.OemBackground -> listOf(
                Action(R.string.setup_oem_action) {
                    prefs.setupOemAcknowledged = true
                    refresh()
                },
            )
            StepId.Destination -> listOf(
                Action(R.string.add_computer_title) { open(AddComputerActivity::class.java) },
                Action(R.string.setup_destination_server) { open(ServerEditActivity::class.java) },
                Action(R.string.setup_destination_phone_only) {
                    prefs.phoneOnly = true
                    refresh()
                },
            )
            StepId.Test -> listOf(Action(R.string.test_send) { testFrom(row) })
        }
        val buttons = listOf(row.btnPrimary, row.btnSecondary, row.btnThird)
        buttons.forEachIndexed { i, button -> show(button, actions.getOrNull(i)) }
        if (SetupChecklist.canWait(id)) show(row.btnThird, Action(R.string.setup_later) { putOff(id) })
        row.warning.showText(
            if (id == StepId.Battery || id == StepId.OemBackground) getString(R.string.setup_battery_warning) else null,
        )
    }

    private fun show(button: MaterialButton, action: Action?) {
        button.isVisible = action != null
        if (action == null) return
        button.setText(action.label)
        button.setOnClickListener { action.run() }
    }

    private fun putOff(id: StepId) {
        later += id
        picked = null
        refresh()
    }

    private fun testFrom(row: ItemSetupStepBinding) {
        runTest(row.btnPrimary, row.warning) {
            // The step closes once the test has passed, so repeat what happened below the list.
            binding.testResult.setTextColor(row.warning.currentTextColor)
            binding.testResult.showText(row.warning.text)
            refresh()
        }
    }

    private fun brandHint(state: DeviceState): String {
        val hint = when (SetupChecklist.oemFamily(state.manufacturer)) {
            OemFamily.Transsion -> R.string.setup_oem_transsion
            OemFamily.Xiaomi -> R.string.setup_oem_xiaomi
            OemFamily.Oppo -> R.string.setup_oem_oppo
            OemFamily.Vivo -> R.string.setup_oem_vivo
            OemFamily.Samsung -> R.string.setup_oem_samsung
            OemFamily.Huawei -> R.string.setup_oem_huawei
            null -> return ""
        }
        return getString(hint, brand(state), getString(R.string.setup_menus_vary))
    }

    private fun askForNotifications() {
        if (Build.VERSION.SDK_INT >= 33) requestNotifications.launch(Manifest.permission.POST_NOTIFICATIONS)
    }

    private fun open(screen: Class<*>) = startActivity(Intent(this, screen))

    private companion object {
        const val STATE_LATER = "later"
        const val STATE_PICKED = "picked"
    }
}
