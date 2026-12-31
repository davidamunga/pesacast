package com.pesacast.android.webhook

import com.google.gson.Gson
import com.google.gson.reflect.TypeToken
import com.pesacast.android.payments.PaymentStore
import java.io.File

/** One transaction waiting for delivery. [json] is the transaction object; [key] is its idempotency key. */
data class QueuedWebhook(
    val id: String,
    val key: String,
    val json: String,
    val enqueuedAt: Long,
    val attempts: Int = 0,
)

/**
 * A small persisted FIFO. Holds financial data at rest, so items are deleted on delivery and the
 * queue is bounded by count and age (ADR-0013). The bounds are those of the payment history, so a
 * payment the app still shows is not given up on (ADR-0037). The whole file is rewritten atomically
 * on each change; with at most [maxItems] short entries that is cheap and keeps the format trivial.
 */
class WebhookQueue(
    private val file: File,
    private val maxItems: Int = PaymentStore.MAX_ITEMS,
    private val maxAgeMs: Long = PaymentStore.MAX_AGE_MS,
    private val now: () -> Long = System::currentTimeMillis,
    /** Told about each item given up on because it got too old or the queue was full. */
    private val onDiscarded: (QueuedWebhook) -> Unit = {},
) {
    private val gson = Gson()
    private val type = object : TypeToken<MutableList<QueuedWebhook>>() {}.type
    private val items: MutableList<QueuedWebhook> = load()

    @Synchronized fun size(): Int = items.size

    @Synchronized fun peek(): QueuedWebhook? = items.firstOrNull()

    @Synchronized fun add(item: QueuedWebhook) = addAll(listOf(item))

    /** Adds several with one write. One that is already waiting (the same SMS again) is left as it is. */
    @Synchronized fun addAll(more: List<QueuedWebhook>) {
        val waiting = items.mapTo(mutableSetOf()) { it.key }
        val new = more.filter { waiting.add(it.key) }
        if (new.isEmpty()) return
        items.addAll(new)
        val excess = items.take((items.size - maxItems).coerceAtLeast(0))
        items.subList(0, excess.size).clear()
        save()
        excess.forEach(onDiscarded)
    }

    @Synchronized fun remove(id: String) {
        if (items.removeAll { it.id == id }) save()
    }

    @Synchronized fun recordAttempt(id: String) {
        val index = items.indexOfFirst { it.id == id }
        if (index >= 0) {
            items[index] = items[index].copy(attempts = items[index].attempts + 1)
            save()
        }
    }

    /** Drops items older than the retention period. Returns how many were removed. */
    @Synchronized fun purgeExpired(): Int {
        val cutoff = now() - maxAgeMs
        val expired = items.filter { it.enqueuedAt < cutoff }
        if (expired.isEmpty()) return 0
        items.removeAll(expired)
        save()
        expired.forEach(onDiscarded)
        return expired.size
    }

    @Synchronized fun clear() {
        items.clear()
        save()
    }

    private fun load(): MutableList<QueuedWebhook> = try {
        if (file.exists()) gson.fromJson<MutableList<QueuedWebhook>>(file.readText(), type) ?: mutableListOf()
        else mutableListOf()
    } catch (_: Exception) {
        mutableListOf() // unreadable file: start clean rather than crash the SMS path
    }

    private fun save() {
        val tmp = File(file.parentFile, file.name + ".tmp")
        tmp.writeText(gson.toJson(items, type))
        if (!tmp.renameTo(file)) {
            file.delete()
            tmp.renameTo(file)
        }
    }
}
