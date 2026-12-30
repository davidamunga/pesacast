package com.pesacast.android.ui

import android.content.Context
import android.content.Intent
import android.os.Bundle
import android.widget.Toast
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import androidx.core.widget.doAfterTextChanged
import androidx.lifecycle.lifecycleScope
import com.pesacast.android.R
import com.pesacast.android.databinding.ActivityServerEditBinding
import com.pesacast.android.payments.Destination
import com.pesacast.android.transport.TransportManager
import com.pesacast.android.webhook.Servers
import com.pesacast.android.webhook.TestResult
import com.pesacast.android.webhook.WebhookUrl
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * Name, address and credentials of one of the user's servers, or of a new one. They are saved, and
 * used, only if a test succeeds.
 */
class ServerEditActivity : AppCompatActivity() {

    private lateinit var binding: ActivityServerEditBinding
    private val transport by lazy { TransportManager.getInstance(this) }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        binding = ActivityServerEditBinding.inflate(layoutInflater)
        setContentView(binding.root)
        binding.root.padForSystemBars()
        binding.btnBack.setOnClickListener { finish() }

        val settings = transport.servers.find(serverId)?.settings
        binding.title.setText(if (settings == null) R.string.server_add_title else R.string.server_edit_title)
        if (savedInstanceState == null && settings != null) {
            binding.name.setText(settings.name)
            binding.url.setText(settings.url)
            binding.token.setText(settings.token)
            binding.secret.setText(settings.secret)
        }
        binding.note.setText(if (settings?.enabled == true) R.string.server_edit_note_change else R.string.server_edit_note_new)
        binding.url.doAfterTextChanged { showAddressError(null) }
        binding.btnSave.setOnClickListener { save() }
    }

    /** The server to change, or null to add one. */
    private val serverId: String? get() = intent.getStringExtra(EXTRA_SERVER)

    private fun showAddressError(message: String?) {
        if (binding.urlBox.error == message) return
        binding.urlBox.error = message
        // Clearing an error also clears the help under the field.
        if (message == null) binding.urlBox.helperText = getString(R.string.server_address_help)
    }

    private fun save() {
        val name = binding.name.text?.toString().orEmpty()
        val url = binding.url.text?.toString().orEmpty().trim()
        val token = binding.token.text?.toString().orEmpty()
        val secret = binding.secret.text?.toString().orEmpty()
        val problem = WebhookUrl.validate(url)
        if (problem != null) {
            showAddressError(if (url.startsWith("https://", ignoreCase = true)) problem else getString(R.string.server_address_error))
            binding.url.requestFocus()
            return
        }
        if (transport.servers.same(url, token, exceptId = serverId) != null) {
            showAddressError(getString(R.string.server_same_error))
            binding.url.requestFocus()
            return
        }
        // Only the name is new, so there is nothing to test. It also works while the server is down.
        val settings = transport.servers.find(serverId)?.settings
        if (settings != null && settings.name != name.trim() && settings.canEnable() && settings.matches(url, token, secret)) {
            settings.name = name
            finish()
            return
        }
        binding.btnSave.isEnabled = false
        binding.result.setTextColor(ContextCompat.getColor(this, R.color.text_primary))
        binding.result.showText(getString(R.string.test_sending))
        lifecycleScope.launch {
            val result = withContext(Dispatchers.IO) { transport.saveServer(serverId, name, url, token, secret) }
            binding.btnSave.isEnabled = true
            when (result) {
                is TestResult.Success -> {
                    Toast.makeText(this@ServerEditActivity, R.string.server_saved, Toast.LENGTH_LONG).show()
                    finish()
                }
                is TestResult.Failure ->
                    showProblem(getString(R.string.server_test_failed, DestinationText.sentence(result.message)))
                null -> showProblem(getString(R.string.add_row_server_full, Servers.MAX))
            }
        }
    }

    private fun showProblem(message: String) {
        binding.result.setTextColor(ContextCompat.getColor(this, R.color.problem))
        binding.result.showText(message)
    }

    companion object {
        private const val EXTRA_SERVER = "com.pesacast.android.extra.SERVER_ID"

        fun intent(context: Context, server: Destination) =
            Intent(context, ServerEditActivity::class.java).putExtra(EXTRA_SERVER, server.id)
    }
}
