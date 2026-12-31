package com.pesacast.android.setup

import com.google.gson.JsonObject
import com.google.gson.JsonParseException
import com.google.gson.JsonParser
import com.pesacast.android.webhook.HttpPoster
import com.pesacast.android.webhook.TestResult
import java.io.IOException

sealed class ConnectOutcome {
    /** The server accepted a test, and gets new payments from now on. */
    object Connected : ConnectOutcome()

    /** The code was used, has ended or never existed. */
    object Ended : ConnectOutcome()

    /** There is no room for another server. */
    object Full : ConnectOutcome()

    /** The user agreed to renew a server, and this is another address on the same host. Ask them again. */
    object Another : ConnectOutcome()

    object Unreachable : ConnectOutcome()

    /** The server is there, and cannot answer now. */
    object Busy : ConnectOutcome()

    /** The answer is not one that this phone may use. */
    object Unusable : ConnectOutcome()

    data class TestFailed(val message: String) : ConnectOutcome()
}

/**
 * Connects this phone to the server of a setup link, after the user agreed to it (ADR-0044). Can be
 * tried again after a failure: the code is used only once, always with the same [claim].
 *
 * [knows] says whether the phone already sends to that address. [save] tests what the server gave, and
 * keeps it only if that works. Null if there is no room.
 */
class Connector(
    private val link: ConnectLink,
    private val claim: String,
    private val poster: HttpPoster,
    private val knows: (ProvisionRequest.Valid) -> Boolean,
    private val save: (ProvisionRequest.Valid) -> TestResult?,
) {
    private var given: ProvisionRequest.Valid? = null

    /** Blocking. With [again], the user only agreed to renew a server that this phone already sends to. */
    @Synchronized
    fun connect(again: Boolean): ConnectOutcome {
        val settings = given ?: when (val answer = ask()) {
            is Answer.Given -> answer.settings.also { given = it }
            is Answer.No -> return answer.outcome
        }
        // Many customers can share a host, so the same host does not mean the same people.
        if (again && !knows(settings)) return ConnectOutcome.Another
        return when (val result = save(settings)) {
            is TestResult.Success -> ConnectOutcome.Connected
            is TestResult.Failure -> ConnectOutcome.TestFailed(result.message)
            null -> ConnectOutcome.Full
        }
    }

    private sealed class Answer {
        class Given(val settings: ProvisionRequest.Valid) : Answer()
        class No(val outcome: ConnectOutcome) : Answer()
    }

    private fun ask(): Answer {
        val question = JsonObject().apply {
            addProperty("code", link.code)
            addProperty("claim", claim)
        }
        val headers = mapOf("Content-Type" to "application/json", "Accept" to "application/json", "User-Agent" to "PesaCast-Android")
        val response = try {
            poster.post(link.to, headers, question.toString().toByteArray())
        } catch (_: IOException) {
            return Answer.No(ConnectOutcome.Unreachable)
        } catch (_: IllegalArgumentException) {
            return Answer.No(ConnectOutcome.Unreachable) // a port that does not exist
        }
        return when (response.code) {
            200 -> read(response.body)?.let(Answer::Given) ?: Answer.No(ConnectOutcome.Unusable)
            408, 425, 429, in 500..599 -> Answer.No(ConnectOutcome.Busy)
            in 400..499 -> Answer.No(ConnectOutcome.Ended)
            else -> Answer.No(ConnectOutcome.Unusable) // a redirect too: nobody agreed to another address
        }
    }

    private fun read(body: ByteArray): ProvisionRequest.Valid? {
        val answer = try {
            JsonParser.parseString(String(body, Charsets.UTF_8)) as? JsonObject
        } catch (_: JsonParseException) {
            null
        } ?: return null
        // A value of another kind is a mistake, so do not go on as if it were not there.
        fun text(name: String): String? {
            val value = answer.get(name)?.takeUnless { it.isJsonNull } ?: return ""
            return value.takeIf { it.isJsonPrimitive && it.asJsonPrimitive.isString }?.asString
        }
        val token = text("token") ?: return null
        val secret = text("secret") ?: return null
        val settings = ProvisionRequest.parse(text("address"), token, secret) as? ProvisionRequest.Valid ?: return null
        // The user agreed to the host on the screen, and to no other.
        return settings.takeIf { it.displayHost.equals(link.host, ignoreCase = true) }
    }
}
