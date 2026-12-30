package com.pesacast.android.ui

import android.content.Intent
import android.view.View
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
import com.pesacast.android.payments.ServerStatus
import com.pesacast.android.payments.Tone
import com.pesacast.android.transport.TransportManager
import com.pesacast.android.webhook.Servers

/** The Destinations tab: where payments go, and what else can be added. */
class DestinationsPane(
    private val activity: ComponentActivity,
    private val binding: PaneDestinationsBinding,
    private val onChanged: () -> Unit,
) {
    private val transport = TransportManager.getInstance(activity)
    private var shownKinds: Any? = null
    private var serverRows = emptyMap<Destination, ItemDestinationBinding>()

    init {
        setUp(binding.computer, R.drawable.ic_computer, Destination.Desktop)
        name(binding.computer, activity.getString(R.string.computer_title), activity.getString(R.string.destination_desktop))

        setUp(binding.addComputer, R.drawable.ic_computer, R.string.add_row_computer, R.string.add_row_computer_detail)
        binding.addComputer.row.setOnClickListener { open(AddComputerActivity::class.java) }
        setUp(binding.addServer, R.drawable.ic_server, R.string.add_row_server, R.string.add_row_server_detail)
        setUp(binding.staffPhones, R.drawable.ic_phones, R.string.add_row_phones, R.string.add_row_phones_detail)
        binding.staffPhones.chevron.isVisible = false
        binding.staffPhones.row.isFocusable = true // read out as one item, although it cannot be opened

        setUp(binding.thisPhone, R.drawable.ic_phone, R.string.this_phone_row, R.string.this_phone_row_detail)
        binding.thisPhone.row.setOnClickListener { open(ThisPhoneActivity::class.java) }

        binding.btnTest.setOnClickListener { activity.runTest(binding.btnTest, binding.testResult) }
    }

    private fun setUp(row: ItemDestinationBinding, icon: Int, destination: Destination) {
        row.icon.setImageResource(icon)
        row.open.setOnClickListener { activity.startActivity(DestinationActivity.intent(activity, destination)) }
    }

    private fun name(row: ItemDestinationBinding, name: String, inSentence: String = name) {
        row.name.showText(name)
        row.toggle.contentDescription = activity.getString(R.string.destination_switch, inSentence)
    }

    private fun setUp(row: ItemAddBinding, icon: Int, name: Int, detail: Int) {
        row.icon.setImageResource(icon)
        row.name.setText(name)
        row.detail.setText(detail)
    }

    private fun open(screen: Class<*>) = activity.startActivity(Intent(activity, screen))

    fun render(snapshot: HomeSnapshot) {
        val computer = snapshot.computer
        val servers = snapshot.servers
        val hasComputer = computer.kind != ComputerKind.NotSetUp

        // A test result says nothing about destinations that have changed since.
        val kinds = computer.kind to servers.map { Triple(it.destination, it.label, it.kind) }
        if (kinds != shownKinds) binding.testResult.showText(null)
        shownKinds = kinds

        binding.current.isVisible = hasComputer || servers.isNotEmpty()
        binding.computer.root.isVisible = hasComputer
        show(
            binding.computer, DestinationText.state(activity, computer), DestinationText.detail(activity, computer),
            computer.kind.tone, off = computer.kind == ComputerKind.Off,
        ) {
            transport.setComputersEnabled(it)
            onChanged()
        }
        showServers(servers)

        binding.addComputer.name.setText(if (hasComputer) R.string.add_row_another_computer else R.string.add_row_computer)
        val full = servers.size >= Servers.MAX
        binding.addServer.name.setText(if (servers.isEmpty()) R.string.add_row_server else R.string.add_row_another_server)
        binding.addServer.detail.showText(
            if (full) activity.getString(R.string.add_row_server_full, Servers.MAX) else activity.getString(R.string.add_row_server_detail),
        )
        binding.addServer.chevron.isVisible = !full
        binding.addServer.row.setOnClickListener(if (full) null else View.OnClickListener { open(ServerEditActivity::class.java) })
        binding.addServer.row.isClickable = !full
        binding.addServer.row.isFocusable = true
        binding.testArea.isVisible = snapshot.inputs.serverOn || (hasComputer && computer.kind != ComputerKind.Off)
    }

    /** The rows stay the same views until a server is added or removed, so a switch keeps its focus. */
    private fun showServers(servers: List<ServerStatus>) {
        if (serverRows.keys.toList() != servers.map { it.destination }) {
            binding.servers.removeAllViews()
            serverRows = servers.associate { server ->
                val row = ItemDestinationBinding.inflate(activity.layoutInflater, binding.servers, true)
                setUp(row, R.drawable.ic_server, server.destination)
                server.destination to row
            }
        }
        for (server in servers) {
            val row = serverRows.getValue(server.destination)
            name(row, server.label)
            show(
                row, DestinationText.state(activity, server), DestinationText.detail(activity, server),
                server.kind.tone, off = server.off,
            ) {
                // Only settings that passed a test can be switched on, so go and test them.
                if (!transport.setServerEnabled(server.destination, it)) {
                    activity.startActivity(ServerEditActivity.intent(activity, server.destination))
                }
                onChanged()
            }
        }
    }

    private fun show(row: ItemDestinationBinding, state: String, detail: String, tone: Tone, off: Boolean, onSwitch: (Boolean) -> Unit) {
        row.state.showText(state)
        row.detail.showText(detail)
        row.state.setTextColor(ContextCompat.getColor(activity, if (off && tone == Tone.Ok) R.color.text_muted else tone.ink))
        row.toggle.bind(!off, onSwitch)
    }
}
