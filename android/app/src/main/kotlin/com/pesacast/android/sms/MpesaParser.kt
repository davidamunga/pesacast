package com.pesacast.android.sms

import android.util.Log
import com.pesacast.android.model.MpesaTransaction
import java.time.ZonedDateTime
import java.time.format.DateTimeFormatter
import java.time.format.DateTimeFormatterBuilder
import java.time.temporal.ChronoField
import java.util.Locale

private const val TAG = "MpesaParser"

/**
 * Parses M-PESA SMS bodies into [MpesaTransaction] objects.
 *
 * Handles the following transaction types:
 * - Received money (from person or business)
 * - Sent money (to person)
 * - Buy Goods / Till payment
 * - Paybill payment
 * - Cash withdrawal from agent, and cash deposited there
 * - Airtime purchase
 * - The person's own payment that was reversed
 * - Till: a customer's payment, a settlement in and out, money taken out (ADR-0036)
 *
 * Every format comes from real messages. One that was never seen is not guessed: see [mayBePayment].
 */
object MpesaParser {

    private const val AMOUNT = """\s*([\d,]+\.\d{2})"""
    private const val COST   = """(?:[.\s]*Transaction cost,\s*Ksh$AMOUNT)?"""
    private const val REF    = """([A-Z0-9]{10,12})"""
    private const val DATE   = """(\d{1,2}/\d{1,2}/\d{2,4})"""
    private const val TIME_  = """(\d{1,2}:\d{2} [AP]M)"""
    private const val BAL    = """New M-PESA balance is Ksh$AMOUNT"""
    // Separator before the balance line: Safaricom uses either spaces ("PM  New") or
    // a period ("PM.New") depending on message variant. [.\s]+ covers both.
    private const val SEP    = """[.\s]+"""
    // "Confirmed.You" (no space) and "Confirmed. You" (one space) are both observed.
    // \s* inside CONFIRMED + no leading space in the caller handles both.
    private const val CONFIRMED = """Confirmed\.\s*"""

    // ── Pattern 1: Received money from person ──
    // "UBS12312898S Confirmed.You have received Ksh15.00 from AMUSH 0712345678 on 27/2/26 at 12:12 PM  New M-PESA balance is Ksh369.16."
    private val RECEIVED = Regex(
        """$REF ${CONFIRMED}You have received Ksh$AMOUNT from (.+?) \d+ on $DATE at $TIME_$SEP$BAL""",
        RegexOption.IGNORE_CASE
    )

    // ── Pattern 2: Sent money to person ──
    // "RKA12345XY Confirmed.Ksh500.00 sent to JOHN DOE 0712345678 on 1/1/24 at 10:55 AM  New M-PESA balance is Ksh...  Transaction cost, Ksh7.00."
    private val SENT = Regex(
        """$REF ${CONFIRMED}Ksh$AMOUNT sent to (.+?) \d+ on $DATE at $TIME_$SEP$BAL(?:[.\s]*Transaction cost,\s*Ksh$AMOUNT)?""",
        RegexOption.IGNORE_CASE
    )

    // ── Pattern 3: Buy Goods / Till ──
    // "RKA12345XY Confirmed.Ksh200.00 paid to SHOPNAME on 1/1/24 at 10:55 AM  New M-PESA balance is Ksh...  Transaction cost, Ksh7.00."
    private val BUY_GOODS = Regex(
        """$REF ${CONFIRMED}Ksh$AMOUNT paid to (.+?) on $DATE at $TIME_$SEP$BAL(?:[.\s]*Transaction cost,\s*Ksh$AMOUNT)?""",
        RegexOption.IGNORE_CASE
    )

    // ── Pattern 4: Paybill ──
    // "RKA12345XY Confirmed.Ksh100.00 sent to PAYNAME for account ACC123 on 1/1/24 at 10:55 AM  New M-PESA balance is Ksh...  Transaction cost, Ksh7.00."
    private val PAYBILL = Regex(
        """$REF ${CONFIRMED}Ksh$AMOUNT sent to (.+?) for account .+? on $DATE at $TIME_$SEP$BAL(?:[.\s]*Transaction cost,\s*Ksh$AMOUNT)?""",
        RegexOption.IGNORE_CASE
    )

