package com.pesacast.android.ui

import android.content.Context
import com.pesacast.android.R
import com.pesacast.android.payments.Destination
import com.pesacast.android.payments.HomeKind
import com.pesacast.android.payments.HomeStatus
import java.time.Instant

/** Words for [HomeStatus], used by the Payments screen and by the ongoing notification. */
object HomeText {
    fun title(context: Context, s: HomeStatus): String {
        fun plural(id: Int) = context.resources.getQuantityString(id, s.count, s.count)
        return when (s.kind) {
            HomeKind.SmsOff -> context.getString(R.string.status_sms_off)
            HomeKind.Stopped -> context.getString(R.string.status_stopped)
            HomeKind.Unread -> plural(R.plurals.status_unread)
            HomeKind.ServerCredentialsLost -> context.getString(if (s.severalServers) R.string.status_credentials_lost_one else R.string.status_credentials_lost)
            HomeKind.Offline -> context.getString(R.string.status_offline)
            HomeKind.ServerFailing, HomeKind.ComputerAway -> plural(R.plurals.status_not_sent_yet)
            HomeKind.NotDelivered -> plural(R.plurals.status_not_delivered)
            HomeKind.PhoneOnly -> context.getString(R.string.status_phone_only)
            HomeKind.Ready -> context.getString(R.string.status_ready)
            HomeKind.Working -> context.getString(R.string.status_working)
        }
    }

    /** [smsLastWorkingAt] is null if SMS access was never granted. */
    fun detail(context: Context, s: HomeStatus, smsLastWorkingAt: Long?): String = when (s.kind) {
        HomeKind.SmsOff ->
            if (smsLastWorkingAt == null) context.getString(R.string.status_sms_never_detail)
            else context.getString(
                R.string.status_sms_lost_detail,
                PaymentText.dayAndTime(context, Instant.ofEpochMilli(smsLastWorkingAt)),
            )
        HomeKind.Stopped -> context.getString(R.string.status_stopped_detail)
        HomeKind.Unread -> context.getString(R.string.status_unread_detail)
        HomeKind.ServerCredentialsLost -> context.getString(R.string.status_credentials_lost_detail)
        HomeKind.Offline ->
            if (s.count == 0) context.getString(R.string.status_offline_detail)
            else context.resources.getQuantityString(R.plurals.status_offline_waiting, s.count, s.count)
        HomeKind.ServerFailing -> context.getString(
            if (s.severalServers) R.string.status_server_failing_one_detail else R.string.status_server_failing_detail,
        )
        HomeKind.ComputerAway -> context.getString(R.string.status_computer_away_detail)
        HomeKind.NotDelivered -> context.getString(R.string.status_not_delivered_detail)
        HomeKind.PhoneOnly -> context.getString(R.string.status_phone_only_detail)
        HomeKind.Ready -> context.getString(R.string.status_ready_detail)
        HomeKind.Working -> {
            val at = s.lastSentAt
            if (at == null) context.getString(R.string.status_working_detail)
            else context.getString(
                R.string.status_working_sent,
                PaymentText.dayAndTime(context, Instant.ofEpochMilli(at)),
                context.getString(sentTo(s.lastSentTo)),
            )
        }
    }

    private fun sentTo(destinations: Set<Destination>): Int {
        val servers = destinations.count { it.isServer }
        val computer = Destination.Desktop in destinations
        return when {
            servers == 0 -> R.string.destination_desktop
            servers == 1 -> if (computer) R.string.destination_both else R.string.destination_server
            else -> if (computer) R.string.destination_both_several else R.string.destination_servers
        }
    }
}
