package com.pesacast.android.ui

import android.content.Context
import android.view.Gravity
import android.view.View
import android.view.ViewGroup.LayoutParams.MATCH_PARENT
import android.view.ViewGroup.LayoutParams.WRAP_CONTENT
import android.widget.LinearLayout
import androidx.core.view.children
import com.pesacast.android.R
import com.pesacast.android.payments.DeliveryState
import com.pesacast.android.payments.Destination
import com.pesacast.android.payments.MPESA_ZONE
import com.pesacast.android.payments.Money
import com.pesacast.android.payments.Payment
import com.pesacast.android.payments.PaymentRows
import com.pesacast.android.payments.TotalNote
import java.time.Instant
import java.time.LocalDate
import java.time.format.DateTimeFormatter
import java.util.Locale

private val TIME = DateTimeFormatter.ofPattern("h:mm a", Locale.US).withZone(MPESA_ZONE)
private val DAY = DateTimeFormatter.ofPattern("d MMM", Locale.US)
private val DAY_YEAR = DateTimeFormatter.ofPattern("d MMM yyyy", Locale.US)

/** Words for a payment, shared by the list, search and detail screens. */
object PaymentText {
    fun time(at: Instant): String = TIME.format(at)
    fun time(at: Long): String = time(Instant.ofEpochMilli(at))

    fun day(context: Context, date: LocalDate): String {
        val today = LocalDate.now(MPESA_ZONE)
        return when {
            date == today -> context.getString(R.string.today)
            date == today.minusDays(1) -> context.getString(R.string.yesterday)
            date.year == today.year -> DAY.format(date)
            else -> DAY_YEAR.format(date)
        }
    }

    /** The time alone for today, otherwise with the day. */
    fun dayAndTime(context: Context, at: Instant): String {
        val date = PaymentRows.dateOf(at)
        return if (date == LocalDate.now(MPESA_ZONE)) time(at)
        else context.getString(R.string.detail_joined, day(context, date), time(at))
    }

    fun fullDate(at: Instant): String = "${DAY_YEAR.format(PaymentRows.dateOf(at))}, ${time(at)}"

    fun amount(context: Context, p: Payment): String =
        context.getString(if (p.txn.isReceived) R.string.amount_in else R.string.amount_out, Money.format(p.txn.amount))

    fun amountWithCurrency(context: Context, p: Payment): String =
        context.getString(if (p.txn.isReceived) R.string.amount_in_kes else R.string.amount_out_kes, Money.format(p.txn.amount))

    /** What still stands between this payment and its destinations, or null if nothing does. */
    fun problem(context: Context, p: Payment): String? {
        fun state(d: Destination) = p.deliveries[d]?.state
        return when {
            p.deliveries.values.any { it.state == DeliveryState.NotSent } -> R.string.row_not_sent
            state(Destination.Server) == DeliveryState.Waiting -> R.string.row_waiting_server
            state(Destination.Desktop) == DeliveryState.Waiting -> R.string.row_waiting_desktop
            else -> null
        }?.let(context::getString)
    }

    fun direction(context: Context, p: Payment): String = when (p.txn.direction) {
        "received" -> context.getString(R.string.direction_received)
        "sent" -> context.getString(R.string.direction_sent)
        "paid" -> context.getString(R.string.direction_paid)
        "withdrawn" -> context.getString(R.string.direction_withdrawn)
        "airtime" -> context.getString(R.string.direction_airtime)
        "fuliza" -> context.getString(R.string.direction_fuliza)
        else -> p.txn.direction
    }

    fun note(context: Context, note: TotalNote): String = when (note) {
        is TotalNote.Unread -> context.resources.getQuantityString(R.plurals.total_note_unread, note.count, note.count)
        is TotalNote.NoSmsAccess -> {
            val from = dayAndTime(context, Instant.ofEpochMilli(note.from))
            when (val to = note.to?.let { dayAndTime(context, Instant.ofEpochMilli(it)) }) {
                null -> context.getString(R.string.total_note_no_sms, from)
                from -> context.getString(R.string.total_note_no_sms_brief, from)
                else -> context.getString(R.string.total_note_no_sms_range, from, to)
            }
        }
    }
}

const val LARGE_TEXT = 1.3f

/** At large text sizes a name and an amount no longer fit side by side, so stack them. */
fun LinearLayout.stackIfLargeText() {
    if (resources.configuration.fontScale < LARGE_TEXT) return
    orientation = LinearLayout.VERTICAL
    gravity = Gravity.START
    children.forEach { child: View ->
        child.layoutParams = LinearLayout.LayoutParams(MATCH_PARENT, WRAP_CONTENT)
    }
}