    // ── Pattern 5: Withdrawal from agent ──
    // "RKA12345XY Confirmed on 1/1/24 at 10:55 AM. Withdraw Ksh1,000.00 from 12345 - AGENT NAME.New M-PESA balance is Ksh..."
    // "RKA12345XY Confirmed.on 1/1/24 at 10:55 AMWithdraw Ksh1,000.00 from 12345 - AGENT NAME New M-PESA balance is Ksh..."
    private val WITHDRAW = Regex(
        """$REF Confirmed[.\s]+on $DATE at $TIME_[.\s]*Withdraw Ksh$AMOUNT from \d+ - (.+?)$SEP$BAL$COST""",
        RegexOption.IGNORE_CASE
    )

    // ── Pattern 6: Airtime ──
    // "RKA12345XY Confirmed.Ksh50.00 of airtime for 0712345678 on 1/1/24 at 10:55 AM  New M-PESA balance is Ksh..."
    // "RKA12345XY confirmed.You bought Ksh50.00 of airtime for 0712345678 on 1/1/24 at 10:55 AM.New  balance is Ksh..."
    private val AIRTIME = Regex(
        """$REF $CONFIRMED(?:You bought )?Ksh$AMOUNT of airtime(?: for (\d+))? on $DATE at $TIME_${SEP}New\s+(?:M-PESA )?balance is Ksh$AMOUNT$COST""",
        RegexOption.IGNORE_CASE
    )

    // ── Pattern 7: Received from business (no phone number) ──
    // "RKA12345XY Confirmed.You have received Ksh300.00 from SOME BUSINESS on 1/1/24 at 10:55 AM  New M-PESA balance is Ksh..."
    private val RECEIVED_BIZ = Regex(
        """$REF ${CONFIRMED}You have received Ksh$AMOUNT from (.+?) on $DATE at $TIME_$SEP$BAL""",
        RegexOption.IGNORE_CASE
    )

    // ── Pattern 8: Fuliza M-PESA repayment ──
    // "SGV0I11MXK Confirmed. Ksh 0.59 from your M-PESA has been used to fully pay your outstanding Fuliza M-PESA. Available Fuliza M-PESA limit is Ksh 1500.00. M-PESA balance is Ksh999.41."
    // Note: no date/time in message; balance field uses "M-PESA balance" not "New M-PESA balance"; Ksh may have a space before the amount.
    private val FULIZA = Regex(
        """$REF ${CONFIRMED}Ksh\s*$AMOUNT from your M-PESA has been used to (?:fully|partially) pay your outstanding Fuliza M-PESA\..*?M-PESA balance is Ksh$AMOUNT""",
        setOf(RegexOption.IGNORE_CASE, RegexOption.DOT_MATCHES_ALL)
    )

    // ── Pattern 9: Sent, without a number ──
    // "RKA12345XY Confirmed. Ksh500.00 sent to SOME BUSINESS on 1/1/24 at 10:55 AM. New M-PESA balance is Ksh..."
    private val SENT_BIZ = Regex("""$REF ${CONFIRMED}Ksh$AMOUNT sent to (.+?) on $DATE at $TIME_$SEP$BAL$COST""", RegexOption.IGNORE_CASE)

    // ── Pattern 10: Cash deposited at an agent ──
    // "RKA12345XY Confirmed. On 1/1/24 at 10:55 AM Give Ksh500.00 cash to AGENT NAME New M-PESA balance is Ksh..."
    private val DEPOSIT = Regex("""$REF ${CONFIRMED}On $DATE at $TIME_[.\s]*Give Ksh$AMOUNT cash to (.+?)$SEP$BAL""", RegexOption.IGNORE_CASE)

