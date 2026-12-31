package com.pesacast.android.webhook

import com.google.gson.JsonArray
import com.google.gson.JsonObject
import com.google.gson.JsonParser
import com.pesacast.android.model.MpesaTransaction
import java.time.Instant

/** Request bodies; shape defined in docs/protocol.md ("Phone webhook"). Same envelope as the desktop push. */
object WebhookPayload {

    /** Incremented only for incompatible changes (docs/webhook-payload.schema.json). */
    const val SCHEMA_VERSION = 1

    fun transaction(txnJson: String, deviceId: String, now: Instant = Instant.now()): ByteArray {
        val txn = JsonParser.parseString(txnJson)
        val body = envelope(deviceId, now).apply {
            add("transactions", JsonArray().apply { add(txn) })
            addProperty("count", 1)
        }
        return body.toString().toByteArray(Charsets.UTF_8)
    }

    /** A connectivity check that carries no transaction, so a receiver never records a fake one. */
    fun test(deviceId: String, now: Instant = Instant.now()): ByteArray {
        val body = envelope(deviceId, now).apply {
            addProperty("test", true)
            add("transactions", JsonArray())
            addProperty("count", 0)
        }
        return body.toString().toByteArray(Charsets.UTF_8)
    }

    /**
     * Says that this phone still works, and how it is (ADR-0045). It is also a test, so a server that
     * does not know check-ins takes it and stores nothing.
     */
    fun checkIn(deviceId: String, phone: PhoneState, waiting: Int, now: Instant = Instant.now()): ByteArray {
        val body = envelope(deviceId, now).apply {
            addProperty("test", true)
            add("transactions", JsonArray())
            addProperty("count", 0)
            add("phone", JsonObject().apply {
                phone.battery?.let { addProperty("battery", it) }
                addProperty("charging", phone.charging)
                addProperty("reads_messages", phone.readsMessages)
                addProperty("waiting", waiting)
                addProperty("app_version", phone.appVersion)
            })
        }
        return body.toString().toByteArray(Charsets.UTF_8)
    }

    /** Idempotency key for a transaction: [MpesaTransaction.identity]. Null if its code or time is missing. */
    fun idempotencyKey(txnJson: String): String? = try {
        val obj = JsonParser.parseString(txnJson).asJsonObject
        val ref = obj.get("ref")?.asString
        val time = obj.get("time")?.asString
        val till = obj.get("account")?.asString == MpesaTransaction.TILL
        when {
            ref.isNullOrBlank() || time.isNullOrBlank() -> null
            till -> "$ref@$time@${obj.get("direction")?.asString}"
            else -> "$ref@$time"
        }
    } catch (_: Exception) {
        null
    }

    private fun envelope(deviceId: String, now: Instant) = JsonObject().apply {
        addProperty("schema_version", SCHEMA_VERSION)
        addProperty("source", "android")
        addProperty("device_id", deviceId)
        addProperty("exported_at", now.toString())
    }
}
