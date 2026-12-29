package com.pesacast.android.ui

import android.os.Bundle
import android.widget.Toast
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import androidx.core.widget.doAfterTextChanged
import androidx.lifecycle.lifecycleScope
import com.pesacast.android.R
import com.pesacast.android.databinding.ActivityServerEditBinding
import com.pesacast.android.transport.TransportManager
import com.pesacast.android.webhook.TestResult
import com.pesacast.android.webhook.WebhookUrl
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** Address and credentials of the user's server. They are saved, and used, only if a test succeeds. */
class ServerEditActivity : AppCompatActivity() {

    private lateinit var binding: ActivityServerEditBinding
    private val transport by lazy { TransportManager.getInstance(this) }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        binding = ActivityServerEditBinding.inflate(layoutInflater)
        setContentView(binding.root)
        binding.root.padForSystemBars()
        binding.btnBack.setOnClickListener { finish() }

        val settings = transport.webhookSettings
        if (savedInstanceState == null) {
            binding.url.setText(settings.url)
            binding.token.setText(settings.token)
            binding.secret.setText(settings.secret)
        }
        binding.note.setText(if (settings.enabled) R.string.server_edit_note_change else R.string.server_edit_note_new)
        binding.url.doAfterTextChanged { showAddressError(null) }
        binding.btnSave.setOnClickListener { save() }
    }

    private fun showAddressError(message: String?) {
        if (binding.urlBox.error == message) return
        binding.urlBox.error = message
        // Clearing an error also clears the help under the field.
        if (message == null) binding.urlBox.helperText = getString(R.string.server_address_help)
    }

    private fun save() {
        val url = binding.url.text?.toString().orEmpty().trim()
        val token = binding.token.text?.toString().orEmpty()
        val secret = binding.secret.text?.toString().orEmpty()
        val problem = WebhookUrl.validate(url)
        if (problem != null) {
            showAddressError(if (url.startsWith("https://", ignoreCase = true)) problem else getString(R.string.server_address_error))
            binding.url.requestFocus()
            return
        }
        binding.btnSave.isEnabled = false
        binding.result.setTextColor(ContextCompat.getColor(this, R.color.text_primary))
        binding.result.showText(getString(R.string.test_sending))
        lifecycleScope.launch {
            val result = withContext(Dispatchers.IO) { transport.saveServer(url, token, secret) }
            binding.btnSave.isEnabled = true
            when (result) {
                is TestResult.Success -> {
                    Toast.makeText(this@ServerEditActivity, R.string.server_saved, Toast.LENGTH_LONG).show()
                    finish()
                }
                is TestResult.Failure -> {
                    binding.result.setTextColor(ContextCompat.getColor(this@ServerEditActivity, R.color.problem))
                    binding.result.showText(getString(R.string.test_server_failed, DestinationText.sentence(result.message)))
                }
            }
        }
    }
}
