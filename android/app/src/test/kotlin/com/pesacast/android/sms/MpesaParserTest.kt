package com.pesacast.android.sms

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Test

/**
 * Sample bodies for `received` and `fuliza` are copied from the examples in [MpesaParser]; the
 * others follow the formats documented there. Real Safaricom wording changes over time, so when a
 * live message fails to parse, add it here first.
 */
class MpesaParserTest {

    private fun parse(body: String) = MpesaParser.parse(body)

    // ── received ──

    @Test
    fun `received from person`() {
        val t = parse(
            "UBS12312898S Confirmed.You have received Ksh15.00 from AMUSH 0712345678 on 27/2/26 at 12:12 PM  New M-PESA balance is Ksh369.16."
        )!!
        assertEquals("received", t.direction)
        assertEquals(15.00, t.amount, 0.0)
        assertEquals("AMUSH", t.from)
        assertEquals("UBS12312898S", t.ref)
        assertEquals(369.16, t.balance, 0.0)
        assertNull(t.transactionCost)
        assertEquals("2026-02-27T12:12:00+03:00", t.time)
    }

    @Test
    fun `received from business without phone number`() {
        val t = parse(
            "RKA12345XY Confirmed.You have received Ksh300.00 from SOME BUSINESS on 1/1/24 at 10:55 AM  New M-PESA balance is Ksh1,000.50."
        )!!
        assertEquals("received", t.direction)
        assertEquals(300.00, t.amount, 0.0)
        assertEquals("SOME BUSINESS", t.from)
        assertEquals(1000.50, t.balance, 0.0)
    }

    @Test
    fun `received with period instead of spaces before balance`() {
        val t = parse(
            "UBS12312898S Confirmed.You have received Ksh15.00 from AMUSH 0712345678 on 27/2/26 at 12:12 PM.New M-PESA balance is Ksh369.16."
        )!!
        assertEquals(369.16, t.balance, 0.0)
    }

    @Test
    fun `received with space after Confirmed`() {
        val t = parse(
            "UBS12312898S Confirmed. You have received Ksh15.00 from AMUSH 0712345678 on 27/2/26 at 12:12 PM  New M-PESA balance is Ksh369.16."
        )
        assertNotNull(t)
    }

    // ── sent ──

    @Test
    fun `sent to person with transaction cost`() {
        val t = parse(
            "RKA12345XY Confirmed.Ksh500.00 sent to JOHN DOE 0712345678 on 1/1/24 at 10:55 AM  New M-PESA balance is Ksh1,200.00.  Transaction cost, Ksh7.00."
        )!!
        assertEquals("sent", t.direction)
        assertEquals(500.00, t.amount, 0.0)
        assertEquals("JOHN DOE", t.from)
        assertEquals(1200.00, t.balance, 0.0)
        assertEquals(7.00, t.transactionCost!!, 0.0)
    }

    @Test
    fun `thousands separators are removed from amounts`() {
        val t = parse(
            "RKA12345XY Confirmed.Ksh12,500.00 sent to JANE DOE 0712345678 on 1/1/24 at 10:55 AM  New M-PESA balance is Ksh1,234,567.89.  Transaction cost, Ksh1,000.00."
        )!!
        assertEquals(12500.00, t.amount, 0.0)
        assertEquals(1234567.89, t.balance, 0.0)
        assertEquals(1000.00, t.transactionCost!!, 0.0)
    }

    // ── paid (till and paybill) ──

    @Test
    fun `buy goods payment`() {
        val t = parse(
            "RKA12345XY Confirmed.Ksh200.00 paid to SHOPNAME on 1/1/24 at 10:55 AM  New M-PESA balance is Ksh800.00.  Transaction cost, Ksh0.00."
        )!!
        assertEquals("paid", t.direction)
        assertEquals("SHOPNAME", t.from)
        assertEquals(200.00, t.amount, 0.0)
        assertEquals(0.0, t.transactionCost!!, 0.0)
    }

