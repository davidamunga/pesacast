package com.pesacast.android.webhook

import com.google.gson.Gson
import com.pesacast.android.model.MpesaTransaction
import com.pesacast.android.payments.DeliveryState
import com.pesacast.android.payments.Destination
import com.pesacast.android.payments.NotSentReason
import com.pesacast.android.payments.Payment
import com.pesacast.android.payments.PaymentStore
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.util.concurrent.CopyOnWriteArrayList

/** Several servers side by side (ADR-0034), over real HTTP on loopback. */
class ServersTest {
    @get:Rule val folder = TemporaryFolder()

    /** A receiver that answers [code] and remembers which token each payment came with. */
    private class Receiver(@Volatile var code: Int = 200) {
        val tokens = CopyOnWriteArrayList<String?>()
        val http = MiniHttpServer { _, headers, _ ->
            tokens += headers.entries.firstOrNull { it.key.equals("Authorization", ignoreCase = true) }?.value
            code
        }
        val url get() = "http://127.0.0.1:${http.port}/in/"
    }

    private object PlainCipher : SecretCipher {
        override fun encrypt(plaintext: String) = "enc:$plaintext"
        override fun decrypt(ciphertext: String) = ciphertext.removePrefix("enc:")
    }

    private val preferences = mutableMapOf<String, FakePreferences>()
    private val receivers = mutableListOf<Receiver>()
    private val scopes = mutableListOf<CoroutineScope>()
    private val payments by lazy { PaymentStore(File(folder.root, "payments.json")) }

    @After
    fun tearDown() {
        scopes.forEach { it.cancel() }
        receivers.forEach { it.http.stop() }
    }

    private fun receiver(code: Int = 200) = Receiver(code).also { receivers += it }

