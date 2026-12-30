package com.pesacast.android.ui

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.content.res.ColorStateList
import android.os.Build
import android.os.Bundle
import android.view.View
import android.widget.Toast
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import androidx.core.widget.ImageViewCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import com.pesacast.android.R
import com.pesacast.android.model.MpesaTransaction
import com.pesacast.android.util.PreferencesManager
import com.pesacast.android.databinding.ActivityPaymentDetailBinding
import com.pesacast.android.databinding.ItemDeliveryBinding
import com.pesacast.android.databinding.ItemDetailFieldBinding
import com.pesacast.android.payments.Delivery
import com.pesacast.android.payments.DeliveryState
import com.pesacast.android.payments.Destination
import com.pesacast.android.payments.Money
import com.pesacast.android.payments.NotSentReason
import com.pesacast.android.payments.Payment
import com.pesacast.android.transport.TransportManager
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import java.time.Instant

/** One payment: what the message said, and whether it reached each destination. */
class PaymentDetailActivity : AppCompatActivity() {

    private lateinit var binding: ActivityPaymentDetailBinding
    private val transport by lazy { TransportManager.getInstance(this) }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        binding = ActivityPaymentDetailBinding.inflate(layoutInflater)
        setContentView(binding.root)
        binding.root.padForSystemBars()
        binding.btnBack.setOnClickListener { finish() }