    @Test
    fun `paybill payment is paid not sent`() {
        val t = parse(
            "RKA12345XY Confirmed.Ksh100.00 sent to PAYNAME for account ACC ABC on 1/1/24 at 10:55 AM  New M-PESA balance is Ksh900.00.  Transaction cost, Ksh7.00."
        )!!
        assertEquals("paid", t.direction)
        assertEquals("PAYNAME", t.from)
    }

    @Test
    fun `paybill with numeric account number is still paid`() {
        // Regression guard: the SENT pattern ("sent to <name> <digits> on") must not swallow
        // "sent to PAYNAME for account ACC123 on".
        val t = parse(
            "RKA12345XY Confirmed.Ksh100.00 sent to PAYNAME for account ACC123 on 1/1/24 at 10:55 AM  New M-PESA balance is Ksh900.00.  Transaction cost, Ksh7.00."
        )!!
        assertEquals("paid", t.direction)
        assertEquals("PAYNAME", t.from)
    }

    @Test
    fun `paybill with purely numeric account is still paid`() {
        val t = parse(
            "RKA12345XY Confirmed.Ksh100.00 sent to KPLC PREPAID for account 14212345678 on 1/1/24 at 10:55 AM  New M-PESA balance is Ksh900.00.  Transaction cost, Ksh0.00."
        )!!
        assertEquals("paid", t.direction)
        assertEquals("KPLC PREPAID", t.from)
    }

    // ── withdraw / airtime / fuliza ──

    @Test
    fun `withdrawal from agent`() {
        val t = parse(
            "RKA12345XY Confirmed on 1/1/24 at 10:55 AM. Withdraw Ksh1,000.00 from 12345 - AGENT NAME.New M-PESA balance is Ksh500.00."
        )!!
        assertEquals("withdrawn", t.direction)
        assertEquals(1000.00, t.amount, 0.0)
        assertEquals("AGENT NAME", t.from)
        assertEquals(500.00, t.balance, 0.0)
    }

    @Test
    fun `airtime purchase`() {
        val t = parse(
            "RKA12345XY Confirmed.Ksh50.00 of airtime for 0712345678 on 1/1/24 at 10:55 AM  New M-PESA balance is Ksh450.00."
        )!!
        assertEquals("airtime", t.direction)
        assertEquals(50.00, t.amount, 0.0)
        assertEquals("Airtime 0712345678", t.from)
    }

    @Test
    fun `fuliza repayment`() {
        val t = parse(
            "SGV0I11MXK Confirmed. Ksh 0.59 from your M-PESA has been used to fully pay your outstanding Fuliza M-PESA. Available Fuliza M-PESA limit is Ksh 1500.00. M-PESA balance is Ksh999.41."
        )!!
        assertEquals("fuliza", t.direction)
        assertEquals(0.59, t.amount, 0.0)
        assertEquals(999.41, t.balance, 0.0)
        assertEquals("Fuliza M-PESA", t.from)
        assertEquals("SGV0I11MXK", t.ref)
    }

    @Test
    fun `fuliza partial repayment`() {
        val t = parse(
            "SGV0I11MXK Confirmed. Ksh 10.00 from your M-PESA has been used to partially pay your outstanding Fuliza M-PESA. Available Fuliza M-PESA limit is Ksh 500.00. M-PESA balance is Ksh0.00."
        )
        assertEquals("fuliza", t!!.direction)
    }

    // ── dates and times ──

    @Test
    fun `afternoon times use 24 hour offset in nairobi`() {
        val t = parse(
            "RKA12345XY Confirmed.You have received Ksh1.00 from X Y on 5/11/25 at 11:59 PM  New M-PESA balance is Ksh1.00."
        )!!
        assertEquals("2025-11-05T23:59:00+03:00", t.time)
    }

    @Test
    fun `midnight and noon`() {
        val midnight = parse(
            "RKA12345XY Confirmed.You have received Ksh1.00 from X Y on 5/11/25 at 12:00 AM  New M-PESA balance is Ksh1.00."
        )!!
        val noon = parse(
            "RKA12345XY Confirmed.You have received Ksh1.00 from X Y on 5/11/25 at 12:00 PM  New M-PESA balance is Ksh1.00."
        )!!
        assertEquals("2025-11-05T00:00:00+03:00", midnight.time)
        assertEquals("2025-11-05T12:00:00+03:00", noon.time)
    }

