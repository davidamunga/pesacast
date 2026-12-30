package com.pesacast.android.payments

import com.pesacast.android.model.MpesaTransaction
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.Instant

class PaymentRowsTest {
    private fun ms(iso: String) = Instant.parse(iso).toEpochMilli()
    private val now = ms("2026-12-29T09:00:00Z") // 12:00 in Nairobi

    private fun payment(ref: String, time: String, amount: Double = 100.0, direction: String = "received", receivedAt: Long = 0, name: String = "JANE", phone: String? = null) =
        Payment(MpesaTransaction(direction = direction, amount = amount, from = name, ref = ref, time = time, balance = 0.0), receivedAt, phone)

    private val today = payment("A", "2026-12-29T10:55:00+03:00", 3200.0)
    private val sentToday = payment("B", "2026-12-29T10:15:00+03:00", 100.0, "paid")
    private val cents = payment("C", "2026-12-29T09:40:00+03:00", 570.5)
    private val yesterday = payment("D", "2026-12-28T18:20:00+03:00", 850.0)
    private fun build(vararg p: Payment, unread: List<Long> = emptyList(), gap: SmsAccessLog.Gap? = null) =
        PaymentRows.build(PaymentsState(p.toList(), unread), gap, now)
    private fun days(rows: List<PaymentRow>) = rows.filterIsInstance<PaymentRow.Day>()

    @Test
    fun `payments are grouped by Nairobi day with only money received in the total`() {
        val rows = build(yesterday, cents, today, sentToday)
        assertEquals(listOf(Received(377_050, 0), Received(85_000, 0)), days(rows).map { it.received })
        assertEquals(listOf("A", "B", "C", "D"), rows.filterIsInstance<PaymentRow.Item>().map { it.payment.txn.ref })
    }

    private fun Payment.till() = copy(txn = txn.copy(account = "till"))

    @Test
    fun `a till has its own total, and money that only moved is in none`() {
        val rows = build(
            today,
            cents.till(),
            payment("S", "2026-12-29T09:50:00+03:00", 570.5, "settlement_in").till(),
            payment("S", "2026-12-29T09:50:00+03:00", 570.5, "settlement_out").till(),
            payment("E", "2026-12-29T09:55:00+03:00", 50.0, "deposited"),
            payment("F", "2026-12-29T09:56:00+03:00", 60.0, "reversed"),
        )
        assertEquals(Received(320_000, 57_050), days(rows).single().received)
        assertEquals("both entries of the settlement are there", 6, rows.count { it is PaymentRow.Item })
        val all = rows.filterIsInstance<PaymentRow.Item>().map { it.payment }
        fun find(d: DirectionFilter, account: String? = null) = PaymentSearch.filter(all, "", d, account).map { it.txn.ref }
        assertEquals(3, find(DirectionFilter.All, "till").size)
        assertEquals(listOf("C"), find(DirectionFilter.Received, "till"))
        assertEquals(listOf("A"), find(DirectionFilter.Received, "mpesa"))
        assertEquals(listOf("F", "E", "S", "S"), find(DirectionFilter.Moved))
        assertEquals(listOf("F", "E"), find(DirectionFilter.Moved, "mpesa"))
        assertEquals(emptyList<Payment>(), PaymentSearch.filter(all, "", DirectionFilter.Sent))
    }

    @Test
    fun `a payment just after midnight in Nairobi belongs to the new day`() {
        val late = payment("L", "2026-12-29T00:05:00+03:00") // still 28 December in UTC
        assertEquals("2026-12-29", days(build(late)).single().date.toString())
    }

    @Test
    fun `a payment that just arrived is shown once, large, and still counted`() {
        val fresh = today.copy(receivedAt = now - 10_000)
        val rows = build(fresh, cents)
        assertEquals(PaymentRow.Arrival(fresh), rows.first())
        assertEquals(Received(377_050, 0), days(rows).single().received)
        assertEquals(listOf("C"), rows.filterIsInstance<PaymentRow.Item>().map { it.payment.txn.ref })
        assertTrue(build(today.copy(receivedAt = now - PaymentRows.JUST_NOW_MS)).none { it is PaymentRow.Arrival })
        assertTrue("money going out is not announced", build(sentToday.copy(receivedAt = now)).none { it is PaymentRow.Arrival })
    }

    @Test
    fun `totals say when they may be too low`() {
        val unread = build(today, yesterday, unread = listOf(now - 60_000))
        assertEquals(listOf(TotalNote.Unread(1), null), days(unread).map { it.note })

        val lost = SmsAccessLog.Gap(ms("2026-12-29T08:02:00Z"), null)
        assertEquals(listOf(TotalNote.NoSmsAccess(lost.from, null), null), days(build(today, yesterday, gap = lost)).map { it.note })

        val overnight = SmsAccessLog.Gap(ms("2026-12-28T18:00:00Z"), ms("2026-12-29T05:00:00Z"))
        assertTrue(days(build(today, yesterday, gap = overnight)).all { it.note is TotalNote.NoSmsAccess })
        assertNull(days(build(today)).single().note)
    }

    @Test
    fun `search matches name, code, amount and phone`() {
        val all = listOf(
            payment("RKA12345XB", "2026-12-29T10:55:00+03:00", 3200.0, name = "MWANGAZA WHOLESALERS", phone = "254712345678"),
            payment("UBS99999ZZ", "2026-12-28T10:55:00+03:00", 570.5, "sent", name = "BRIAN OTIENO", phone = "0722000111"),
        )
        fun find(q: String, d: DirectionFilter = DirectionFilter.All) = PaymentSearch.filter(all, q, d).map { it.txn.ref }
        assertEquals(2, find("").size)
        assertEquals(listOf("RKA12345XB"), find("mwang"))
        assertEquals(listOf("RKA12345XB"), find("rka123"))
        assertEquals(listOf("RKA12345XB"), find("3,200"))
        assertEquals(listOf("RKA12345XB"), find("KES 3200.00"))
        assertEquals(listOf("RKA12345XB"), find("0712 345"))
        assertEquals(listOf("UBS99999ZZ"), find("+254 722"))
        assertEquals(listOf("UBS99999ZZ"), find("", DirectionFilter.Sent))
        assertEquals(emptyList<String>(), find("otieno", DirectionFilter.Received))
        assertEquals(emptyList<String>(), find("nobody"))
    }

    @Test
    fun `cents are shown whenever there are any`() {
        assertEquals("3,200", Money.format(3200.0))
        assertEquals("570.50", Money.format(570.5))
        assertEquals("0.59", Money.format(0.59))
        assertEquals("1,234,567.89", Money.format(1234567.89))
    }
}
