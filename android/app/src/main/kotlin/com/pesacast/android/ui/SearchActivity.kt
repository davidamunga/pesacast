package com.pesacast.android.ui

import android.os.Bundle
import androidx.appcompat.app.AppCompatActivity
import androidx.core.view.isVisible
import androidx.core.widget.doAfterTextChanged
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import androidx.recyclerview.widget.LinearLayoutManager
import com.pesacast.android.R
import com.pesacast.android.databinding.ActivitySearchBinding
import com.pesacast.android.model.MpesaTransaction
import com.pesacast.android.payments.DirectionFilter
import com.pesacast.android.payments.PaymentRow
import com.pesacast.android.payments.PaymentRows
import com.pesacast.android.payments.PaymentSearch
import com.pesacast.android.payments.PaymentStore
import kotlinx.coroutines.launch

class SearchActivity : AppCompatActivity() {

    private lateinit var binding: ActivitySearchBinding
    private val store by lazy { PaymentStore.getInstance(this) }
    private val adapter = PaymentAdapter(showDay = true) { startActivity(PaymentDetailActivity.intent(this, it.key)) }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        binding = ActivitySearchBinding.inflate(layoutInflater)
        setContentView(binding.root)
        binding.root.padForSystemBars()
        binding.results.layoutManager = LinearLayoutManager(this)
        binding.results.adapter = adapter

        binding.btnBack.setOnClickListener { finish() }
        binding.query.doAfterTextChanged { render() }
        binding.filters.setOnCheckedStateChangeListener { _, _ -> render() }
        binding.accounts.setOnCheckedStateChangeListener { _, _ -> render() }
        if (savedInstanceState == null) binding.query.requestFocus()

        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.STARTED) { store.state.collect { render() } }
        }
    }

    private fun render() {
        val direction = when (binding.filters.checkedChipId) {
            R.id.chipReceived -> DirectionFilter.Received
            R.id.chipSent -> DirectionFilter.Sent
            R.id.chipMoved -> DirectionFilter.Moved
            else -> DirectionFilter.All
        }
        binding.accounts.isVisible = store.state.value.payments.any { it.txn.isTill }
        val account = when (binding.accounts.checkedChipId) {
            R.id.chipTill -> MpesaTransaction.TILL
            R.id.chipMpesa -> MpesaTransaction.MPESA
            else -> null
        }
        val query = binding.query.text?.toString().orEmpty()
        val found = PaymentSearch.filter(store.state.value.payments, query, direction, account)
        adapter.submitList(found.map { PaymentRow.Item(it) })

        val count = resources.getQuantityString(R.plurals.search_count, found.size, found.size)
        binding.summary.text = when {
            found.isEmpty() -> getString(R.string.search_none)
            query.isBlank() && direction == DirectionFilter.All && account == null -> getString(R.string.search_hint)
            direction == DirectionFilter.Sent || direction == DirectionFilter.Moved -> count
            else -> PaymentText.found(this, count, PaymentRows.received(found))
        }
    }
}