    @Test
    fun `four digit year is accepted`() {
        val t = parse(
            "RKA12345XY Confirmed.You have received Ksh1.00 from X Y on 5/11/2025 at 9:05 AM  New M-PESA balance is Ksh1.00."
        )!!
        assertEquals("2025-11-05T09:05:00+03:00", t.time)
    }

    // ── robustness ──

    @Test
    fun `surrounding whitespace is ignored`() {
        val t = parse(
            "\n  UBS12312898S Confirmed.You have received Ksh15.00 from AMUSH 0712345678 on 27/2/26 at 12:12 PM  New M-PESA balance is Ksh369.16.  \n"
        )
        assertNotNull(t)
    }

    @Test
    fun `matching is case insensitive`() {
        val t = parse(
            "ubs12312898s confirmed.you have received ksh15.00 from AMUSH 0712345678 on 27/2/26 at 12:12 pm  new m-pesa balance is ksh369.16."
        )
        assertNotNull(t)
    }

    @Test
    fun `unrelated messages return null`() {
        assertNull(parse("Hi, are we still meeting at 5?"))
        assertNull(parse(""))
        assertNull(parse("Your Safaricom data bundle expires tomorrow."))
    }

    @Test
    fun `promotional or otp messages that mention mpesa return null`() {
        assertNull(parse("Dial *334# to access M-PESA services. Enjoy Fuliza M-PESA today!"))
        assertNull(parse("Your M-PESA PIN was changed successfully."))
    }

    // ── wordings in use since 2024 ──

    private fun check(body: String, direction: String, amount: Double, from: String, balance: Double, account: String? = null, cost: Double? = null) {
        val t = parse(body)!!
        assertEquals(direction, t.direction)
        assertEquals(amount, t.amount, 0.0)
        assertEquals(from, t.from)
        assertEquals(balance, t.balance, 0.0)
        assertEquals(account, t.account)
        assertEquals(cost, t.transactionCost)
        assertEquals("TLT1AB2CD3", t.ref)
        assertEquals("2026-12-29T16:28:00+03:00", t.time)
        assertFalse("a number must not leave the phone", Regex("""\d{9,}""").containsMatchIn(t.from) && t.direction != "airtime")
    }

    @Test
    fun `cash withdrawn and deposited at an agent`() {
        check(
            "TLT1AB2CD3 Confirmed.on 29/12/26 at 4:28 PMWithdraw Ksh1,000.00 from 123456 - Shop One Moi Avenue New M-PESA balance is Ksh250.50. Transaction cost, Ksh29.00. Amount you can transact within the day is 499,000.00.",
            "withdrawn", 1000.0, "Shop One Moi Avenue", 250.5, cost = 29.0,
        )
        check(
            "TLT1AB2CD3 Confirmed. On 29/12/26 at 4:28 PM Give Ksh2,000.00 cash to Shop One Moi Avenue New M-PESA balance is Ksh2,250.50. You can now access M-PESA via *334#",
            "deposited", 2000.0, "Shop One Moi Avenue", 2250.5,
        )
    }

    @Test
    fun `airtime that was bought`() {
        check(
            "TLT1AB2CD3 confirmed.You bought Ksh50.00 of airtime for 0712345678 on 29/12/26 at 4:28 PM.New  balance is Ksh200.50. Transaction cost, Ksh0.00. Amount you can transact within the day is 499,000.00.",
            "airtime", 50.0, "Airtime 0712345678", 200.5, cost = 0.0,
        )
        check(
            "TLT1AB2CD3 confirmed.You bought Ksh50.00 of airtime on 29/12/26 at 4:28 PM.New M-PESA balance is Ksh200.50. Transaction cost, Ksh0.00.",
            "airtime", 50.0, "Airtime", 200.5, cost = 0.0,
        )
    }

    @Test
    fun `sent without a number`() = check(
        "TLT1AB2CD3 Confirmed. Ksh300.00 sent to SOME BUSINESS on 29/12/26 at 4:28 PM. New M-PESA balance is Ksh200.50. Transaction cost, Ksh7.00.",
        "sent", 300.0, "SOME BUSINESS", 200.5, cost = 7.0,
    )

