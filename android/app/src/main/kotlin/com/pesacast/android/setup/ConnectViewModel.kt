package com.pesacast.android.setup

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.viewModelScope
import com.pesacast.android.transport.TransportManager
import com.pesacast.android.webhook.UrlConnectionPoster
import com.pesacast.android.webhook.WebhookUrl
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.security.SecureRandom

/** Keeps what happens with a setup link while the screen turns, so the code is not used twice. */
class ConnectViewModel(app: Application, saved: SavedStateHandle) : AndroidViewModel(app) {

    sealed class Step {
        /** Nothing was sent yet. [again] if this phone already sends to that host. [failed] is what went wrong last. */
        data class Ask(val again: Boolean, val failed: ConnectOutcome? = null) : Step()
        /** Too late to cancel if [testing]: the server may already have let go of the phone before this one. */
        data class Working(val again: Boolean, val testing: Boolean = false) : Step()
        object Broken : Step()
        object Full : Step()
        object Ended : Step()
        object Connected : Step()
    }

    private val transport = TransportManager.getInstance(app)
    private val servers = transport.servers
    private var connector: Connector? = null
    private var work: Job? = null
    private var stopped = false
    private var testing = false

    // Saved, because Android can stop the app between the server's answer and the next try.
    private val claim: String = saved[KEY_CLAIM] ?: newClaim().also { saved[KEY_CLAIM] = it }

    var link: ConnectLink? = null
        private set

    private val _step = MutableStateFlow<Step>(Step.Broken)
    val step: StateFlow<Step> = _step.asStateFlow()

    /** Shows [text]. Does nothing when the screen comes back. */
    fun open(text: String?) {
        if (link != null) return
        val valid = ConnectLink.parse(text) ?: return
        link = valid
        val there = servers.all.value.filter { WebhookUrl.host(it.settings.url).equals(valid.host, ignoreCase = true) }
        // Checked before the code is used, so that the link still works after making room.
        _step.value = if (there.isNotEmpty() || servers.canAdd) Step.Ask(there.any { it.settings.enabled }) else Step.Full
        connector = Connector(
            valid, claim, UrlConnectionPoster(keepBody = true),
            knows = { known(it)?.settings?.enabled == true },
        ) { settings ->
            val known = known(settings)
            transport.saveServer(
                known?.id, known?.settings?.name.orEmpty(), settings.url, settings.token.orEmpty(), settings.secret.orEmpty(), ::startTest,
            )
        }
    }

    private fun known(settings: ProvisionRequest.Valid) = servers.withAddress(settings.url, settings.token.orEmpty())

    fun connect() {
        val now = _step.value as? Step.Ask ?: return
        val connector = connector ?: return
        _step.value = Step.Working(now.again)
        work = viewModelScope.launch {
            _step.value = when (val outcome = withContext(Dispatchers.IO) { connector.connect(now.again) }) {
                ConnectOutcome.Connected -> Step.Connected
                ConnectOutcome.Ended -> Step.Ended
                ConnectOutcome.Full -> Step.Full
                ConnectOutcome.Another -> Step.Ask(again = false, outcome)
                else -> Step.Ask(now.again, outcome)
            }
            synchronized(this@ConnectViewModel) { testing = false }
        }
    }

    /** False if the user left before it, and then nothing is tested or saved. */
    @Synchronized
    private fun startTest(): Boolean {
        if (stopped) return false
        testing = true
        (_step.value as? Step.Working)?.let { _step.value = it.copy(testing = true) }
        return true
    }

    /**
     * The user leaves. False if a test is on its way: a server that hears from its new phone stops
     * taking payments from the old one, so from there on this phone must keep what it was given.
     */
    @Synchronized
    fun stop(): Boolean {
        if (testing) return false
        stopped = true
        work?.cancel()
        return true
    }

    override fun onCleared() {
        stop()
    }

    private fun newClaim(): String {
        val bytes = ByteArray(16).also { SecureRandom().nextBytes(it) }
        return bytes.joinToString("") { "%02x".format(it) }
    }

    private companion object {
        const val KEY_CLAIM = "claim"
    }
}
