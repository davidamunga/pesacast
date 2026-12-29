package com.pesacast.android.ui

import android.content.Context
import com.pesacast.android.R
import com.pesacast.android.payments.ComputerKind
import com.pesacast.android.payments.ComputerStatus
import com.pesacast.android.payments.ServerKind
import com.pesacast.android.payments.ServerStatus
import com.pesacast.android.setup.TestReport
import com.pesacast.android.webhook.TestResult
import java.time.Instant

/** Words for the destinations, shared by the Destinations tab, their own screens and the test results. */
object DestinationText {
    fun at(context: Context, millis: Long): String = PaymentText.dayAndTime(context, Instant.ofEpochMilli(millis))

    fun state(context: Context, s: ComputerStatus): String = context.getString(
        when (s.kind) {
            ComputerKind.NotSetUp, ComputerKind.NotConnected -> R.string.computer_not_connected
            ComputerKind.Off -> R.string.destination_off
            ComputerKind.ConnectedWifi -> R.string.computer_connected_wifi
            ComputerKind.ConnectedBluetooth -> R.string.computer_connected_bluetooth
            ComputerKind.ConnectedBoth -> R.string.computer_connected_both
            ComputerKind.WifiFailed -> R.string.computer_wifi_failed
        },
    )

    fun detail(context: Context, s: ComputerStatus): String = when {
        s.kind == ComputerKind.Off -> context.getString(R.string.destination_off_detail)
        s.waiting > 0 -> context.resources.getQuantityString(R.plurals.destination_waiting, s.waiting, s.waiting)
        else -> lastSent(context, s.lastSentAt)
    }

    fun state(context: Context, s: ServerStatus): String = when (s.kind) {
        ServerKind.NotSetUp, ServerKind.Off -> context.getString(R.string.destination_off)
        ServerKind.CredentialsLost -> context.getString(R.string.server_credentials_lost)
        ServerKind.Paused -> context.getString(R.string.server_paused)
        ServerKind.Failing ->
            if (s.since == null) context.getString(R.string.server_failing)
            else context.getString(R.string.server_failing_since, at(context, s.since))
        ServerKind.Refused -> context.getString(R.string.server_refused)
        ServerKind.Ready -> context.getString(R.string.server_ready)
        ServerKind.Accepting -> context.getString(R.string.server_accepting)
    }

    fun detail(context: Context, s: ServerStatus): String {
        fun count(id: Int) = context.resources.getQuantityString(id, s.waiting, s.waiting)
        return when {
            s.waiting > 0 && s.kind == ServerKind.Failing -> count(R.plurals.destination_waiting_trying)
            s.waiting > 0 -> count(R.plurals.destination_waiting)
            s.kind == ServerKind.Off || s.kind == ServerKind.CredentialsLost -> context.getString(R.string.destination_off_detail)
            else -> lastSent(context, s.lastSentAt)
        }
    }

    private fun lastSent(context: Context, at: Long?): String =
        if (at == null) context.getString(R.string.destination_nothing_sent)
        else context.getString(R.string.destination_last_sent, at(context, at))

    /** One line for each destination that was tested, or should have been. */
    fun test(context: Context, r: TestReport): String = buildList {
        when (val server = r.server) {
            is TestResult.Success -> add(context.getString(R.string.test_server_ok))
            is TestResult.Failure -> add(context.getString(R.string.test_server_failed, sentence(server.message)))
            null -> Unit
        }
        if (r.desktops > 0) add(context.resources.getQuantityString(R.plurals.test_computer_ok, r.desktops, r.desktops))
        else if (r.computerMissed) add(context.getString(R.string.test_computer_away))
        if (r.nothingToTest) add(context.getString(R.string.test_nothing))
    }.joinToString("\n")

    fun sentence(text: String): String = if (text.isEmpty() || text.last() in ".!?") text else "$text."
}
