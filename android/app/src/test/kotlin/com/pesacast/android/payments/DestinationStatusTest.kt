package com.pesacast.android.payments

import com.pesacast.android.model.MpesaTransaction
import com.pesacast.android.webhook.WebhookStatus
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class DestinationStatusTest {
    private fun payment(ref: String, destination: Destination, state: DeliveryState, at: Long) = Payment(
        MpesaTransaction(direction = "received", amount = 1.0, from = "X", ref = ref, time = "2026-12-29T10:55:00+03:00", balance = 1.0),
        receivedAt = at, deliveries = mapOf(destination to Delivery(state, at)),
    )

    private fun computer(
        setUp: Boolean = true, on: Boolean = true, wifi: Boolean = false, bluetooth: Boolean = false,
        wifiFailed: Boolean = false, payments: PaymentsState = PaymentsState(),
    ) = ComputerStatus.of(setUp, on, wifi, bluetooth, wifiFailed, payments)

    private fun server(
        webhook: WebhookStatus = WebhookStatus(), unreadable: Boolean = false,
        on: Boolean = true, payments: PaymentsState = PaymentsState(),
    ) = ServerStatus.of(SERVER, "Till", unreadable, on, webhook, payments)

    private val sentOnce = PaymentsState(listOf(payment("A", SERVER, DeliveryState.Sent, 5)))

    @Test
    fun `a computer shows how it is connected`() {
        assertEquals(ComputerKind.ConnectedWifi, computer(wifi = true).kind)
        assertEquals(ComputerKind.ConnectedBluetooth, computer(bluetooth = true).kind)
        assertEquals(ComputerKind.ConnectedBoth, computer(wifi = true, bluetooth = true).kind)
        assertEquals(ComputerKind.NotConnected, computer().kind)
    }

    @Test
    fun `a computer that connects before anyone set it up is still shown`() {
        assertEquals(ComputerKind.NotSetUp, computer(setUp = false).kind)
        assertEquals(ComputerKind.ConnectedBluetooth, computer(setUp = false, bluetooth = true).kind)
    }

    @Test
    fun `a wifi server that could not start matters only while nothing is connected`() {
        assertEquals(ComputerKind.WifiFailed, computer(wifiFailed = true).kind)
        assertEquals(ComputerKind.ConnectedBluetooth, computer(wifiFailed = true, bluetooth = true).kind)
        assertEquals(ComputerKind.Off, computer(wifiFailed = true, on = false).kind)
    }

    @Test
    fun `last sent and waiting count only this destination`() {
        val payments = PaymentsState(
            listOf(
                payment("A", Destination.Desktop, DeliveryState.Waiting, 30),
                payment("B", SERVER, DeliveryState.Sent, 20),
                payment("C", Destination.Desktop, DeliveryState.Sent, 10),
                payment("D", Destination.Desktop, DeliveryState.NotSent, 40),
            ),
        )
        val s = computer(payments = payments)
        assertEquals(10L, s.lastSentAt)
        assertEquals(1, s.waiting)
        assertNull(computer().lastSentAt)
    }

    @Test
    fun `a server is ready until its first payment, then accepting`() {
        assertEquals(ServerKind.Off, server(on = false).kind)
        assertEquals(ServerKind.Ready, server().kind)
        assertEquals(ServerKind.Accepting, server(payments = sentOnce).kind)
    }

    @Test
    fun `a server that fails while payments wait says since when and when it tries next`() {
        val s = server(WebhookStatus(pending = 2, lastError = "HTTP 500", failingSince = 7, nextTryAt = 9), payments = sentOnce)
        assertEquals(ServerKind.Failing, s.kind)
        assertEquals(2, s.waiting)
        assertEquals(7L, s.since)
        assertEquals(9L, s.nextTryAt)
        assertEquals("HTTP 500", s.error)
    }

    @Test
    fun `refusing one payment is not an outage, and a bad token needs the user`() {
        assertEquals(ServerKind.Refused, server(WebhookStatus(lastError = "HTTP 400")).kind)
        assertEquals(ServerKind.Paused, server(WebhookStatus(pending = 1, lastError = "HTTP 401", paused = true)).kind)
    }

    @Test
    fun `payments given up on are counted for their own server`() {
        val payments = PaymentsState(
            listOf(
                payment("A", SERVER, DeliveryState.NotSent, 1),
                payment("B", SERVER, DeliveryState.Waiting, 2),
                payment("C", Destination("server-2"), DeliveryState.NotSent, 3),
            ),
        )
        assertEquals(1, server(payments = payments).notSent)
    }

    @Test
    fun `lost credentials are shown as lost, not just as off`() {
        assertEquals(ServerKind.CredentialsLost, server(unreadable = true, on = false).kind)
    }

    @Test
    fun `what was sent to one server says nothing about another`() {
        val other = ServerStatus.of(Destination("server-2"), "Books", false, true, WebhookStatus(), sentOnce)
        assertEquals(ServerKind.Ready, other.kind)
        assertNull(other.lastSentAt)
    }
}