    @Test
    fun `an own payment that was reversed is not money received`() {
        check(
            "TLT1AB2CD3 confirmed. Reversal of transaction TLT0ZZ9YY8 has been successfully reversed  on 29/12/26  at 4:28 PM and Ksh300.00 is credited to your M-PESA account. New M-PESA account balance is Ksh500.50.",
            "reversed", 300.0, "Reversal of TLT0ZZ9YY8", 500.5,
        )
        check(
            "TLT1AB2CD3 confirmed. Your original transaction TLT0ZZ9YY8 in KES of 300.00 has been reversed successfully on 29/12/26 at 4:28 PM  and Ksh300.00 has been credited to your M-PESA account. Your new M-PESA account balance is Ksh500.50.",
            "reversed", 300.0, "Reversal of TLT0ZZ9YY8", 500.5,
        )
        assertFalse(parse("TLT1AB2CD3 confirmed. Reversal of transaction TLT0ZZ9YY8 has been successfully reversed  on 29/12/26  at 4:28 PM and Ksh300.00 is credited to your M-PESA account. New M-PESA account balance is Ksh500.50.")!!.isReceived)
    }

    // ── till (ADR-0036) ──

    @Test
    fun `a customer pays the till`() {
        for (body in listOf(
            "TLT1AB2CD3 Confirmed.on 29/12/26 at 4:28 PMKsh500.00 received from 254712345678 john doe. New Account balance is Ksh1,400.00. Transaction cost, Ksh2.75.  Receiving payments of Ksh 500 & below in your Lipa na M-PESA till is now FREE!",
            "TLT1AB2CD3 Confirmed.on 29/12/26 at 4:28 PMKsh500.00 received from 254712345678 john doe. New Account balance is Ksh1,400.00. Transaction cost, Ksh 2.75.",
        )) {
            check(body, "received", 500.0, "john doe", 1400.0, "till", 2.75)
            assertEquals("254712345678", MpesaParser.phoneOf(body))
            assertTrue(parse(body)!!.isReceived)
        }
        check(
            "TLT1AB2CD3 Confirmed. on 29/12/26 at 4:28 PM Ksh500.00 received from 254712345678 JOHN DOE. New Merchant Account Balance is Ksh1,400.00.",
            "received", 500.0, "JOHN DOE", 1400.0, "till",
        )
    }

    @Test
    fun `a bank pays the till, and the number it writes into the name stays on the phone`() {
        val kcb = "TLT1AB2CD3 Confirmed on 29/12/26 at 4:28 PM Ksh500.00 received from 522522-KCB BANK:254712345678 - JOHN DOE. New Account balance is Ksh1,400.00."
        check(kcb, "received", 500.0, "522522-KCB BANK: JOHN DOE", 1400.0, "till")
        assertEquals("254712345678", MpesaParser.phoneOf(kcb))
        check(
            "TLT1AB2CD3 Confirmed on 29/12/26 at 4:28 PM Ksh500.00 received from 123456-SOME  Bank LTD:B2B Payment by 254712345678. New Account balance is Ksh1,400.00.",
            "received", 500.0, "123456-SOME Bank LTD:B2B Payment by", 1400.0, "till",
        )
    }

    @Test
    fun `a settlement is two entries, and neither is money received`() {
        val into = "TLT1AB2CD3 Confirmed.on 29/12/26 at 4:28 PMKsh1,400.00 received as settlement from    SHOP NAME - 123456. New Merchant Account balance is Ksh1,400.00."
        val out = "TLT1AB2CD3 Confirmed. Ksh1,400.00 has been settled to Head office on 29/12/26 at 4:28 PM New Merchant Account balance is Ksh0.00"
        check(into, "settlement_in", 1400.0, "SHOP NAME - 123456", 1400.0, "till")
        check(out, "settlement_out", 1400.0, "Head office", 0.0, "till")
        assertFalse(parse(into)!!.isReceived)
        assertFalse("the same code and time, but two entries", parse(into)!!.identity == parse(out)!!.identity)
    }

