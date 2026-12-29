package com.pesacast.android.ui

import android.annotation.SuppressLint
import android.bluetooth.BluetoothAdapter
import android.bluetooth.BluetoothManager
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Typeface
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.os.Build
import android.os.Bundle
import android.widget.Toast
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import androidx.core.view.isVisible
import com.google.android.material.dialog.MaterialAlertDialogBuilder
import com.pesacast.android.R
import com.pesacast.android.databinding.ActivityAddComputerBinding
import com.pesacast.android.payments.ComputerKind
import com.pesacast.android.payments.ComputerStatus
import com.pesacast.android.transport.TransportManager
import com.pesacast.android.transport.TransportState
import com.pesacast.android.util.PermissionPlan
import com.pesacast.android.util.PreferencesManager
import java.net.Inet4Address

/** How to connect the desktop app: over WiFi with the pairing token, or over Bluetooth. */
class AddComputerActivity : AppCompatActivity() {

    private lateinit var binding: ActivityAddComputerBinding
    private lateinit var home: HomeWatcher
    private val transport by lazy { TransportManager.getInstance(this) }
    private val prefs by lazy { PreferencesManager(this) }

    /** Why the last attempt to use Bluetooth did not work. */
    private var bluetoothProblem: Int? = null

    private val requestBluetooth = registerForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) {
        if (bluetoothAllowed()) useBluetooth() else showBluetoothProblem(R.string.add_computer_bluetooth_denied)
    }

    private val turnOnBluetooth = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        if (adapter?.isEnabled == true) useBluetooth() else showBluetoothProblem(R.string.add_computer_bluetooth_off)
    }

    private val adapter: BluetoothAdapter? get() = getSystemService(BluetoothManager::class.java)?.adapter

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        binding = ActivityAddComputerBinding.inflate(layoutInflater)
        setContentView(binding.root)
        binding.root.padForSystemBars()
        binding.tokenButtons.stackIfLargeText()
        binding.btnBack.setOnClickListener { finish() }
        binding.btnCopy.setOnClickListener { prefs.wifiToken?.let { copyPrivately(getString(R.string.app_name), it) } }
        binding.btnShare.setOnClickListener { sharePairingInfo() }
        binding.btnNewToken.setOnClickListener { confirmNewToken() }
        binding.btnBluetooth.setOnClickListener { useBluetooth() }
        home = HomeWatcher(this) { show(it.computer) }
    }

    override fun onResume() {
        super.onResume()
        home.refresh()
    }

    private fun show(computer: ComputerStatus) {
        binding.connected.isVisible = when (computer.kind) {
            ComputerKind.ConnectedWifi, ComputerKind.ConnectedBluetooth, ComputerKind.ConnectedBoth -> true
            else -> false
        }
        showWifi()
        showBluetooth()
    }

    // MARK: - WiFi

    private fun showWifi() {
        val on = prefs.wifiEnabled && prefs.mirroringEnabled
        binding.switchWifi.bind(on) {
            transport.setWifiEnabled(it)
            home.refresh()
        }
        // Easier to type by hand. Set here because the app's own font, once downloaded, replaces the layout's.
        if (binding.token.typeface != Typeface.MONOSPACE) binding.token.typeface = Typeface.MONOSPACE
        val address = wifiAddress()
        binding.wifiProblem.showText(
            when {
                !on -> null
                transport.wifi.error.value != null -> getString(R.string.computer_wifi_failed)
                address == null -> getString(R.string.add_computer_no_wifi)
                else -> null
            },
        )
        binding.wifiSteps.isVisible = on
        if (binding.token.text.toString() != prefs.wifiToken.orEmpty()) binding.token.text = prefs.wifiToken
        binding.address.showText(address?.let { getString(R.string.add_computer_address, it, prefs.wifiPort) })
    }

    /** The address on WiFi itself, not on a VPN or mobile data, which a computer could not reach. */
    private fun wifiAddress(): String? {
        val connectivity = getSystemService(ConnectivityManager::class.java) ?: return null
        val network = connectivity.activeNetwork ?: return null
        if (connectivity.getNetworkCapabilities(network)?.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) != true) return null
        return connectivity.getLinkProperties(network)?.linkAddresses
            ?.map { it.address }
            ?.firstOrNull { it is Inet4Address && !it.isLoopbackAddress }
            ?.hostAddress
    }

    private fun sharePairingInfo() {
        val token = prefs.wifiToken ?: return
        val text = getString(R.string.pairing_info, wifiAddress().orEmpty(), prefs.wifiPort, token)
        startActivity(Intent.createChooser(Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, text), null))
    }

    private fun confirmNewToken() {
        MaterialAlertDialogBuilder(this)
            .setTitle(R.string.add_computer_new_token_title)
            .setMessage(R.string.add_computer_new_token_body)
            .setNegativeButton(R.string.cancel, null)
            .setPositiveButton(R.string.add_computer_new_token_action) { _, _ ->
                transport.renewPairingToken()
                Toast.makeText(this, R.string.toast_token_replaced, Toast.LENGTH_LONG).show()
                home.refresh()
            }
            .show()
    }

    // MARK: - Bluetooth

    private fun bluetoothAllowed() = PermissionPlan.bluetoothPermissions(Build.VERSION.SDK_INT)
        .all { ContextCompat.checkSelfPermission(this, it) == PackageManager.PERMISSION_GRANTED }

    @SuppressLint("MissingPermission") // checked first by bluetoothAllowed()
    private fun useBluetooth() {
        bluetoothProblem = null
        val adapter = adapter
        when {
            adapter == null -> showBluetoothProblem(R.string.add_computer_bluetooth_missing)
            !bluetoothAllowed() ->
                requestBluetooth.launch(PermissionPlan.bluetoothPermissions(Build.VERSION.SDK_INT).toTypedArray())
            !adapter.isEnabled -> turnOnBluetooth.launch(Intent(BluetoothAdapter.ACTION_REQUEST_ENABLE))
            else -> {
                transport.setComputersEnabled(true)
                if (transport.ble.state.value is TransportState.Disconnected) bluetoothProblem = R.string.add_computer_bluetooth_missing
                home.refresh()
            }
        }
    }

    private fun showBluetoothProblem(message: Int) {
        bluetoothProblem = message
        showBluetooth()
    }

    private fun showBluetooth() {
        val state = transport.ble.state.value
        val usable = adapter?.isEnabled == true && bluetoothAllowed()
        val waiting = usable && state is TransportState.Connecting
        val connected = state is TransportState.Connected
        val message = when {
            connected -> R.string.add_computer_bluetooth_connected
            waiting -> R.string.add_computer_bluetooth_waiting
            else -> bluetoothProblem
        }
        binding.bluetoothState.showText(message?.let(::getString))
        val ink = if (connected) R.color.brand else if (waiting) R.color.text_muted else R.color.problem
        binding.bluetoothState.setTextColor(ContextCompat.getColor(this, ink))
        binding.btnBluetooth.isVisible = !waiting && !connected
    }
}