    // ── Pattern 11: One's own payment came back. Two wordings ──
    // "RKA12345XY confirmed. Reversal of transaction RKA00000XY has been successfully reversed  on 1/1/24  at 10:55 AM and Ksh500.00 is credited to your M-PESA account. New M-PESA account balance is Ksh..."
    // "RKA12345XY confirmed. Your original transaction RKA00000XY in KES of 500 has been reversed successfully on 1/1/24 at 10:55 AM  and Ksh500.00 has been credited to your M-PESA account. Your new M-PESA account balance is Ksh..."
    private val REVERSED = Regex(
        """$REF $CONFIRMED(?:Reversal of|Your original) transaction $REF .*?reversed(?: successfully)?\s+on $DATE\s+at $TIME_\s+and Ksh$AMOUNT (?:is|has been) credited to your M-PESA account\. (?:Your )?New M-PESA account balance is Ksh$AMOUNT""",
        RegexOption.IGNORE_CASE,
    )

    // ── Till. Its balance is "New Account balance" or "New Merchant Account balance" ──
    private const val TILL_BAL = """New (?:Merchant )?Account balance is Ksh$AMOUNT"""

    // "RKA12345XY Confirmed.on 1/1/24 at 10:55 AMKsh500.00 received from 254712345678 JOHN DOE. New Account balance is Ksh1,400.00. Transaction cost, Ksh0.00."
    // "RKA12345XY Confirmed on 1/1/24 at 10:55 AM Ksh500.00 received from 123456-KCB BANK:254712345678 - JOHN DOE. New Account balance is Ksh1,400.00."
    private val TILL_RECEIVED = Regex(
        """$REF Confirmed[.\s]+on $DATE at $TIME_\s*Ksh$AMOUNT received from (.+?)$SEP$TILL_BAL$COST""",
        RegexOption.IGNORE_CASE,
    )

    // "RKA12345XY Confirmed.on 1/1/24 at 10:55 AMKsh1,400.00 received as settlement from    SHOP NAME - 123456. New Merchant Account balance is Ksh1,400.00."
    private val SETTLED_IN = Regex(
        """$REF Confirmed[.\s]+on $DATE at $TIME_\s*Ksh$AMOUNT received as settlement from (.+?)$SEP$TILL_BAL""",
        RegexOption.IGNORE_CASE,
    )

    // "RKA12345XY Confirmed. Ksh1,400.00 has been settled to Head office on 1/1/24 at 10:55 AM New Merchant Account balance is Ksh0.00"
    private val SETTLED_OUT = Regex(
        """$REF ${CONFIRMED}Ksh$AMOUNT has been settled to (.+?) on $DATE at $TIME_$SEP$TILL_BAL""",
        RegexOption.IGNORE_CASE,
    )

    // "RKA12345XY Confirmed. Ksh500.00 sent to JOHN DOE 0712345678 on 1/1/24 at 10:55 AM. . New Merchant Account Balance is Ksh900.00. Transaction cost, Ksh0.00."
    private val TILL_WITHDRAWN = Regex(
        """$REF ${CONFIRMED}Ksh$AMOUNT sent to (.+?) \d+ on $DATE at $TIME_$SEP$TILL_BAL$COST""",
        RegexOption.IGNORE_CASE,
    )

    // "RKA12345XY Confirmed.  Ksh500.00   transferred to SHOP NAME for account 123 on 1/1/24 at 10:55 AM. Merchant Account Balance is Ksh900.00."
    // "RKA12345XY Confirmed.  Ksh500.00   transferred to SHOP NAME 1/1/24 at 10:55 AM. Merchant Account Balance is Ksh900.00."
    private val TILL_PAID = Regex(
        """$REF ${CONFIRMED}Ksh$AMOUNT\s+transferred to (.+?)(?: for account .+?)?(?: on)? $DATE at $TIME_${SEP}Merchant Account balance is Ksh$AMOUNT$COST""",
        RegexOption.IGNORE_CASE,
    )

    fun parse(smsBody: String): MpesaTransaction? {
        val body = smsBody.trim()
        return parseTill(body) ?: parseMpesa(body)
    }