    @Test
    fun `money taken out of the till, and its arrival in the person's own account`() {
        val out = "TLT1AB2CD3 Confirmed. Ksh1,000.00 sent to JOHN DOE 0712345678 on 29/12/26 at 4:28 PM. . New Merchant Account Balance is Ksh400.00. Transaction cost, Ksh0.00. Dial *234# then select Business Loan"
        val into = "TLT1AB2CD3 Confirmed.You have received Ksh1,000.00 from SHOP NAME 123456 on 29/12/26 at 4:28 PM New M-PESA balance is Ksh1,200.00.  Separate personal and business funds through Pochi la Biashara on *334#."
        check(out, "withdrawn", 1000.0, "JOHN DOE", 400.0, "till", 0.0)
        check(into, "received", 1000.0, "SHOP NAME", 1200.0)
        assertFalse(parse(into)!!.identity == parse(out)!!.identity)
    }

    @Test
    fun `the till pays a business`() {
        for (middle in listOf("for account 123 on ", "")) check(
            "TLT1AB2CD3 Confirmed.  Ksh300.00   transferred to SOME BUSINESS ${middle}29/12/26 at 4:28 PM. Merchant Account Balance is Ksh400.00. Transaction cost, Ksh0.00.",
            "paid", 300.0, "SOME BUSINESS", 400.0, "till", 0.0,
        )
    }

    @Test
    fun `the identity of an entry that is not about a till has not changed`() {
        val t = parse("TLT1AB2CD3 Confirmed.You have received Ksh15.00 from JANE DOE 0712345678 on 29/12/26 at 4:28 PM  New M-PESA balance is Ksh369.16.")!!
        assertEquals("TLT1AB2CD3@2026-12-29T16:28:00+03:00", t.identity)
    }

    // ── phone number (kept on the phone only) ──

    @Test
    fun `the other person's phone number is read from received and sent messages`() {
        assertEquals("0712345678", MpesaParser.phoneOf("UBS12312898S Confirmed.You have received Ksh15.00 from AMUSH 0712345678 on 27/2/26 at 12:12 PM  New M-PESA balance is Ksh369.16."))
        assertEquals("254712345678", MpesaParser.phoneOf("RKA12345XY Confirmed.Ksh500.00 sent to JOHN DOE 254712345678 on 1/1/24 at 10:55 AM  New M-PESA balance is Ksh1,200.00."))
    }

    @Test
    fun `a paybill account number or a business payment is not a phone number`() {
        assertNull(MpesaParser.phoneOf("RKA12345XY Confirmed.Ksh100.00 sent to KPLC PREPAID for account 14212345678 on 1/1/24 at 10:55 AM  New M-PESA balance is Ksh900.00."))
        assertNull(MpesaParser.phoneOf("RKA12345XY Confirmed.You have received Ksh300.00 from SOME BUSINESS on 1/1/24 at 10:55 AM  New M-PESA balance is Ksh900.00."))
    }

    // ── messages that could not be read ──

    @Test
    fun `an unknown message about money moving should be checked`() {
        val unknown = "RKA12345XY Confirmed. on 1/1/24 at 10:55 AM Ksh250.00 received from 2547XXXX678 JANE. New Utility balance is Ksh900.00."
        assertNull(parse(unknown))
        assertTrue(MpesaParser.mayBePayment(unknown))
        assertTrue(MpesaParser.mayBePayment("Your reversal of Ksh 300.00 has been processed."))
    }

    @Test
    fun `offers, notices and failed transactions raise no alarm`() {
        assertFalse(MpesaParser.mayBePayment("Dial *334# to access M-PESA services. Enjoy Fuliza M-PESA today!"))
        assertFalse(MpesaParser.mayBePayment("Your M-PESA PIN was changed successfully."))
        assertFalse(MpesaParser.mayBePayment("Failed. You have insufficient funds in your M-PESA account to pay Ksh500.00. Money was not sent."))
        assertFalse(MpesaParser.mayBePayment(""))
        assertFalse(MpesaParser.mayBePayment("TLT1AB2CD3 Confirmed. Your account balance was: M-PESA Account : Ksh100.00 on 29/12/26 at 4:28 PM. Transaction cost, Ksh0.00."))
    }
}
