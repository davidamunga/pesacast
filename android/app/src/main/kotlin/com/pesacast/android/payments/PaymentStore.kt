package com.pesacast.android.payments

import android.content.Context
import com.google.gson.GsonBuilder
import com.pesacast.android.model.MpesaTransaction
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import java.io.File

/**
 * The payment history and what happened to each delivery (ADR-0016). Saved in app-private storage,
 * which is excluded from backup, and bounded by count and age. The file is rewritten atomically on
 * each change, like the webhook queue, and is on disk before [add] returns.
 */
class PaymentStore(
    private val file: File,
    private val maxItems: Int = MAX_ITEMS,
    private val maxAgeMs: Long = MAX_AGE_MS,
    private val now: () -> Long = System::currentTimeMillis,
) {
    private val gson = GsonBuilder().registerTypeAdapter(Destination::class.java, Destination.Adapter()).create()
    private val _state = MutableStateFlow(interruptDesktop(trim(load())))
    val state: StateFlow<PaymentsState> = _state.asStateFlow()

    fun find(key: String): Payment? = _state.value.payments.firstOrNull { it.key == key }

    /** The payments whose delivery to [destination] is in [state], oldest first. */
    fun inState(destination: Destination, state: DeliveryState): List<Payment> =
        _state.value.payments.filter { it.deliveries[destination]?.state == state }.asReversed()

    /** Saves a payment as waiting for each of [destinations]. False if it is already in the history. */
    @Synchronized
    fun add(txn: MpesaTransaction, phone: String?, destinations: Set<Destination>): Boolean {
        val key = Payment.keyOf(txn)
        if (find(key) != null) return false
        val at = now()
        val payment = Payment(txn, at, phone, destinations.associateWith { Delivery(DeliveryState.Waiting, at) })
        commit(_state.value.copy(payments = listOf(payment) + _state.value.payments))
        return true
    }

    @Synchronized
    fun markWaiting(key: String, destination: Destination) =
        setDelivery(key, destination) { Delivery(DeliveryState.Waiting, now()) }

    /** The same for several, with one write. */
    @Synchronized
    fun markWaiting(keys: Set<String>, destination: Destination) {
        if (keys.isEmpty()) return
        val waiting = Delivery(DeliveryState.Waiting, now())
        commit(
            _state.value.copy(
                payments = _state.value.payments.map { p ->
                    if (p.key in keys) p.copy(deliveries = p.deliveries + (destination to waiting)) else p
                },
            ),
        )
    }

    @Synchronized
    fun markSent(key: String, destination: Destination) =
        setDelivery(key, destination) { current ->
            // A second desktop or link receiving the same payment does not change when it was first sent.
            if (current?.state == DeliveryState.Sent) current else Delivery(DeliveryState.Sent, now())
        }

    /** Ignored unless the payment was still waiting: another link may already have sent it. */
    @Synchronized
    fun markNotSent(key: String, destination: Destination, reason: NotSentReason) =
        setDelivery(key, destination) { current ->
            if (current?.state == DeliveryState.Waiting) Delivery(DeliveryState.NotSent, now(), reason) else current
        }

    /** Marks everything still waiting for [destination] as not sent. */
    @Synchronized
    fun giveUp(destination: Destination, reason: NotSentReason) {
        val waiting = _state.value.payments.any { it.deliveries[destination]?.state == DeliveryState.Waiting }
        if (!waiting) return
        val lost = Delivery(DeliveryState.NotSent, now(), reason)
        commit(
            _state.value.copy(
                payments = _state.value.payments.map { p ->
                    if (p.deliveries[destination]?.state != DeliveryState.Waiting) p
                    else p.copy(deliveries = p.deliveries + (destination to lost))
                },
            ),
        )
    }

    /** Notes that an M-PESA message arrived that looks like a payment but could not be read. */
    @Synchronized
    fun addUnread() = commit(_state.value.copy(unread = listOf(now()) + _state.value.unread))

    @Synchronized
    fun clearUnread() = commit(_state.value.copy(unread = emptyList()))

    private fun setDelivery(key: String, destination: Destination, change: (Delivery?) -> Delivery?) {
        val payment = find(key) ?: return
        val before = payment.deliveries[destination]
        val after = change(before) ?: return
        if (after == before) return
        val updated = payment.copy(deliveries = payment.deliveries + (destination to after))
        commit(_state.value.copy(payments = _state.value.payments.map { if (it.key == key) updated else it }))
    }

    private fun commit(next: PaymentsState) {
        val trimmed = trim(next)
        save(trimmed)
        _state.value = trimmed
    }

    private fun trim(s: PaymentsState): PaymentsState {
        val cutoff = now() - maxAgeMs
        return PaymentsState(
            s.payments.filter { it.receivedAt >= cutoff }.take(maxItems),
            s.unread.filter { it >= cutoff }.take(MAX_UNREAD),
        )
    }

    /** Desktop queues live in memory, so whatever was waiting for a desktop did not survive a restart. */
    private fun interruptDesktop(s: PaymentsState) = s.copy(
        payments = s.payments.map { p ->
            val d = p.deliveries[Destination.Desktop]
            if (d?.state != DeliveryState.Waiting) p
            else p.copy(
                deliveries = p.deliveries +
                    (Destination.Desktop to Delivery(DeliveryState.NotSent, d.at, NotSentReason.Interrupted)),
            )
        },
    )

    private fun load(): PaymentsState = try {
        if (file.exists()) gson.fromJson(file.readText(), PaymentsState::class.java) ?: PaymentsState()
        else PaymentsState()
    } catch (_: Exception) {
        // Keep the unreadable file aside instead of overwriting it, and never crash the SMS path.
        file.renameTo(File(file.parentFile, file.name + ".unreadable"))
        PaymentsState()
    }

    private fun save(s: PaymentsState) {
        val tmp = File(file.parentFile, file.name + ".tmp")
        tmp.writeText(gson.toJson(s))
        if (!tmp.renameTo(file)) {
            file.delete()
            tmp.renameTo(file)
        }
    }

    companion object {
        const val MAX_ITEMS = 1_000
        const val MAX_AGE_MS = 90L * 24 * 60 * 60 * 1000
        private const val MAX_UNREAD = 50

        @Volatile
        private var instance: PaymentStore? = null

        fun getInstance(context: Context): PaymentStore =
            instance ?: synchronized(this) {
                instance ?: PaymentStore(File(context.applicationContext.filesDir, "payments.json")).also { instance = it }
            }
    }
}
