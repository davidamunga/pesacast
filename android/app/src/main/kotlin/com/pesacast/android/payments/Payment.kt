package com.pesacast.android.payments

import com.pesacast.android.model.MpesaTransaction
import java.time.Instant
import java.time.LocalDate
import java.time.OffsetDateTime
import java.time.ZoneId

/** Somewhere a payment can be sent from this phone. */
enum class Destination { Desktop, Server }

enum class DeliveryState {
    /** Held on this phone; it goes out by itself when the destination can be reached. */
    Waiting,
    Sent,
    /** Nothing will retry this any more. The user can send it again. */
    NotSent,
}

enum class NotSentReason {
    /** The server answered with an error that retrying cannot fix. */
    Refused,
    /** It waited longer than the retry queue keeps things, or the queue was full. */
    Expired,
    /** The user switched off or removed the destination while it waited. */
    TurnedOff,
    /** The computer link stopped (app restart, dropped connection) before the payment went out. */
    Interrupted,
}

data class Delivery(val state: DeliveryState, val at: Long, val reason: NotSentReason? = null)

/**
 * A payment kept on this phone. [phone] is the payer or payee number from the message; it stays on
 * the phone and is not part of [MpesaTransaction], which is the wire format.
 */
data class Payment(
    val txn: MpesaTransaction,
    val receivedAt: Long,
    val phone: String? = null,
    val deliveries: Map<Destination, Delivery> = emptyMap(),
) {
    /** Same identity as the webhook idempotency key and the desktop's dedupe: `<ref>@<time>`. */
    val key: String get() = keyOf(txn)

    /** When M-PESA says it happened; the arrival time if the message time cannot be read. */
    val occurredAt: Instant
        get() = try {
            OffsetDateTime.parse(txn.time).toInstant()
        } catch (_: Exception) {
            Instant.ofEpochMilli(receivedAt)
        }

    companion object {
        fun keyOf(txn: MpesaTransaction) = "${txn.ref}@${txn.time}"
    }
}

/** [unread] holds only the arrival times of M-PESA messages that could not be read, never their text. */
data class PaymentsState(val payments: List<Payment> = emptyList(), val unread: List<Long> = emptyList()) {
    /** How many payments came in on [day]. Money that was sent does not count. */
    fun receivedOn(day: LocalDate, zone: ZoneId): Int =
        payments.count { it.txn.isReceived && it.occurredAt.atZone(zone).toLocalDate() == day }
}