    /** Calling this again is what a restart of the app does. */
    private fun servers(): Servers {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default).also { scopes += it }
        return Servers(
            preferences = { name -> preferences.getOrPut(name) { FakePreferences() } },
            files = folder.root,
            cipher = PlainCipher,
            poster = UrlConnectionPoster(connectTimeoutMs = 1_000, readTimeoutMs = 1_000),
            scope = scope,
            payments = payments,
            deviceId = { "dev-1" },
            validateUrl = { null },
        )
    }

    private fun restart(): Servers {
        scopes.forEach { it.cancel() }
        return servers()
    }

    private fun Servers.addOn(name: String, url: String, token: String = "tok-$name") =
        add(name, url, token, "")!!.also { it.settings.markVerified(); it.settings.enabled = true }

    private val txn = MpesaTransaction(
        direction = "received", amount = 100.0, from = "JANE", ref = "A", time = "2026-12-29T10:55:00+03:00", balance = 1.0,
    )
    private val key = Payment.keyOf(txn)

    private fun Servers.send() {
        val on = all.value.filter { it.settings.enabled }
        payments.add(txn, null, on.mapTo(mutableSetOf()) { it.destination })
        on.forEach { it.delivery.enqueue(Gson().toJson(txn)) }
    }

    private fun stateAt(server: Server) = payments.find(key)?.deliveries?.get(server.destination)

    private fun eventually(message: String, condition: () -> Boolean) {
        val deadline = System.currentTimeMillis() + 5_000
        while (!condition() && System.currentTimeMillis() < deadline) Thread.sleep(20)
        assertTrue(message, condition())
    }

    @Test
    fun `the server from before the update keeps its settings, switch and waiting payments`() {
        val receiver = receiver()
        val old = WebhookSettings(preferences.getOrPut("pesacast_webhook") { FakePreferences() }, PlainCipher)
        old.url = receiver.url
        old.token = "old-token"
        old.markVerified()
        old.enabled = true
        WebhookQueue(File(folder.root, "webhook-queue.json")).add(QueuedWebhook("i", key, Gson().toJson(txn), System.currentTimeMillis()))
        payments.add(txn, null, setOf(Destination("Server")))

        val servers = servers()
        val server = servers.all.value.single()
        assertEquals(Servers.FIRST, server.id)
        assertTrue(server.settings.enabled && server.settings.canEnable())
        assertTrue("without a name, the host is shown", server.settings.label.startsWith("127.0.0.1"))
        servers.kick()
        eventually("the waiting payment is sent") { stateAt(server)?.state == DeliveryState.Sent }
        assertEquals(listOf("Bearer old-token"), receiver.tokens.toList())
    }

    @Test
    fun `every server that is on gets the payment, each with its own token`() {
        val till = receiver()
        val books = receiver()
        val off = receiver()
        val servers = servers()
        val a = servers.addOn("Till", till.url)
        val b = servers.addOn("Books", books.url)
        servers.addOn("Off", off.url).settings.enabled = false
        servers.send()
        eventually("both sent") { stateAt(a)?.state == DeliveryState.Sent && stateAt(b)?.state == DeliveryState.Sent }
        assertEquals(listOf("Bearer tok-Till"), till.tokens.toList())
        assertEquals(listOf("Bearer tok-Books"), books.tokens.toList())
        assertTrue(off.tokens.isEmpty())
    }

    @Test
    fun `a server that is down or refuses the token does not hold up another one`() {
        val servers = servers()
        val down = servers.addOn("Down", receiver(500).url)
        val refusing = servers.addOn("Refusing", receiver(401).url)
        val good = servers.addOn("Good", receiver().url)
        servers.send()
        eventually("the good one got it") { stateAt(good)?.state == DeliveryState.Sent }
        eventually("the refusing one is paused") { refusing.delivery.status.value.paused }
        eventually("the other keeps trying") { down.delivery.status.value.nextTryAt != null }
        assertEquals(DeliveryState.Waiting, stateAt(down)?.state)
        assertNull(good.delivery.status.value.lastError)
    }

    @Test
    fun `servers and what waits for each survive a restart`() {
        val receiver = receiver(500)
        val servers = servers()
        val a = servers.addOn("Till", receiver.url)
        servers.addOn("Books", receiver().url)
        servers.send()
        eventually("tried") { receiver.tokens.isNotEmpty() }

        val again = restart()
        assertEquals(listOf("Till", "Books"), again.all.value.map { it.settings.label })
        assertEquals(1, again.find(a.id)!!.delivery.status.value.pending)
        receiver.code = 200
        again.kick()
        eventually("sent after the restart") { stateAt(a)?.state == DeliveryState.Sent }
    }

    @Test
    fun `a payment that never got into the queue is sent after a restart`() {
        val receiver = receiver()
        val a = servers().addOn("Till", receiver.url)
        // The app was stopped after it saved the payment and before it queued it.
        payments.add(txn, null, setOf(a.destination))
        restart().kick()
        eventually("sent") { stateAt(a)?.state == DeliveryState.Sent }
        assertEquals(1, receiver.tokens.size)
    }

    @Test
    fun `a queue that cannot be read is filled again from the history`() {
        val receiver = receiver(500)
        val servers = servers()
        val a = servers.addOn("Till", receiver.url)
        servers.send()
        eventually("tried") { a.delivery.status.value.nextTryAt != null }
        scopes.forEach { it.cancel() }
        File(folder.root, "webhook-queue-${a.id}.json").writeText("{not json")

        val again = servers()
        assertEquals(1, again.find(a.id)!!.delivery.status.value.pending)
        receiver.code = 200
        again.kick()
        eventually("sent") { stateAt(a)?.state == DeliveryState.Sent }
    }

    @Test
    fun `what was sent or refused is not queued again by a restart`() {
        val servers = servers()
        val sent = servers.addOn("Sent", receiver().url)
        val refused = servers.addOn("Refused", receiver(400).url)
        servers.send()
        eventually("both done") { stateAt(sent)?.state == DeliveryState.Sent && stateAt(refused)?.state == DeliveryState.NotSent }
        assertEquals(listOf(0, 0), restart().all.value.map { it.delivery.status.value.pending })
    }

    @Test
    fun `unsent payments are sent again together, oldest first, to that server only`() {
        val order = CopyOnWriteArrayList<String>()
        val code = java.util.concurrent.atomic.AtomicInteger(400)
        val http = MiniHttpServer { _, headers, _ ->
            if (code.get() == 200) order += headers.entries.first { it.key.equals("Idempotency-Key", ignoreCase = true) }.value.substringBefore('@')
            code.get()
        }
        try {
            val servers = servers()
            val a = servers.addOn("Till", "http://127.0.0.1:${http.port}/in/")
            val other = servers.addOn("Other", receiver(400).url)
            val txns = listOf("A", "B", "C").map { txn.copy(ref = it) }
            for (t in txns) {
                payments.add(t, null, setOf(a.destination, other.destination))
                listOf(a, other).forEach { it.delivery.enqueue(Gson().toJson(t)) }
            }
            fun count(server: Server, state: DeliveryState) = payments.inState(server.destination, state).size
            eventually("all refused") { count(a, DeliveryState.NotSent) == 3 && count(other, DeliveryState.NotSent) == 3 }

            code.set(200)
            a.settings.enabled = false
            servers.sendUnsent(a.id)
            assertEquals("a server that is off gets nothing", 3, count(a, DeliveryState.NotSent))
            a.settings.enabled = true
            servers.sendUnsent(a.id)
            eventually("all sent") { count(a, DeliveryState.Sent) == 3 }
            assertEquals(listOf("A", "B", "C"), order.toList())
            assertEquals(3, count(other, DeliveryState.NotSent))
        } finally {
            http.stop()
        }
    }

    @Test
    fun `removing a server drops only what was its own`() {
        val servers = servers()
        val gone = servers.addOn("Gone", receiver(500).url)
        val kept = servers.addOn("Kept", receiver(500).url)
        servers.send()
        eventually("both tried") { listOf(gone, kept).all { it.delivery.status.value.failingSince != null } }
        servers.remove(gone.id)

        assertEquals(listOf(kept.id), servers.all.value.map { it.id })
        assertEquals(NotSentReason.TurnedOff, stateAt(gone)?.reason)
        assertEquals(DeliveryState.Waiting, stateAt(kept)?.state)
        assertTrue("no address or token is left", preferences.getValue("pesacast_webhook_${gone.id}").all.isEmpty())
        assertFalse(File(folder.root, "webhook-queue-${gone.id}.json").exists())
        assertEquals(listOf(kept.id), restart().all.value.map { it.id })
    }

    @Test
    fun `the first server stays removed, and a new one is not taken for it`() {
        preferences["pesacast_webhook"] = FakePreferences().also { WebhookSettings(it, PlainCipher).url = "https://old.example" }
        servers().remove(Servers.FIRST)
        val again = servers()
        assertTrue(again.all.value.isEmpty())
        val new = again.add("", "https://new.example:8443/in/", "", "")!!
        assertFalse(new.id == Servers.FIRST)
        assertEquals("new.example:8443", new.settings.label)
    }

    @Test
    fun `a new server is off until it is tested`() {
        val server = servers().add("Till", "https://till.example", "t", "s")!!
        assertFalse(server.settings.enabled)
        assertFalse(server.settings.canEnable())
    }

    @Test
    fun `there is room for five`() {
        val servers = servers()
        repeat(Servers.MAX) { assertNotNull(servers.add("$it", "https://$it.example", "", "")) }
        assertFalse(servers.canAdd)
        assertNull(servers.add("one more", "https://more.example", "", ""))
        assertEquals(Servers.MAX, restart().all.value.size)
    }

    @Test
    fun `the same address is another server only with another token`() {
        val servers = servers()
        val a = servers.add("Shop 1", "https://pay.example/in/", "one", "")!!
        val b = servers.add("Shop 2", "https://pay.example/in/", "two", "")!!
        assertEquals(a, servers.same("https://pay.example/in/ ", "one", exceptId = null))
        assertNull("saving a server again is not a repeat", servers.same("https://pay.example/in/", "one", exceptId = a.id))
        assertNull(servers.same("https://pay.example/in/", "three", exceptId = null))
        // Settings from a computer change the one with the same token, or else the same address.
        assertEquals(b, servers.withAddress("https://pay.example/in/", "two"))
        assertEquals(a, servers.withAddress("https://pay.example/in/", "three"))
        assertNull(servers.withAddress("https://other.example/in/", "one"))
    }

    @Test
    fun `no servers is still a status`() = runBlocking {
        assertTrue(servers().statuses().first().isEmpty())
    }

    // MARK: - Check-ins (ADR-0045)

    private val phone = PhoneState(battery = 64, charging = false, readsMessages = true, appVersion = "0.16.0")
    private fun Receiver.asks() = apply { http.responseHeaders = "X-PesaCast-Check-In: yes\r\n" }

    @Test
    fun `only a server that asks for check-ins gets them, also after a restart`() {
        val asks = receiver().asks()
        val quiet = receiver()
        val s = servers()
        val one = s.addOn("Asks", asks.url)
        val two = s.addOn("Quiet", quiet.url)
        assertFalse(s.anyWantsCheckIns)
        s.send()
        eventually("both have the payment") { asks.tokens.size == 1 && quiet.tokens.size == 1 && one.wantsCheckIns }
        assertFalse(two.wantsCheckIns)

        val again = restart()
        assertEquals(listOf(one.id), again.toCheckIn(recentMs = 60_000).map { it.id })
        assertTrue(again.find(one.id)!!.delivery.checkIn(phone))
        assertEquals("it has just heard from us", emptyList<String>(), again.toCheckIn(recentMs = 60_000).map { it.id })
        assertEquals(listOf(one.id), again.toCheckIn(recentMs = 0).map { it.id })

        again.find(one.id)!!.settings.enabled = false
        assertFalse("switched off", again.anyWantsCheckIns)
        assertFalse(again.find(one.id)!!.delivery.checkIn(phone))
        assertEquals(1, quiet.tokens.size)
    }

    @Test
    fun `check-ins stop when the server no longer asks, but not when it does not answer`() {
        val server = receiver().asks()
        val s = servers()
        val one = s.addOn("Till", server.url)
        one.delivery.accepted(wantsCheckIns = true)
        server.code = 503
        assertFalse(one.delivery.checkIn(phone))
        assertTrue(one.wantsCheckIns)
        server.code = 401
        assertFalse(one.delivery.checkIn(phone))
        assertTrue(one.wantsCheckIns)
        server.code = 204
        server.http.responseHeaders = ""
        assertTrue(one.delivery.checkIn(phone))
        assertFalse("an older server was put back", one.wantsCheckIns)
    }

    @Test
    fun `a check-in that arrives sends what was waiting`() {
        val server = receiver(503).asks()
        val s = servers()
        val one = s.addOn("Till", server.url)
        s.send()
        eventually("waits for its next try") { one.delivery.status.value.nextTryAt != null }
        server.code = 200
        assertTrue(one.delivery.checkIn(phone))
        eventually("sent without waiting") { payments.find(key)?.deliveries?.get(one.destination)?.state == DeliveryState.Sent }
    }

    @Test
    fun `the battery is a percentage, or not known`() {
        assertEquals(64, PhoneState.percent(64, 100))
        assertEquals(50, PhoneState.percent(100, 200))
        assertNull(PhoneState.percent(-1, 100))
        assertNull(PhoneState.percent(5, 0))
    }
}
