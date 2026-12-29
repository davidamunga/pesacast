package com.pesacast.android.ui

import android.content.Intent
import androidx.activity.ComponentActivity
import androidx.core.content.ContextCompat
import androidx.core.view.isVisible
import com.pesacast.android.R
import com.pesacast.android.databinding.ItemAddBinding
import com.pesacast.android.databinding.ItemDestinationBinding
import com.pesacast.android.databinding.PaneDestinationsBinding
import com.pesacast.android.payments.ComputerKind
import com.pesacast.android.payments.Destination
import com.pesacast.android.payments.HomeSnapshot
import com.pesacast.android.payments.ServerKind
import com.pesacast.android.payments.Tone
import com.pesacast.android.transport.TransportManager

/** The Destinations tab: where payments go, and what else can be added. */
class DestinationsPane(
    private val activity: ComponentActivity,
    private val binding: PaneDestinationsBinding,
    private val onChanged: () -> Unit,
) {
    private val transport = TransportManager.getInstance(activity)
    private var shownKinds: Any? = null

    init {
        setUp(binding.computer, R.drawable.ic_computer, R.string.computer_title, R.string.destination_desktop, Destination.Desktop)
        setUp(binding.server, R.drawable.ic_server, R.string.server_title, R.string.destination_server, Destination.Server)

        setUp(binding.addComputer, R.drawable.ic_computer, R.string.add_row_computer, R.string.add_row_computer_detail)
        binding.addComputer.row.setOnClickListener { open(AddComputerActivity::class.java) }
        setUp(binding.addServer, R.drawable.ic_server, R.string.add_row_server, R.string.add_row_server_detail)
        binding.addServer.row.setOnClickListener { open(ServerEditActivity::class.java) }
        setUp(binding.staffPhones, R.drawable.ic_phones, R.string.add_row_phones, R.string.add_row_phones_detail)
        binding.staffPhones.chevron.isVisible = false
        binding.staffPhones.row.isFocusable = true // read out as one item, although it cannot be opened

        setUp(binding.thisPhone, R.drawable.ic_phone, R.string.this_phone_row, R.string.this_phone_row_detail)
        binding.thisPhone.row.setOnClickListener { open(ThisPhoneActivity::class.java) }

        binding.btnTest.setOnClickListener { activity.runTest(binding.btnTest, binding.testResult) }
    }

    private fun setUp(row: ItemDestinationBinding, icon: Int, name: Int, inSentence: Int, destination: Destination) {
        row.icon.setImageResource(icon)
        row.name.setText(name)
        row.toggle.contentDescription = activity.getString(R.string.destination_switch, activity.getString(inSentence))
        row.open.setOnClickListener { activity.startActivity(DestinationActivity.intent(activity, destination)) }
    }

    private fun setUp(row: ItemAddBinding, icon: Int, name: Int, detail: Int) {
        row.icon.setImageResource(icon)
        row.name.setText(name)
        row.detail.setText(detail)
    }

    private fun open(screen: Class<*>) = activity.startActivity(Intent(activity, screen))

    fun render(snapshot: HomeSnapshot) {
        val computer = snapshot.computer
        val server = snapshot.server
        val hasComputer = computer.kind != ComputerKind.NotSetUp
        val hasServer = server.kind != ServerKind.NotSetUp

        // A test result says nothing about destinations that have changed since.
        val kinds = computer.kind to server.kind
        if (kinds != shownKinds) binding.testResult.showText(null)
        shownKinds = kinds

        binding.current.isVisible = hasComputer || hasServer
        binding.computer.root.isVisible = hasComputer
        show(
            binding.computer, DestinationText.state(activity, computer), DestinationText.detail(activity, computer),
            computer.kind.tone, off = computer.kind == ComputerKind.Off,
        ) {
            transport.setComputersEnabled(it)
            onChanged()
        }
        binding.server.root.isVisible = hasServer
        show(
            binding.server, DestinationText.state(activity, server), DestinationText.detail(activity, server),
            server.kind.tone, off = server.kind == ServerKind.Off || server.kind == ServerKind.CredentialsLost,
        ) {
            // Only settings that passed a test can be switched on, so go and test them.
            if (!transport.setServerEnabled(it)) open(ServerEditActivity::class.java)
            onChanged()
        }

        binding.addComputer.name.setText(if (hasComputer) R.string.add_row_another_computer else R.string.add_row_computer)
        binding.addServer.root.isVisible = !hasServer
        binding.testArea.isVisible = snapshot.inputs.serverOn || (hasComputer && computer.kind != ComputerKind.Off)
    }

    private fun show(row: ItemDestinationBinding, state: String, detail: String, tone: Tone, off: Boolean, onSwitch: (Boolean) -> Unit) {
        row.state.showText(state)
        row.detail.showText(detail)
        row.state.setTextColor(ContextCompat.getColor(activity, if (off && tone == Tone.Ok) R.color.text_muted else tone.ink))
        row.toggle.bind(!off, onSwitch)
    }
}