    private fun parseTill(body: String): MpesaTransaction? {
        TILL_RECEIVED.find(body)?.groupValues?.let { g ->
            return till(g[1], "received", g[4], tillParty(g[5]), g[2], g[3], g[6], g[7])
        }
        SETTLED_IN.find(body)?.groupValues?.let { g ->
            return till(g[1], MpesaTransaction.SETTLEMENT_IN, g[4], g[5].trim(), g[2], g[3], g[6])
        }
        SETTLED_OUT.find(body)?.groupValues?.let { g ->
            return till(g[1], MpesaTransaction.SETTLEMENT_OUT, g[2], g[3].trim(), g[4], g[5], g[6])
        }
        TILL_WITHDRAWN.find(body)?.groupValues?.let { g ->
            return till(g[1], "withdrawn", g[2], g[3].trim(), g[4], g[5], g[6], g[7])
        }
        TILL_PAID.find(body)?.groupValues?.let { g ->
            return till(g[1], "paid", g[2], g[3].trim(), g[4], g[5], g[6], g[7])
        }
        return null
    }

    private fun till(ref: String, direction: String, amount: String, party: String, date: String, time: String, balance: String, cost: String = "") =
        build(ref, direction, amount, party, date, time, balance, cost.ifEmpty { null })?.copy(account = MpesaTransaction.TILL)

    private val LONG_NUMBER = Regex("""(?<!\d)\+?\d{9,12}(?!\d)""")

    /** The name without the customer's number, which stays on this phone. A bank puts it in the middle. */
    private fun tillParty(raw: String): String {
        val name = raw.replace(LONG_NUMBER, " ").replace(Regex(""":\s*-\s*"""), ": ").replace(Regex("""\s+"""), " ")
        return name.trim(' ', ':', '-', '.').ifEmpty { "Till customer" }
    }

    private fun parseMpesa(body: String): MpesaTransaction? {

        RECEIVED.find(body)?.groupValues?.let { g ->
            return build(g[1], "received", g[2], g[3].trim(), g[4], g[5], g[6])
        }

        // PAYBILL must be tried before SENT: with a numeric account ("... for account 14212345678 on")
        // the SENT pattern ("sent to <name> <digits> on") would otherwise match it.
        PAYBILL.find(body)?.groupValues?.let { g ->
            return build(g[1], "paid", g[2], g[3].trim(), g[4], g[5], g[6], g[7].ifEmpty { null })
        }

        SENT.find(body)?.groupValues?.let { g ->
            // Groups: ref, amount, party, date, time, balance, [transaction_cost]
            return build(g[1], "sent", g[2], g[3].trim(), g[4], g[5], g[6], g[7].ifEmpty { null })
        }

        BUY_GOODS.find(body)?.groupValues?.let { g ->
            return build(g[1], "paid", g[2], g[3].trim(), g[4], g[5], g[6], g[7].ifEmpty { null })
        }

        WITHDRAW.find(body)?.groupValues?.let { g ->
            // Groups: ref, date, time, amount, party, balance, [transaction_cost]
            return build(g[1], "withdrawn", g[4], g[5].trim(), g[2], g[3], g[6], g[7].ifEmpty { null })
        }

        AIRTIME.find(body)?.groupValues?.let { g ->
            return build(g[1], "airtime", g[2], "Airtime ${g[3]}".trim(), g[4], g[5], g[6], g[7].ifEmpty { null })
        }

        RECEIVED_BIZ.find(body)?.groupValues?.let { g ->
            return build(g[1], "received", g[2], g[3].trim(), g[4], g[5], g[6])
        }

        SENT_BIZ.find(body)?.groupValues?.let { g ->
            return build(g[1], "sent", g[2], g[3].trim(), g[4], g[5], g[6], g[7].ifEmpty { null })
        }

        DEPOSIT.find(body)?.groupValues?.let { g ->
            return build(g[1], MpesaTransaction.DEPOSITED, g[4], g[5].trim(), g[2], g[3], g[6])
        }

        REVERSED.find(body)?.groupValues?.let { g ->
            // Groups: ref, the code of what was reversed, date, time, amount, balance
            return build(g[1], MpesaTransaction.REVERSED, g[5], "Reversal of ${g[2]}", g[3], g[4], g[6])
        }

        FULIZA.find(body)?.groupValues?.let { g ->
            // Groups: ref, repayment_amount, balance (no date/time — use current instant)
            val amount  = g[2].replace(",", "").toDoubleOrNull() ?: return@let
            val balance = g[3].replace(",", "").toDoubleOrNull() ?: return@let
            return MpesaTransaction(
                direction = "fuliza",
                amount    = amount,
                from      = "Fuliza M-PESA",
                ref       = g[1],
                time      = java.time.Instant.now().toString(),
                balance   = balance
            )
        }

        Log.d(TAG, "No pattern matched an SMS of ${body.length} chars")
        return null
    }