        val key = intent.getStringExtra(EXTRA_KEY)
        val payment = key?.let(transport.payments::find)
        if (payment == null) { // too old and dropped from the history since the list was drawn
            finish()
            return
        }
        showMessage(payment)
        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.STARTED) {
                transport.payments.state
                    .map { s -> s.payments.firstOrNull { it.key == key } }
                    .distinctUntilChanged()
                    .collect { it?.let(::showDeliveries) }
            }
        }
    }

    private fun showMessage(p: Payment) {
        binding.title.setText(
            when (p.txn.direction) {
                "received" -> R.string.detail_title_received
                "sent" -> R.string.detail_title_sent
                "withdrawn" -> if (p.txn.isTill) R.string.direction_withdrawn_till else R.string.detail_title_withdrawn
                MpesaTransaction.DEPOSITED -> R.string.direction_deposited
                MpesaTransaction.REVERSED -> R.string.detail_title_reversed
                MpesaTransaction.SETTLEMENT_IN -> R.string.direction_settlement_in
                MpesaTransaction.SETTLEMENT_OUT -> R.string.direction_settlement_out
                "airtime" -> R.string.detail_title_airtime
                "fuliza" -> R.string.direction_fuliza
                else -> R.string.detail_title_paid
            },
        )
        binding.amount.text = PaymentText.amountWithCurrency(this, p)
        binding.amount.setTextColor(ContextCompat.getColor(this, if (p.txn.isReceived) R.color.brand else R.color.text_primary))
        binding.party.text = p.txn.from
        // Only money that seems to have come in can trick someone into handing over goods.
        if (p.txn.isTill) {
            binding.cautionText.setText(R.string.detail_caution_till)
            binding.btnBalance.setText(R.string.detail_show_till_balance)
        }
        binding.caution.visibility = if (p.txn.isReceived) View.VISIBLE else View.GONE

        field(R.string.detail_code, p.txn.ref) { copyCode(p.txn.ref) }
        field(R.string.detail_date, PaymentText.fullDate(p.occurredAt))
        p.phone?.let { field(R.string.detail_phone, it) }
        if (p.txn.isTill) {
            val till = getString(R.string.account_till)
            field(R.string.filter_account, PreferencesManager(this).tillName?.let { getString(R.string.detail_joined, till, it) } ?: till)
        }
        p.txn.transactionCost?.let { field(R.string.detail_fee, getString(R.string.detail_kes, Money.format(it))) }

        // Hidden until asked for: staff may be using this phone.
        binding.btnBalance.setOnClickListener {
            binding.btnBalance.isEnabled = false
            binding.btnBalance.setTextColor(ContextCompat.getColor(this, R.color.text_primary))
            binding.btnBalance.text = getString(R.string.detail_balance_after, Money.format(p.txn.balance))
        }
    }

    private fun field(label: Int, value: String, onCopy: (() -> Unit)? = null) {
        val row = ItemDetailFieldBinding.inflate(layoutInflater, binding.fields, true)
        row.row.stackIfLargeText()
        row.label.setText(label)
        row.value.text = value
        if (onCopy != null) {
            row.btnCopy.visibility = View.VISIBLE
            row.btnCopy.setOnClickListener { onCopy() }
        }
    }

    private fun showDeliveries(p: Payment) {
        binding.deliveries.removeAllViews()
        binding.deliveryHeading.visibility = if (p.deliveries.isEmpty()) View.GONE else View.VISIBLE
        // In the order of the Destinations tab, then what was sent to servers that are gone.
        val current = listOf(Destination.Desktop) + transport.servers.all.value.map { it.destination }
        for (destination in current + (p.deliveries.keys - current.toSet())) {
            p.deliveries[destination]?.let { showDelivery(p, destination, it) }
        }
    }

    private fun showDelivery(p: Payment, destination: Destination, d: Delivery) {
        val row = ItemDeliveryBinding.inflate(layoutInflater, binding.deliveries, true)
        val server = destination.isServer
        val settings = transport.servers.find(destination.id)?.settings
        val serverOn = settings?.enabled == true
        row.icon.setImageResource(if (server) R.drawable.ic_server else R.drawable.ic_computer)
        row.name.text = when {
            !server -> getString(R.string.delivery_desktop)
            settings == null -> getString(R.string.delivery_server_removed)
            else -> settings.label
        }
        row.state.text = when (d.state) {
            DeliveryState.Sent -> getString(R.string.delivery_sent, PaymentText.dayAndTime(this, Instant.ofEpochMilli(d.at)))
            DeliveryState.Waiting -> getString(
                when {
                    !server -> R.string.delivery_waiting_desktop
                    serverOn -> R.string.delivery_waiting_server
                    else -> R.string.delivery_waiting_server_off
                },
            )
            DeliveryState.NotSent -> getString(
                when (d.reason) {
                    NotSentReason.Refused -> R.string.delivery_refused
                    NotSentReason.Expired -> R.string.delivery_expired
                    NotSentReason.TurnedOff -> R.string.delivery_turned_off
                    NotSentReason.Interrupted, null -> R.string.delivery_interrupted
                },
            )
        }
        val ink = when (d.state) {
            DeliveryState.Sent -> R.color.brand
            DeliveryState.Waiting -> R.color.warning
            DeliveryState.NotSent -> R.color.problem
        }
        val colour = ContextCompat.getColor(this, ink)
        row.mark.setImageResource(if (d.state == DeliveryState.Sent) R.drawable.ic_check else R.drawable.ic_alert)
        ImageViewCompat.setImageTintList(row.mark, ColorStateList.valueOf(colour))
        if (d.state != DeliveryState.Sent) row.state.setTextColor(colour)

        // Never offered for something already delivered, and not where sending is switched off. A
        // computer that is merely away gets its payments by itself.
        val canResend = if (server) serverOn && d.state != DeliveryState.Sent
        else transport.desktopInUse() && d.state == DeliveryState.NotSent
        row.btnResend.visibility = if (canResend) View.VISIBLE else View.GONE
        row.btnResend.setOnClickListener { transport.resend(p.key, destination) }
    }

    private fun copyCode(code: String) {
        val clipboard = getSystemService(ClipboardManager::class.java) ?: return
        clipboard.setPrimaryClip(ClipData.newPlainText(getString(R.string.detail_code), code))
        // Android 13 and newer shows its own confirmation.
        if (Build.VERSION.SDK_INT < 33) Toast.makeText(this, R.string.toast_copied, Toast.LENGTH_SHORT).show()
    }

    companion object {
        private const val EXTRA_KEY = "com.pesacast.android.extra.PAYMENT_KEY"

        fun intent(context: Context, key: String) =
            Intent(context, PaymentDetailActivity::class.java).putExtra(EXTRA_KEY, key)
    }
}
