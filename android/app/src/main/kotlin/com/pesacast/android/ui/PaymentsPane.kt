package com.pesacast.android.ui

import android.content.res.ColorStateList
import android.view.View
import androidx.core.content.ContextCompat
import androidx.core.view.updateLayoutParams
import androidx.core.widget.ImageViewCompat
import androidx.recyclerview.widget.LinearLayoutManager
import com.google.android.material.appbar.AppBarLayout
import com.pesacast.android.R
import com.pesacast.android.databinding.PanePaymentsBinding
import com.pesacast.android.payments.HomeKind
import com.pesacast.android.payments.HomeSnapshot
import com.pesacast.android.payments.HomeStatus
import com.pesacast.android.payments.Payment
import com.pesacast.android.payments.PaymentRow
import com.pesacast.android.payments.Tone

private const val SHORT_SCREEN_DP = 480

/** The Payments tab: one status line, then the payments. */
class PaymentsPane(
    private val binding: PanePaymentsBinding,
    onOpen: (Payment) -> Unit,
    onSearch: () -> Unit,
    onAllowSms: () -> Unit,
    onSetup: () -> Unit,
    private val onStatus: (HomeStatus) -> Unit,
) {
    private val context = binding.root.context
    private val adapter = PaymentAdapter(onOpen = onOpen)
    private var newestKey: String? = null
    private var showNewest = false

    init {
        binding.recyclerPayments.layoutManager = LinearLayoutManager(context)
        binding.recyclerPayments.adapter = adapter
        val screen = context.resources.configuration
        if (screen.fontScale >= LARGE_TEXT || screen.screenHeightDp < SHORT_SCREEN_DP) {
            // The header would leave too little room for the list, so let it scroll away.
            binding.header.updateLayoutParams<AppBarLayout.LayoutParams> {
                scrollFlags = AppBarLayout.LayoutParams.SCROLL_FLAG_SCROLL or
                    AppBarLayout.LayoutParams.SCROLL_FLAG_ENTER_ALWAYS
            }
        }
        binding.btnSearch.setOnClickListener { onSearch() }
        binding.btnAllowSms.setOnClickListener { onAllowSms() }
        binding.btnEmptySetup.setOnClickListener { onSetup() }
    }

    fun render(snapshot: HomeSnapshot, rows: List<PaymentRow>, smsLastWorkingAt: Long?) {
        renderStatus(snapshot.status, smsLastWorkingAt)

        val newest = snapshot.payments.payments.firstOrNull()?.key
        if (newest != newestKey) showNewest = true
        newestKey = newest
        // A new payment goes to the top; show it even if the user had scrolled down.
        // Remembered until a list is really shown: a delivery result often follows at once, and the
        // adapter then skips the first list together with its callback.
        adapter.submitList(rows) {
            if (showNewest) binding.recyclerPayments.scrollToPosition(0)
            showNewest = false
        }
        binding.recyclerPayments.visibility = if (rows.isEmpty()) View.GONE else View.VISIBLE
        binding.emptyState.visibility = if (rows.isEmpty()) View.VISIBLE else View.GONE
        binding.btnSearch.visibility = if (rows.isEmpty()) View.INVISIBLE else View.VISIBLE
    }

    private fun renderStatus(status: HomeStatus, smsLastWorkingAt: Long?) {
        val (tint, ink) = when (status.kind.tone) {
            Tone.Ok -> R.color.brand_tint to R.color.brand
            Tone.Warning -> R.color.warning_tint to R.color.warning
            Tone.Problem -> R.color.problem_tint to R.color.problem
        }
        binding.statusBox.visibility = View.VISIBLE
        binding.statusBox.backgroundTintList = ColorStateList.valueOf(ContextCompat.getColor(context, tint))
        binding.statusIcon.setImageResource(if (status.kind.tone == Tone.Ok) R.drawable.ic_check else R.drawable.ic_alert)
        ImageViewCompat.setImageTintList(binding.statusIcon, ColorStateList.valueOf(ContextCompat.getColor(context, ink)))
        // Only write text that changed, so a screen reader does not repeat the status on every refresh.
        val title = HomeText.title(context, status)
        val detail = HomeText.detail(context, status, smsLastWorkingAt)
        if (binding.statusTitle.text.toString() != title) binding.statusTitle.text = title
        if (binding.statusDetail.text.toString() != detail) binding.statusDetail.text = detail
        binding.btnAllowSms.visibility = if (status.kind == HomeKind.SmsOff) View.VISIBLE else View.GONE
        binding.statusRow.setOnClickListener { onStatus(status) }
    }
}
