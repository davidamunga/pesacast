package com.pesacast.android.setup

import com.google.gson.JsonParser
import com.pesacast.android.webhook.HttpPoster
import com.pesacast.android.webhook.MiniHttpServer
import com.pesacast.android.webhook.TestResult
import com.pesacast.android.webhook.UrlConnectionPoster
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.concurrent.CopyOnWriteArrayList

/** What the phone does with a setup link after the user agreed, over real HTTP on loopback. */
class ConnectorTest {

    private val good = """{"address":"https://shop.example.com/hook/7","token":"tok-1","secret":"s3cret"}"""
    private val asked = CopyOnWriteArrayList<String>()
    private val saved = mutableListOf<ProvisionRequest.Valid>()
    private var code = 200
    private var onSave: TestResult? = TestResult.Success(204)

    private val http = MiniHttpServer { path, headers, body ->
        assertEquals("/connect", path)
        assertEquals("application/json", headers["content-type"])
        assertTrue("no credentials are sent", "authorization" !in headers)
        asked += String(body)
        code
    }.also { it.responseBody = good }

    @After
    fun tearDown() = http.stop()

    // The link says https, as it must. Only here it goes to the server of this test.
    private val poster = UrlConnectionPoster(connectTimeoutMs = 2_000, readTimeoutMs = 2_000, keepBody = true).let { real ->
        HttpPoster { url, headers, body -> real.post(url.replace(Regex("https://[^/]+"), "http://127.0.0.1:${http.port}"), headers, body) }
    }

    private fun connector(host: String = "shop.example.com", poster: HttpPoster = this.poster) = Connector(
        ConnectLink.parse("https://pesacast.com/connect#to=https://$host/connect&code=K7QF2M9DX4TRB8WN3HPC")!!,
        "my-claim", poster, knows = { it.url == "https://shop.example.com/hook/7" },
    ) { saved += it; onSave }

    @Test
    fun `changes the code for the settings, and saves them`() {
        assertEquals(ConnectOutcome.Connected, connector().connect(again = false))
        val sent = JsonParser.parseString(asked.single()).asJsonObject
        assertEquals(setOf("code", "claim"), sent.keySet())
        assertEquals("K7QF2M9DX4TRB8WN3HPC", sent["code"].asString)
        assertEquals("my-claim", sent["claim"].asString)
        assertEquals("https://shop.example.com/hook/7", saved.single().url)
        assertEquals("tok-1", saved.single().token)
        assertEquals("s3cret", saved.single().secret)
    }

    @Test
    fun `a failed test can be repeated without using the code again`() {
        val connector = connector()
        onSave = TestResult.Failure("HTTP 502")
        assertEquals(ConnectOutcome.TestFailed("HTTP 502"), connector.connect(again = false))
        onSave = TestResult.Success(200)
        assertEquals(ConnectOutcome.Connected, connector.connect(again = false))
        assertEquals(1, asked.size)
    }

    @Test
    fun `asks again with the same claim when there was no answer`() {
        val connector = connector()
        code = 503
        assertEquals(ConnectOutcome.Busy, connector.connect(again = false))
        code = 429
        assertEquals(ConnectOutcome.Busy, connector.connect(again = false))
        code = 200
        assertEquals(ConnectOutcome.Connected, connector.connect(again = false))
        assertEquals(1, asked.toSet().size)
        assertEquals(ConnectOutcome.Unreachable, connector(poster = { _, _, _ -> throw java.net.SocketTimeoutException() }).connect(again = false))
    }

    @Test
    fun `says when the link has ended`() {
        for (refusal in listOf(400, 401, 403, 404, 409, 410, 422)) {
            code = refusal
            assertEquals(ConnectOutcome.Ended, connector().connect(again = false))
        }
        assertTrue(saved.isEmpty())
    }

    @Test
    fun `does not follow a redirect`() {
        code = 307
        assertEquals(ConnectOutcome.Unusable, connector().connect(again = false))
        assertEquals(1, asked.size)
        assertTrue(saved.isEmpty())
    }

    @Test
    fun `refuses an address with another host than the one on the screen`() {
        for (address in listOf(
            "https://evil.example/hook", "https://shop.example.com.evil.example/hook", "https://shop.example.com:8443/hook",
            "https://shop.example.com@evil.example/hook", "http://shop.example.com/hook", "", "https://sh\u043ep.example.com/hook",
        )) {
            http.responseBody = """{"address":"$address","token":"t"}"""
            assertEquals(address, ConnectOutcome.Unusable, connector().connect(again = false))
        }
        assertTrue(saved.isEmpty())
        http.responseBody = """{"address":"https://SHOP.example.com:443/hook"}"""
        assertEquals("the same host, written differently", ConnectOutcome.Connected, connector().connect(again = false))
        http.responseBody = """{"address":"https://shop.example.com:8443/hook"}"""
        assertEquals(ConnectOutcome.Connected, connector("shop.example.com:8443").connect(again = false))
    }

    @Test
    fun `refuses an answer that is not as agreed`() {
        val address = """"address":"https://shop.example.com/hook""""
        for (answer in listOf(
            "", "null", "[]", "<html>", "{", "[".repeat(16_000), "{}", """{"address":7}""",
            """{$address,"token":{"a":1}}""", """{$address,"token":5}""", """{$address,"secret":[]}""",
            """{$address,"token":"a\r\nX-Evil: 1"}""", """{$address,"token":"${"x".repeat(513)}"}""",
            """{$address,"secret":"a\u0000b"}""", """{$address,"filler":"${"x".repeat(17_000)}"}""",
        )) {
            http.responseBody = answer
            assertEquals(answer.take(60), ConnectOutcome.Unusable, connector().connect(again = false))
        }
        assertTrue(saved.isEmpty())
    }

    @Test
    fun `token and secret may be left out`() {
        http.responseBody = """{"address":"https://shop.example.com/hook","token":null,"more":true}"""
        assertEquals(ConnectOutcome.Connected, connector().connect(again = false))
        assertEquals(null, saved.single().token)
        assertEquals(null, saved.single().secret)
    }

    @Test
    fun `says when there is no room`() {
        onSave = null
        assertEquals(ConnectOutcome.Full, connector().connect(again = false))
    }

    @Test
    fun `asks once more if the address is new on a host that the phone already uses`() {
        http.responseBody = """{"address":"https://shop.example.com/hook/someone-else","token":"t"}"""
        val connector = connector()
        assertEquals(ConnectOutcome.Another, connector.connect(again = true))
        assertTrue(saved.isEmpty())
        assertEquals(ConnectOutcome.Connected, connector.connect(again = false))
        assertEquals("the code is not used twice", 1, asked.size)

        http.responseBody = good
        assertEquals("the address it already uses", ConnectOutcome.Connected, connector().connect(again = true))
    }
}
