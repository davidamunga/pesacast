package com.pesacast.android.setup

import android.content.Intent
import android.os.Bundle
import android.view.View
import androidx.appcompat.app.AppCompatActivity
import androidx.lifecycle.lifecycleScope
import com.pesacast.android.R
import com.pesacast.android.ui.padForSystemBars
import com.pesacast.android.databinding.ActivityProvisionBinding
import com.pesacast.android.transport.TransportManager
import com.pesacast.android.webhook.Server
import com.pesacast.android.webhook.Servers
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * Lets `adb` (or another app) offer a webhook configuration, for example
 *
 *     adb shell am start -n com.pesacast.android/.setup.ProvisionActivity \
 *         --es webhook_url https://example.com/hook --es webhook_token ... --es webhook_secret ...
 *
 * This activity has to be exported so `adb` can start it, which means any app can start it too.
 * What makes that safe (ADR-0015) is that **nothing is applied until the user taps Save and test**
 * on a screen that shows the destination host, only `https` is accepted, the webhook is only
 * switched on after a successful test, there is no intent filter (so no web page or link can open
 * it), and the incoming extras are dropped as soon as they are read. Do not weaken any of these.
 */
class ProvisionActivity : AppCompatActivity() {

    private lateinit var binding: ActivityProvisionBinding

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        binding = ActivityProvisionBinding.inflate(layoutInflater)
        setContentView(binding.root)
        binding.root.padForSystemBars()

        val request = ProvisionRequest.parse(
            intent.getStringExtra(EXTRA_URL),
            intent.getStringExtra(EXTRA_TOKEN),
            intent.getStringExtra(EXTRA_SECRET),
        )
        // The values now live only in `request`; do not keep a copy in the activity's intent.
        intent = Intent()

        binding.btnCancel.setOnClickListener { finish() }
        when (request) {
            is ProvisionRequest.Invalid -> showInvalid(request.reason)
            is ProvisionRequest.Valid ->
                if (target(request) == null && !servers.canAdd) showInvalid(getString(R.string.provision_full, Servers.MAX))
                else showConfirmation(request)
        }
    }

    private val servers get() = TransportManager.getInstance(this).servers

    /** The server that this request changes, or null if it adds one (ADR-0034). */
    private fun target(request: ProvisionRequest.Valid): Server? = servers.withAddress(request.url, request.token.orEmpty())

    private fun showInvalid(reason: String) {
        binding.tvHeadline.setText(R.string.provision_invalid_title)
        binding.tvHost.text = reason
        binding.tvUrl.setText(R.string.provision_invalid_note)
        binding.tvDetails.visibility = View.GONE
        binding.tvWarning.visibility = View.GONE
        binding.btnConfirm.visibility = View.GONE
        binding.btnCancel.setText(R.string.provision_close)
    }

    private fun showConfirmation(request: ProvisionRequest.Valid) {
        val target = target(request)
        val others = servers.all.value.filter { it != target && it.settings.enabled }
        binding.tvHeadline.setText(R.string.provision_headline)
        binding.tvHost.text = request.displayHost
        binding.tvUrl.text = request.url
        binding.tvDetails.text = buildString {
            append(
                getString(
                    when {
                        request.token != null && request.secret != null -> R.string.provision_details_with_both
                        request.token != null -> R.string.provision_details_token
                        request.secret != null -> R.string.provision_details_secret
                        else -> R.string.provision_details_none
                    }
                )
            )
            if (target != null) append("\n\n").append(getString(R.string.provision_changes))
            if (others.isNotEmpty()) {
                append("\n\n").append(getString(R.string.provision_also, others.joinToString { it.settings.label }))
            }
            if (request.isPunycode) append("\n\n").append(getString(R.string.provision_punycode))
        }
        binding.tvWarning.setText(R.string.provision_warning)
        binding.btnConfirm.setOnClickListener { apply(request) }
    }

    private fun apply(request: ProvisionRequest.Valid) {
        binding.btnConfirm.isEnabled = false
        binding.btnCancel.isEnabled = false
        binding.tvResult.visibility = View.VISIBLE
        binding.tvResult.setText(R.string.provision_testing)

        val appContext = applicationContext
        lifecycleScope.launch {
            val outcome = withContext(Dispatchers.IO) {
                val transport = TransportManager.getInstance(appContext)
                Provisioner.apply(request, AndroidProvisionStore(transport.servers, target(request)), transport::sendWebhookTest)
            }
            binding.btnConfirm.visibility = View.GONE
            binding.btnCancel.isEnabled = true
            binding.btnCancel.setText(R.string.provision_close)
            binding.tvResult.text = when (outcome) {
                is ProvisionOutcome.Enabled -> getString(R.string.provision_enabled, outcome.httpCode)
                is ProvisionOutcome.SavedNotEnabled -> getString(R.string.provision_not_enabled, outcome.message)
            }
        }
    }

    /** Works on [server], which is added by [save] if there is none yet. */
    private class AndroidProvisionStore(private val servers: Servers, private var server: Server?) : ProvisionStore {
        override fun setEnabled(enabled: Boolean) { server?.settings?.enabled = enabled }
        override fun save(url: String, token: String, secret: String) {
            val known = server
            if (known == null) server = servers.add("", url, token, secret)
            else known.settings.save(known.settings.name, url, token, secret)
        }
        override fun markVerified() { server?.settings?.markVerified() }
        override fun wakeSender() { server?.delivery?.settingsChanged() }
    }

    companion object {
        const val EXTRA_URL = "webhook_url"
        const val EXTRA_TOKEN = "webhook_token"
        const val EXTRA_SECRET = "webhook_secret"
    }
}
