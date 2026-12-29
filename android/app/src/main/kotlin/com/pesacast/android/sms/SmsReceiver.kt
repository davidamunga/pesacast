package com.pesacast.android.sms

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.provider.Telephony
import android.util.Log
import com.pesacast.android.payments.PaymentSound
import com.pesacast.android.transport.TransportManager
import com.pesacast.android.util.PreferencesManager

private const val TAG = "SmsReceiver"
private const val MPESA_SENDER = "MPESA"

class SmsReceiver : BroadcastReceiver() {

    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Telephony.Sms.Intents.SMS_RECEIVED_ACTION) return

        val messages = Telephony.Sms.Intents.getMessagesFromIntent(intent)
        if (messages.isNullOrEmpty()) return

        val prefs = PreferencesManager(context)
        prefs.smsAccess.note(granted = true, now = System.currentTimeMillis())
        val transport = TransportManager.getInstance(context)

        // Group multi-part SMS by display originating address, then join bodies
        val grouped = messages.groupBy { it.displayOriginatingAddress }

        for ((sender, parts) in grouped) {
            if (!sender.equals(MPESA_SENDER, ignoreCase = true)) continue

            val fullBody = parts.joinToString("") { it.displayMessageBody }
            Log.d(TAG, "M-PESA SMS received (${fullBody.length} chars)")

            val txn = MpesaParser.parse(fullBody)
            if (txn != null) {
                val isNew = transport.deliver(txn, MpesaParser.phoneOf(fullBody))
                if (isNew && txn.isReceived && prefs.paymentSound) PaymentSound.play(context)
            } else if (MpesaParser.mayBePayment(fullBody)) {
                transport.payments.addUnread()
            }
        }
    }
}
