package com.pesacast.android.ui

import android.view.LayoutInflater
import android.view.View
import android.view.ViewGroup
import androidx.core.content.ContextCompat
import androidx.recyclerview.widget.DiffUtil
import androidx.recyclerview.widget.ListAdapter
import androidx.recyclerview.widget.RecyclerView
import androidx.viewbinding.ViewBinding
import com.pesacast.android.R
import com.pesacast.android.databinding.ItemArrivalBinding
import com.pesacast.android.databinding.ItemDayBinding
import com.pesacast.android.databinding.ItemPaymentBinding
import com.pesacast.android.payments.Money
import com.pesacast.android.payments.Payment
import com.pesacast.android.payments.PaymentRow

/** [showDay] adds the day to each row, for lists that are not grouped by day. */
class PaymentAdapter(private val showDay: Boolean = false, private val onOpen: (Payment) -> Unit) :
    ListAdapter<PaymentRow, PaymentAdapter.Holder>(Diff) {

    class Holder(val binding: ViewBinding) : RecyclerView.ViewHolder(binding.root)

    override fun getItemViewType(position: Int) = when (getItem(position)) {
        is PaymentRow.Arrival -> 0
        is PaymentRow.Day -> 1
        is PaymentRow.Item -> 2
    }

    override fun onCreateViewHolder(parent: ViewGroup, viewType: Int): Holder {
        val inflater = LayoutInflater.from(parent.context)
        return Holder(
            when (viewType) {
                0 -> ItemArrivalBinding.inflate(inflater, parent, false)
                1 -> ItemDayBinding.inflate(inflater, parent, false).also { it.row.stackIfLargeText() }
                else -> ItemPaymentBinding.inflate(inflater, parent, false).also { it.row.stackIfLargeText() }
            },
        )
    }

    override fun onBindViewHolder(holder: Holder, position: Int) {
        when (val row = getItem(position)) {
            is PaymentRow.Arrival -> bindArrival(holder.binding as ItemArrivalBinding, row.payment)
            is PaymentRow.Day -> bindDay(holder.binding as ItemDayBinding, row)
            is PaymentRow.Item -> bindItem(holder.binding as ItemPaymentBinding, row.payment)
        }
    }

    private fun bindArrival(b: ItemArrivalBinding, p: Payment) {
        val context = b.root.context
        b.amount.text = PaymentText.amountWithCurrency(context, p)
        b.party.text = p.txn.from
        b.detail.text = context.getString(R.string.arrival_detail, p.txn.ref)
        b.card.setOnClickListener { onOpen(p) }
    }

    private fun bindDay(b: ItemDayBinding, row: PaymentRow.Day) {
        val context = b.root.context
        b.day.text = PaymentText.day(context, row.date)
        b.total.text = context.getString(R.string.total_received, Money.format(row.receivedCents))
        b.note.visibility = if (row.note == null) View.GONE else View.VISIBLE
        b.note.text = row.note?.let { PaymentText.note(context, it) }
    }

    private fun bindItem(b: ItemPaymentBinding, p: Payment) {
        val context = b.root.context
        b.party.text = p.txn.from
        b.amount.text = PaymentText.amount(context, p)
        b.amount.setTextColor(ContextCompat.getColor(context, if (p.txn.isReceived) R.color.brand else R.color.text_primary))

        val time = if (showDay) PaymentText.dayAndTime(context, p.occurredAt) else PaymentText.time(p.occurredAt)
        val problem = PaymentText.problem(context, p)
        // Money in is the normal case and already has a plus sign, so only the other kinds are named.
        val second = problem ?: if (p.txn.isReceived) null else PaymentText.direction(context, p)
        b.detail.text = if (second == null) time else context.getString(R.string.detail_joined, time, second)
        b.detail.setTextColor(ContextCompat.getColor(context, if (problem != null) R.color.warning else R.color.text_muted))
        b.root.setOnClickListener { onOpen(p) }
    }

    private object Diff : DiffUtil.ItemCallback<PaymentRow>() {
        override fun areItemsTheSame(a: PaymentRow, b: PaymentRow) = when {
            a is PaymentRow.Day && b is PaymentRow.Day -> a.date == b.date
            a is PaymentRow.Item && b is PaymentRow.Item -> a.payment.key == b.payment.key
            a is PaymentRow.Arrival && b is PaymentRow.Arrival -> a.payment.key == b.payment.key
            else -> false
        }

        override fun areContentsTheSame(a: PaymentRow, b: PaymentRow) = a == b
    }
}
