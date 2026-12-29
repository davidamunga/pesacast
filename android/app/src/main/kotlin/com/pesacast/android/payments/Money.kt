package com.pesacast.android.payments

import java.text.NumberFormat
import java.util.Locale

object Money {
    /** "3,200" or "570.50": cents are left out only when there are none. */
    fun format(cents: Long): String {
        val digits = if (cents % 100 == 0L) 0 else 2
        return NumberFormat.getNumberInstance(Locale.US).apply {
            minimumFractionDigits = digits
            maximumFractionDigits = digits
        }.format(java.math.BigDecimal.valueOf(cents, 2))
    }

    fun format(amount: Double): String = format(Math.round(amount * 100))
}
