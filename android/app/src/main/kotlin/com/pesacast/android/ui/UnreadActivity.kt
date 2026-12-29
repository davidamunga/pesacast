package com.pesacast.android.ui

import android.content.ActivityNotFoundException
import android.content.Intent
import android.net.Uri
import android.os.Bundle
import android.widget.Toast
import androidx.appcompat.app.AppCompatActivity
import com.pesacast.android.R
import com.pesacast.android.databinding.ActivityUnreadBinding
import com.pesacast.android.payments.PaymentStore
import java.time.Instant

/** Sends the user to their Messages app for M-PESA messages PesaCast could not read; it never shows the text. */
class UnreadActivity : AppCompatActivity() {

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val binding = ActivityUnreadBinding.inflate(layoutInflater)
        setContentView(binding.root)
        binding.root.padForSystemBars()
        binding.btnBack.setOnClickListener { finish() }

        val store = PaymentStore.getInstance(this)
        val unread = store.state.value.unread
        if (unread.isEmpty()) {
            finish()
            return
        }
        binding.headline.text = resources.getQuantityString(R.plurals.unread_headline, unread.size, unread.size)
        binding.times.text = unread.joinToString("\n") { PaymentText.dayAndTime(this, Instant.ofEpochMilli(it)) }
        binding.btnOpenMessages.setOnClickListener {
            open(
                Intent.makeMainSelectorActivity(Intent.ACTION_MAIN, Intent.CATEGORY_APP_MESSAGING)
                    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK), // as if opened from its own icon
                R.string.unread_no_messages_app,
            )
        }
        binding.btnReport.setOnClickListener {
            open(Intent(Intent.ACTION_VIEW, Uri.parse(getString(R.string.url_report_message))), R.string.unread_no_browser)
        }
        binding.btnChecked.setOnClickListener {
            store.clearUnread()
            finish()
        }
    }

    private fun open(intent: Intent, failure: Int) {
        try {
            startActivity(intent)
        } catch (_: ActivityNotFoundException) {
            Toast.makeText(this, failure, Toast.LENGTH_LONG).show()
        }
    }
}
