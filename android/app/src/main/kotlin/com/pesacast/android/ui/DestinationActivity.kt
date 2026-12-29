package com.pesacast.android.ui

import android.content.Context
import android.content.Intent
import android.content.res.ColorStateList
import android.os.Bundle
import android.widget.LinearLayout
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import androidx.core.view.isVisible
import com.google.android.material.button.MaterialButton
import com.google.android.material.dialog.MaterialAlertDialogBuilder
import com.pesacast.android.R
import com.pesacast.android.databinding.ActivityDestinationBinding
import com.pesacast.android.databinding.ItemDetailFieldBinding
import com.pesacast.android.payments.ComputerKind
import com.pesacast.android.payments.ComputerStatus
import com.pesacast.android.payments.Destination
import com.pesacast.android.payments.HomeSnapshot
import com.pesacast.android.payments.ServerKind
import com.pesacast.android.payments.ServerStatus
import com.pesacast.android.payments.Tone
import com.pesacast.android.transport.TransportManager

/** One destination: whether it works, its settings, a test, and how to remove it. */
class DestinationActivity : AppCompatActivity() {

    private lateinit var binding: ActivityDestinationBinding
    private lateinit var home: HomeWatcher
    private val transport by lazy { TransportManager.getInstance(this) }
    private var shownFields: List<Field>? = null

    /** [wide] puts the value on its own line, for values too long to sit beside the label. */
    private data class Field(val label: Int, val value: String, val wide: Boolean = false)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        binding = ActivityDestinationBinding.inflate(layoutInflater)
        setContentView(binding.root)
        binding.root.padForSystemBars()
        binding.btnBack.setOnClickListener { finish() }

