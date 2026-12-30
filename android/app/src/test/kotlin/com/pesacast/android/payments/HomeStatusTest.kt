package com.pesacast.android.payments

import com.pesacast.android.model.MpesaTransaction
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import java.time.LocalDate
import java.time.ZoneId

class HomeStatusTest {
    private val now = 1_800_000_000_000L
    private val fine = HomeInputs(
        smsGranted = true, serviceRunning = true, online = true, desktopInUse = true, desktopConnected = true,
        servers = listOf(ServerInput(SERVER)),
    )
    private val noServer = fine.copy(servers = emptyList())

    private fun payment(ref: String, vararg d: Pair<Destination, Delivery>) = Payment(
        MpesaTransaction(direction = "received", amount = 1.0, from = "X", ref = ref, time = "2026-12-29T10:55:00+03:00", balance = 1.0),
        receivedAt = now, deliveries = d.toMap(),
    )
    private fun sent(at: Long = now) = Delivery(DeliveryState.Sent, at)
    private val waiting = Delivery(DeliveryState.Waiting, now)
    private fun notSent(at: Long = now) = Delivery(DeliveryState.NotSent, at, NotSentReason.Refused)
    private fun state(vararg p: Payment, unread: Int = 0) = PaymentsState(p.toList(), List(unread) { now })
    private fun kind(i: HomeInputs, s: PaymentsState = state(payment("A"))) = HomeStatus.of(i, s, now).kind

    private val waitingServer = state(payment("A", SERVER to waiting))
    private val waitingDesktop = state(payment("A", Destination.Desktop to waiting))

    @Test
    fun `without sms access nothing else matters`() {
        assertEquals(HomeKind.SmsOff, kind(fine.copy(smsGranted = false, serviceRunning = false), state(unread = 3)))
    }

    @Test
    fun `an unread message is never hidden behind working`() {
        val s = HomeStatus.of(fine, state(payment("A", SERVER to sent()), unread = 2), now)
        assertEquals(HomeKind.Unread, s.kind)
        assertEquals(2, s.count)
    }

    @Test
    fun `a phone that only uses the server is working, not disconnected`() {
        val serverOnly = fine.copy(desktopInUse = false, desktopConnected = false)
        val s = HomeStatus.of(serverOnly, state(payment("A", SERVER to sent(5))), now)
        assertEquals(HomeKind.Working, s.kind)
        assertEquals(5L, s.lastSentAt)
        assertEquals(setOf(SERVER), s.lastSentTo)
    }

    @Test
    fun `a failing server is reported only while something waits for it`() {
        val failing = fine.copy(servers = listOf(ServerInput(SERVER, failing = true)))
        assertEquals(HomeKind.ServerFailing, kind(failing, waitingServer))
        assertEquals(HomeKind.Working, kind(failing))
        assertEquals("sending normally takes a moment", HomeKind.Working, kind(fine, waitingServer))
    }

    @Test
    fun `offline matters only when there is a server to reach`() {
        assertEquals(HomeKind.Offline, kind(fine.copy(online = false)))
        assertEquals(HomeKind.Working, kind(noServer.copy(online = false)))
    }

    @Test
    fun `an absent computer matters only when a payment waits for it`() {
        val away = fine.copy(desktopConnected = false)
        assertEquals(HomeKind.ComputerAway, kind(away, waitingDesktop))
        assertEquals(HomeKind.Working, kind(away))
        assertEquals("a computer no longer in use is not missed", HomeKind.Working, kind(away.copy(desktopInUse = false), waitingDesktop))
    }

    @Test
    fun `a payment that failed for good is reported for a day and can be opened`() {
        val s = HomeStatus.of(fine, state(payment("A", SERVER to notSent())), now)
        assertEquals(HomeKind.NotDelivered, s.kind)
        assertEquals("A@2026-12-29T10:55:00+03:00", s.paymentKey)
        val old = now - 25L * 60 * 60 * 1000
        assertEquals(HomeKind.Working, kind(fine, state(payment("A", SERVER to notSent(old)))))
    }

    @Test
    fun `a server whose saved token was lost is not silently off`() {
        assertEquals(HomeKind.ServerCredentialsLost, kind(fine.copy(servers = listOf(ServerInput(SERVER, on = false, credentialsUnreadable = true)))))
    }

    @Test
    fun `no destination is said plainly, and an empty history is ready`() {
        assertEquals(HomeKind.PhoneOnly, kind(noServer.copy(desktopInUse = false, desktopConnected = false)))
        assertEquals(HomeKind.Ready, kind(fine, state()))
    }

    @Test
    fun `working without any delivery yet claims none`() {
        assertNull(HomeStatus.of(fine, state(payment("A")), now).lastSentAt)
    }

    @Test
    fun `an old failure does not matter once its destination is off`() {
        val s = state(payment("A", SERVER to notSent()))
        assertEquals(HomeKind.NotDelivered, kind(fine, s))
        assertEquals(HomeKind.Working, kind(fine.copy(servers = listOf(ServerInput(SERVER, on = false))), s))
    }

    @Test
    fun `turning a destination off is not reported as a failed delivery`() {
        val off = Delivery(DeliveryState.NotSent, now, NotSentReason.TurnedOff)
        assertEquals(HomeKind.Working, kind(fine, state(payment("A", SERVER to off))))
    }

    @Test
    fun `payments today are those received on that day where the shop is`() {
        val nairobi = ZoneId.of("Africa/Nairobi")
        val before = payment("A") // 10:55 on 29 December
        val afterMidnight = payment("B").let { it.copy(txn = it.txn.copy(time = "2026-12-30T00:05:00+03:00")) }
        val sentOut = afterMidnight.copy(txn = afterMidnight.txn.copy(direction = "sent", ref = "C"))
        val all = state(before, afterMidnight, sentOut)
        assertEquals(1, all.receivedOn(LocalDate.of(2026, 12, 30), nairobi))
        assertEquals(2, all.receivedOn(LocalDate.of(2026, 12, 29), ZoneId.of("UTC")))
        assertEquals(0, all.receivedOn(LocalDate.of(2026, 12, 31), nairobi))
    }

    @Test
    fun `with several servers the one that fails is reported, and its payments are counted once`() {
        val till = Destination("server-till")
        val books = Destination("server-books")
        val s = state(
            payment("A", SERVER to sent(), till to waiting, books to waiting),
            payment("B", SERVER to waiting),
        )
        val status = HomeStatus.of(
            fine.copy(servers = listOf(ServerInput(SERVER), ServerInput(till, failing = true), ServerInput(books, failing = true))), s, now,
        )
        assertEquals(HomeKind.ServerFailing, status.kind)
        assertEquals(till, status.server)
        assertEquals(1, status.count)
        assertEquals(true, status.severalServers)
        assertEquals(2, HomeStatus.of(fine.copy(online = false, servers = listOf(ServerInput(SERVER), ServerInput(till))), s, now).count)
    }

    @Test
    fun `a failure at a removed server is not reported`() {
        val gone = Destination("server-gone")
        assertEquals(HomeKind.Working, kind(fine, state(payment("A", SERVER to sent(), gone to notSent()))))
    }
}