    // The number is matched but not captured by RECEIVED and SENT, because it is not part of the wire format.
    private val PARTY_PHONE = Regex(
        """(?:You have received Ksh$AMOUNT from|Ksh$AMOUNT sent to) (?:(?!for account).)+? (\d{9,12}) on $DATE""",
        RegexOption.IGNORE_CASE
    )

    /** The other person's phone number, if the message has one. Kept on this phone only. */
    fun phoneOf(smsBody: String): String? =
        TILL_RECEIVED.find(smsBody.trim())?.let { LONG_NUMBER.find(it.groupValues[5])?.value }
            ?: PARTY_PHONE.find(smsBody)?.groupValues?.get(3)

    private val MONEY = Regex("""Ksh\s*[\d,]*\d""", RegexOption.IGNORE_CASE)
    private val MOVED = Regex("""\b(?:received|sent|paid|withdrawn?|deposited|credited|transferred|reversed|reversal|give)\b""", RegexOption.IGNORE_CASE)
    private val BALANCE_CHECK = Regex("""^\s*[A-Z0-9]{8,12}\s+Confirmed\.\s*Your account balance was""", RegexOption.IGNORE_CASE)
    private val CONFIRMED_REF = Regex("""^\s*[A-Z0-9]{8,12}\s+Confirmed""", RegexOption.IGNORE_CASE)

    /**
     * True if a message [parse] could not read may still be about money moving, so the user should
     * check it. Offers, PIN notices and failed transactions are left out to avoid false alarms.
     */
    fun mayBePayment(smsBody: String): Boolean {
        if (smsBody.trimStart().startsWith("Failed", ignoreCase = true)) return false
        if (BALANCE_CHECK.containsMatchIn(smsBody)) return false
        return CONFIRMED_REF.containsMatchIn(smsBody) ||
            (MONEY.containsMatchIn(smsBody) && MOVED.containsMatchIn(smsBody))
    }

    private fun build(
        ref: String,
        direction: String,
        rawAmount: String,
        party: String,
        date: String,
        time: String,
        rawBalance: String,
        rawTransactionCost: String? = null
    ): MpesaTransaction? {
        val amount          = rawAmount.replace(",", "").toDoubleOrNull()          ?: return null
        val balance         = rawBalance.replace(",", "").toDoubleOrNull()         ?: return null
        val transactionCost = rawTransactionCost?.replace(",", "")?.toDoubleOrNull()
        val iso             = parseDateTime(date, time)
        return MpesaTransaction(
            direction       = direction,
            amount          = amount,
            from            = party,
            ref             = ref,
            time            = iso,
            balance         = balance,
            transactionCost = transactionCost
        )
    }

    /**
     * Converts "1/1/24 10:55 AM" → ISO-8601 with Nairobi offset (+03:00).
     * Falls back to current instant on parse failure.
     */
    private fun parseDateTime(date: String, time: String): String {
        return try {
            val formatter = DateTimeFormatterBuilder()
                .appendPattern("d/M/")
                .appendValueReduced(ChronoField.YEAR, 2, 4, 2000)
                .appendPattern(" h:mm a")
                .toFormatter(Locale.US)
            val ldt = java.time.LocalDateTime.parse("$date $time", formatter)
            val zdt = ldt.atZone(java.time.ZoneId.of("Africa/Nairobi"))
            DateTimeFormatter.ISO_OFFSET_DATE_TIME.format(zdt)
        } catch (e: Exception) {
            Log.w(TAG, "Date parse failed (${e.javaClass.simpleName}); using the current time")
            java.time.Instant.now().toString()
        }
    }
}