        val destination = if (intent.getBooleanExtra(EXTRA_SERVER, false)) Destination.Server else Destination.Desktop
        binding.btnTest.setOnClickListener { runTest(binding.btnTest, binding.testResult, destination) { home.refresh() } }
        when (destination) {
            Destination.Desktop -> setUpComputer()
            Destination.Server -> setUpServer()
        }
        home = HomeWatcher(this) { if (destination == Destination.Server) showServer(it) else showComputer(it.computer) }
    }

    override fun onResume() {
        super.onResume()
        home.refresh()
    }

    // MARK: - Computer

    private fun setUpComputer() {
        binding.title.setText(R.string.computer_title)
        binding.btnChange.setText(R.string.computer_connection)
        binding.btnChange.setOnClickListener { startActivity(Intent(this, AddComputerActivity::class.java)) }
        binding.btnRemove.setText(R.string.computer_remove)
        binding.removeNote.setText(R.string.computer_remove_note)
        binding.btnRemove.setOnClickListener {
            confirmRemoval(R.string.computer_remove_confirm_title, getString(R.string.computer_remove_confirm_body)) {
                transport.removeComputers()
            }
        }
    }

    private fun showComputer(s: ComputerStatus) {
        if (s.kind == ComputerKind.NotSetUp) return finish()
        val failed = s.kind == ComputerKind.WifiFailed
        showState(
            DestinationText.state(this, s), s.kind.tone, off = s.kind == ComputerKind.Off,
            problem = if (failed) getString(R.string.computer_wifi_failed_detail) else null,
        )
        binding.toggle.bind(s.kind != ComputerKind.Off) {
            transport.setComputersEnabled(it)
            home.refresh()
        }
        binding.btnTest.isVisible = s.kind != ComputerKind.Off
        showFields(
            buildList {
                add(Field(R.string.field_last_sent, timeOrNever(s.lastSentAt)))
                if (s.waiting > 0) add(Field(R.string.field_waiting, payments(s.waiting)))
            },
        )
    }

    // MARK: - Server

    private fun setUpServer() {
        binding.title.setText(R.string.server_title)
        binding.btnRemove.setText(R.string.server_remove)
        binding.removeNote.setText(R.string.server_remove_note)
        binding.btnRemove.setOnClickListener {
            val waiting = transport.webhook.status.value.pending
            val lost = if (waiting == 0) "" else "\n\n" + resources.getQuantityString(R.plurals.server_remove_confirm_waiting, waiting, waiting)
            confirmRemoval(R.string.server_remove_confirm_title, getString(R.string.server_remove_confirm_body) + lost) {
                transport.removeServer()
            }
        }
        binding.btnGuide.isVisible = true
        binding.btnGuide.setOnClickListener { openWebPage(getString(R.string.url_server_guide)) }
    }

    private fun editServer() = startActivity(Intent(this, ServerEditActivity::class.java))

    private fun showServer(snapshot: HomeSnapshot) {
        val s = snapshot.server
        if (s.kind == ServerKind.NotSetUp) return finish()
        val off = s.kind == ServerKind.Off || s.kind == ServerKind.CredentialsLost
        showState(DestinationText.state(this, s), s.kind.tone, off, problemOf(s))
        binding.toggle.bind(!off) {
            // Only settings that passed a test can be switched on, so go and test them.
            if (!transport.setServerEnabled(it)) editServer()
            home.refresh()
        }
        binding.btnTest.isVisible = !off
        // A server that rejects the token will do so again, so changing it comes first there.
        val fixFirst = s.kind == ServerKind.Paused
        binding.btnPrimary.isVisible = fixFirst || (s.waiting > 0 && s.kind == ServerKind.Failing)
        showAction(binding.btnPrimary, change = fixFirst)
        showAction(binding.btnChange, change = !fixFirst)
        binding.keptNote.isVisible = s.waiting > 0
        val settings = transport.webhookSettings
        fun saved(value: String) = getString(if (value.isEmpty()) R.string.field_none else R.string.field_saved)
        showFields(
            buildList {
                if (s.waiting > 0) add(Field(R.string.field_waiting, payments(s.waiting)))
                s.nextTryAt?.let { add(Field(R.string.field_next_try, DestinationText.at(this@DestinationActivity, it))) }
                add(Field(R.string.field_last_sent, timeOrNever(s.lastSentAt)))
                add(Field(R.string.server_address, settings.url, wide = true))
                if (s.kind != ServerKind.CredentialsLost) {
                    add(Field(R.string.server_field_token, saved(settings.token)))
                    add(Field(R.string.server_field_secret, saved(settings.secret)))
                }
            },
        )
    }

    private fun showAction(button: MaterialButton, change: Boolean) {
        button.setText(if (change) R.string.server_change else R.string.server_try_again)
        button.setOnClickListener { if (change) editServer() else transport.webhook.kick() }
    }

    private fun problemOf(s: ServerStatus): String? = when (s.kind) {
        ServerKind.CredentialsLost -> getString(R.string.server_credentials_lost_detail)
        ServerKind.Paused -> getString(R.string.server_paused_detail, s.error.orEmpty().trimEnd('.'))
        ServerKind.Failing, ServerKind.Refused -> DestinationText.sentence(s.error.orEmpty())
        else -> null
    }

    // MARK: - Shared

    private fun showState(state: String, tone: Tone, off: Boolean, problem: String?) {
        binding.stateRow.isVisible = problem == null
        binding.problem.isVisible = problem != null
        if (problem == null) {
            binding.stateIcon.showTone(tone)
            binding.stateIcon.isVisible = !off
            binding.stateText.showText(state)
        } else {
            binding.problem.backgroundTintList = ColorStateList.valueOf(ContextCompat.getColor(this, tone.tint))
            binding.problemIcon.showTone(tone)
            binding.problemTitle.showText(state)
            binding.problemDetail.showText(problem)
        }
    }

    private fun showFields(fields: List<Field>) {
        if (fields == shownFields) return // keeps a text selection alive
        shownFields = fields
        binding.fields.removeAllViews()
        for (field in fields) {
            val row = ItemDetailFieldBinding.inflate(layoutInflater, binding.fields, true)
            row.label.setText(field.label)
            row.value.text = field.value
            if (field.wide) {
                row.row.orientation = LinearLayout.VERTICAL
                val full = LinearLayout.LayoutParams.MATCH_PARENT
                val wrap = LinearLayout.LayoutParams.WRAP_CONTENT
                row.label.layoutParams = LinearLayout.LayoutParams(full, wrap)
                row.value.layoutParams = LinearLayout.LayoutParams(full, wrap)
            } else {
                row.row.stackIfLargeText()
            }
        }
    }

    private fun timeOrNever(at: Long?) = if (at == null) getString(R.string.field_never) else DestinationText.at(this, at)

    private fun payments(count: Int) = resources.getQuantityString(R.plurals.search_count, count, count)

    private fun confirmRemoval(title: Int, message: String, remove: () -> Unit) {
        MaterialAlertDialogBuilder(this)
            .setTitle(title)
            .setMessage(message)
            .setNegativeButton(R.string.cancel, null)
            .setPositiveButton(R.string.computer_remove_confirm_action) { _, _ ->
                remove()
                finish()
            }
            .show()
    }

    companion object {
        private const val EXTRA_SERVER = "com.pesacast.android.extra.SERVER"

        fun intent(context: Context, destination: Destination) =
            Intent(context, DestinationActivity::class.java).putExtra(EXTRA_SERVER, destination == Destination.Server)
    }
}
