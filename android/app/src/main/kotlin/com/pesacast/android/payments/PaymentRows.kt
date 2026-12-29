package com.pesacast.android.payments

import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId

/** M-PESA times are always East Africa Time, whatever the phone's own time zone is. */
val MPESA_ZONE: ZoneId = ZoneId.of("Africa/Nairobi")

/** Why a day's total may be too low. */
sealed class TotalNote {
    data class Unread(val count: Int) : TotalNote()
    data class NoSmsAccess(val from: Long, val to: Long?) : TotalNote()
}

sealed class PaymentRow {
    /** The payment that just came in, shown large. */
    data class Arrival(val payment: Payment) : PaymentRow()
    data class Day(val date: LocalDate, val receivedCents: Long, val note: TotalNote?) : PaymentRow()
    data class Item(val payment: Payment) : PaymentRow()
}

object PaymentRows {
    const val JUST_NOW_MS = 2L * 60 * 1000

    fun build(state: PaymentsState, gap: SmsAccessLog.Gap?, now: Long): List<PaymentRow> {
        val sorted = state.payments.sortedByDescending { it.occurredAt }
        val arrival = state.payments
            .filter { it.txn.isReceived && now - it.receivedAt in 0 until JUST_NOW_MS }
            .maxByOrNull { it.receivedAt }

        return buildList {
            arrival?.let { add(PaymentRow.Arrival(it)) }
            sorted.groupBy { dateOf(it.occurredAt) }.forEach { (date, payments) ->
                add(PaymentRow.Day(date, receivedCents(payments), noteFor(date, state, gap, now)))
                payments.filter { it !== arrival }.forEach { add(PaymentRow.Item(it)) }
            }
        }
    }

    fun receivedCents(payments: List<Payment>): Long =
        payments.filter { it.txn.isReceived }.sumOf { Math.round(it.txn.amount * 100) }

    fun dateOf(at: Instant): LocalDate = at.atZone(MPESA_ZONE).toLocalDate()

    private fun noteFor(date: LocalDate, s: PaymentsState, gap: SmsAccessLog.Gap?, now: Long): TotalNote? {
        if (gap != null) {
            val from = dateOf(Instant.ofEpochMilli(gap.from))
            val to = dateOf(Instant.ofEpochMilli(gap.to ?: now))
            if (date in from..to) return TotalNote.NoSmsAccess(gap.from, gap.to)
        }
        val unread = s.unread.count { dateOf(Instant.ofEpochMilli(it)) == date }
        return if (unread > 0) TotalNote.Unread(unread) else null
    }
}

enum class DirectionFilter { All, Received, Sent }

object PaymentSearch {
    /** Matches name, M-PESA code, phone number (07… or 2547…) or amount. A blank query matches everything. */
    fun filter(payments: List<Payment>, query: String, direction: DirectionFilter): List<Payment> {
        val q = query.trim()
        val digits = q.filter(Char::isDigit)
        val amount = q.replace(",", "").removePrefix("KES").removePrefix("Ksh").trim()
        val amountLike = Regex("""\d+(\.\d{0,2})?""").matches(amount)
        val phoneLike = digits.length >= 3 && q.all { it.isDigit() || it in " +-" }
        return payments.filter { p ->
            val directionOk = when (direction) {
                DirectionFilter.All -> true
                DirectionFilter.Received -> p.txn.isReceived
                DirectionFilter.Sent -> !p.txn.isReceived
            }
            directionOk && (
                q.isEmpty() ||
                    p.txn.from.contains(q, ignoreCase = true) ||
                    p.txn.ref.contains(q, ignoreCase = true) ||
                    (amountLike && "%.2f".format(java.util.Locale.US, p.txn.amount).startsWith(amount)) ||
                    (phoneLike && p.phone?.let { local(it).contains(local(digits)) } == true)
                )
        }.sortedByDescending { it.occurredAt }
    }

    private fun local(number: String) = if (number.startsWith("254")) "0" + number.drop(3) else number
}
