package com.pesacast.android.ui

import android.content.Intent
import android.content.res.ColorStateList
import android.os.Bundle
import android.widget.Toast
import androidx.activity.viewModels
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import androidx.core.graphics.ColorUtils
import androidx.core.view.isVisible
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import com.pesacast.android.R
import com.pesacast.android.databinding.ActivityMainBinding
import com.pesacast.android.payments.Destination
import com.pesacast.android.payments.HomeKind
import com.pesacast.android.payments.HomeStatus
import com.pesacast.android.setup.SetupActivity
import com.pesacast.android.util.PreferencesManager
import kotlinx.coroutines.launch

/** The two tabs, Payments and Destinations. The transports belong to MirrorService, not to this screen. */
class MainActivity : AppCompatActivity() {

    private lateinit var binding: ActivityMainBinding
    private val vm: MainViewModel by viewModels()
    private val prefs by lazy { PreferencesManager(this) }
    private val sms = SmsAccess(this) { vm.refreshHome() }
    private val updates by lazy { UpdatePrompt(this) }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        binding = ActivityMainBinding.inflate(layoutInflater)
        setContentView(binding.root)
        binding.root.padForSystemBars()

        val payments = PaymentsPane(
            binding.panePayments,
            onOpen = { openPayment(it.key) },
            onSearch = { open(SearchActivity::class.java) },
            onAllowSms = sms::ask,
            onSetup = { open(SetupActivity::class.java) },
            onStatus = ::onStatusTapped,
        )
        val destinations = DestinationsPane(this, binding.paneDestinations, onChanged = vm::refreshHome)
        setupBottomNav()

        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.STARTED) {
                vm.home.collect { (snapshot, rows) ->
                    payments.render(snapshot, rows, prefs.smsAccess.lastWorkingAt)
                    destinations.render(snapshot)
                }
            }
        }
        openSetupOnFirstLaunch()
    }

    /** Someone who already allowed SMS, in an earlier version, has been through setup. */
    private fun openSetupOnFirstLaunch() {
        if (prefs.setupOpened) return
        prefs.setupOpened = true
        if (!sms.granted) open(SetupActivity::class.java)
    }

    private fun open(screen: Class<*>) = startActivity(Intent(this, screen))

    private fun openPayment(key: String) = startActivity(PaymentDetailActivity.intent(this, key))

    /** The status line leads to wherever its problem is explained or fixed. */
    private fun onStatusTapped(status: HomeStatus) {
        when (status.kind) {
            HomeKind.Stopped -> sms.startService()
            HomeKind.Unread -> open(UnreadActivity::class.java)
            HomeKind.NotDelivered -> status.paymentKey?.let(::openPayment)
            HomeKind.ServerCredentialsLost, HomeKind.ServerFailing ->
                startActivity(DestinationActivity.intent(this, status.server ?: return))
            HomeKind.ComputerAway -> startActivity(DestinationActivity.intent(this, Destination.Desktop))
            HomeKind.PhoneOnly, HomeKind.SmsOff, HomeKind.Offline, HomeKind.Ready, HomeKind.Working ->
                open(ThisPhoneActivity::class.java)
        }
    }

    private fun setupBottomNav() {
        val brand = ContextCompat.getColor(this, R.color.brand)
        binding.bottomNav.itemActiveIndicatorColor = ColorStateList.valueOf(ColorUtils.setAlphaComponent(brand, 25))
        binding.bottomNav.setOnItemSelectedListener { item ->
            showTab(item.itemId)
            true
        }
    }

    private fun showTab(id: Int) {
        binding.panePayments.root.isVisible = id == R.id.nav_payments
        binding.paneDestinations.root.isVisible = id == R.id.nav_destinations
    }

    /** The bar restores its own selection after a rotation without telling the listener. */
    override fun onRestoreInstanceState(savedInstanceState: Bundle) {
        super.onRestoreInstanceState(savedInstanceState)
        showTab(binding.bottomNav.selectedItemId)
    }

    override fun onResume() {
        super.onResume()
        vm.refreshHome()
        if (prefs.consumeWifiTokenResetNotice()) {
            Toast.makeText(this, R.string.wifi_token_reset_notice, Toast.LENGTH_LONG).show()
        }
        // The user may have allowed SMS in Settings while the app was in the background.
        sms.startService()
        if (sms.granted) updates.onResume() // not on top of setup
    }

    override fun onDestroy() {
        updates.onDestroy()
        super.onDestroy()
    }
}
