package com.pesacast.android.payments

import com.pesacast.android.model.MpesaTransaction
import com.pesacast.android.webhook.Servers
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File

class PaymentStoreTest {
    @get:Rule val folder = TemporaryFolder()

    private var now = 1_000_000_000_000L
    private val file by lazy { File(folder.root, "payments.json") }

    private fun store(maxItems: Int = 1_000) = PaymentStore(file, maxItems = maxItems, now = { now })
    private fun txn(ref: String, amount: Double = 100.0) = MpesaTransaction(
        direction = "received", amount = amount, from = "JANE WANJIKU", ref = ref,
        time = "2026-12-29T10:55:00+03:00", balance = 500.0,
    )
    private fun PaymentStore.server(ref: String) = find(Payment.keyOf(txn(ref)))?.deliveries?.get(SERVER)
    private fun PaymentStore.desktop(ref: String) = find(Payment.keyOf(txn(ref)))?.deliveries?.get(Destination.Desktop)
    private val both = setOf(Destination.Desktop, SERVER)

    @Test
    fun `payments, phone numbers and deliveries survive a restart`() {
        store().apply {
            add(txn("A"), "0712345678", both)
            markSent(Payment.keyOf(txn("A")), Destination.Desktop)
            addUnread()
        }
        val again = store()
        val p = again.state.value.payments.single()
        assertEquals(txn("A"), p.txn)
        assertEquals("0712345678", p.phone)
        assertEquals(DeliveryState.Sent, again.desktop("A")?.state)
        assertEquals("the webhook queue is on disk, so it is still waiting", DeliveryState.Waiting, again.server("A")?.state)
        assertEquals(listOf(now), again.state.value.unread)
    }

    @Test
    fun `a payment waiting for a desktop is not still waiting after a restart`() {
        store().add(txn("A"), null, both)
        val d = store().desktop("A")
        assertEquals(DeliveryState.NotSent, d?.state)
        assertEquals(NotSentReason.Interrupted, d?.reason)
    }

    @Test
    fun `newest comes first and the same message is kept once`() {
        val s = store()
        assertTrue(s.add(txn("A"), null, emptySet()))
        assertTrue(s.add(txn("B"), null, emptySet()))
        assertFalse(s.add(txn("A"), null, emptySet()))
        assertEquals(listOf("B", "A"), s.state.value.payments.map { it.txn.ref })
    }

    @Test
    fun `one link giving up does not undo another link's success`() {
        val s = store()
        s.add(txn("A"), null, both)
        val key = Payment.keyOf(txn("A"))
        s.markSent(key, Destination.Desktop)
        s.markNotSent(key, Destination.Desktop, NotSentReason.Interrupted)
        assertEquals(DeliveryState.Sent, s.desktop("A")?.state)
    }

    @Test
    fun `giving up is ignored for a destination the payment was never meant for`() {
        val s = store()
        s.add(txn("A"), null, emptySet())
        s.markNotSent(Payment.keyOf(txn("A")), Destination.Desktop, NotSentReason.Interrupted)
        assertNull(s.desktop("A"))
    }

    @Test
    fun `a refused payment can wait again after the user resends it`() {
        val s = store()
        s.add(txn("A"), null, both)
        val key = Payment.keyOf(txn("A"))
        s.markNotSent(key, SERVER, NotSentReason.Refused)
        assertEquals(NotSentReason.Refused, s.server("A")?.reason)
        s.markWaiting(key, SERVER)
        assertEquals(DeliveryState.Waiting, s.server("A")?.state)
        assertNull(s.server("A")?.reason)
    }

    @Test
    fun `history is bounded by count and by age`() {
        val s = store(maxItems = 2)
        listOf("A", "B", "C").forEach { s.add(txn(it), null, emptySet()) }
        assertEquals(listOf("C", "B"), s.state.value.payments.map { it.txn.ref })
        s.addUnread()
        now += 91L * 24 * 60 * 60 * 1000
        val later = store()
        assertTrue(later.state.value.payments.isEmpty())
        assertTrue(later.state.value.unread.isEmpty())
    }

    @Test
    fun `an unreadable file is set aside, not overwritten`() {
        file.writeText("{ not json")
        val s = store()
        assertTrue(s.state.value.payments.isEmpty())
        s.add(txn("A"), null, emptySet())
        assertEquals("{ not json", File(folder.root, "payments.json.unreadable").readText())
        assertEquals(1, store().state.value.payments.size)
    }

    @Test
    fun `checking unread messages clears them for good`() {
        store().apply { addUnread(); clearUnread() }
        assertTrue(store().state.value.unread.isEmpty())
    }

    @Test
    fun `giving up on a destination leaves what was sent, and other destinations, alone`() {
        val s = store()
        s.add(txn("A"), null, both)
        s.add(txn("B"), null, both)
        s.markSent(Payment.keyOf(txn("A")), SERVER)
        s.giveUp(SERVER, NotSentReason.TurnedOff)
        assertEquals(DeliveryState.Sent, s.server("A")?.state)
        assertEquals(DeliveryState.NotSent, s.server("B")?.state)
        assertEquals(NotSentReason.TurnedOff, s.server("B")?.reason)
        assertEquals(DeliveryState.Waiting, s.desktop("B")?.state)
        // What the link reports as it stops must not turn the user's choice into a fault.
        s.markNotSent(Payment.keyOf(txn("B")), SERVER, NotSentReason.Interrupted)
        assertEquals(NotSentReason.TurnedOff, s.server("B")?.reason)
    }

    @Test
    fun `a history written before there could be several servers is read as it was`() {
        file.writeText(
            """{"payments":[{"txn":{"type":"mpesa_txn","direction":"received","amount":100.0,"from":"JANE WANJIKU","ref":"A",
            "time":"2026-12-29T10:55:00+03:00","balance":500.0},"receivedAt":$now,"phone":"0712345678",
            "deliveries":{"Desktop":{"state":"Sent","at":5},"Server":{"state":"NotSent","at":6,"reason":"Refused"}}}],"unread":[]}""",
        )
        val p = store().state.value.payments.single()
        assertEquals(setOf(Destination.Desktop, Destination(Servers.FIRST)), p.deliveries.keys)
        assertEquals(NotSentReason.Refused, p.deliveries[SERVER]?.reason)
    }

    @Test
    fun `each server keeps its own result after a restart`() {
        val till = Destination("server-till")
        store().apply {
            add(txn("A"), null, setOf(SERVER, till))
            markSent(Payment.keyOf(txn("A")), till)
        }
        val deliveries = store().state.value.payments.single().deliveries
        assertEquals(DeliveryState.Sent, deliveries[till]?.state)
        assertEquals(DeliveryState.Waiting, deliveries[SERVER]?.state)
        assertTrue("the file keeps the word it always used", "\"Server\":" in file.readText())
    }
}
