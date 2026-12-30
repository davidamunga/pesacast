package com.pesacast.android.model

import com.google.gson.annotations.SerializedName
import java.text.NumberFormat
import java.util.Locale

/** Shared service UUID — must match the macOS BluetoothServer SERVICE_UUID constant. */
const val SERVICE_UUID = "E7A12345-B09E-4B3C-83A6-00112233AABB"

data class MpesaTransaction(
    @SerializedName("type")             val type: String = "mpesa_txn",
    @SerializedName("direction")        val direction: String,   // one of the constants below, or a newer one
    @SerializedName("amount")           val amount: Double,
    @SerializedName("currency")         val currency: String = "KES",
    @SerializedName("from")             val from: String,        // sender name or merchant
    @SerializedName("ref")              val ref: String,
    @SerializedName("time")             val time: String,        // ISO-8601
    @SerializedName("balance")          val balance: Double,
    @SerializedName("transaction_cost") val transactionCost: Double? = null,
    /** [TILL], or null for the person's own M-PESA: history from before 0.13 has no such field. */
    @SerializedName("account")          val account: String? = null,
) {
    /** Money from a customer or another person. Only this counts in a total. */
    val isReceived: Boolean get() = direction == "received"

    val isTill: Boolean get() = account == TILL

    /** A till's money on its way to the head office. Customers had already paid it. */
    val isSettlement: Boolean get() = direction == SETTLEMENT_IN || direction == SETTLEMENT_OUT

    /** The owner's own money that went from one place to another, or came back. It is neither income nor spending. */
    val isMoved: Boolean get() = isSettlement || direction == DEPOSITED || direction == REVERSED

    /** Whether the balance went up. */
    val isIn: Boolean get() = isReceived || direction == DEPOSITED || direction == REVERSED || direction == SETTLEMENT_IN

    /**
     * What makes this entry one of its own. Two messages about a till can have the same code and time,
     * so there the direction is part of it (ADR-0036). Others keep the shorter form that receivers know.
     */
    val identity: String get() = if (isTill) "$ref@$time@$direction" else "$ref@$time"

    val formattedAmount: String
        get() {
            val nf = NumberFormat.getNumberInstance(Locale.US).apply {
                minimumFractionDigits = 2
                maximumFractionDigits = 2
            }
            return "$currency ${nf.format(amount)}"
        }

    val formattedBalance: String
        get() {
            val nf = NumberFormat.getNumberInstance(Locale.US).apply {
                minimumFractionDigits = 2
                maximumFractionDigits = 2
            }
            return "$currency ${nf.format(balance)}"
        }

    companion object {
        const val MPESA = "mpesa"
        const val TILL = "till"
        const val DEPOSITED = "deposited"
        const val REVERSED = "reversed"
        const val SETTLEMENT_IN = "settlement_in"
        const val SETTLEMENT_OUT = "settlement_out"

        fun makeTest() = MpesaTransaction(
            direction = "received",
            amount = 500.00,
            from = "Test Sender",
            ref = "TEST001XYZ",
            time = java.time.Instant.now().toString(),
            balance = 1000.00
        )
    }
}
