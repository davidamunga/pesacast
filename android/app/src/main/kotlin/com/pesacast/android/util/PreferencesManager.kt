package com.pesacast.android.util

import android.content.Context
import android.content.SharedPreferences
import androidx.core.content.edit
import com.pesacast.android.payments.SmsAccessLog
import com.pesacast.android.ui.Look
import com.pesacast.android.webhook.KeystoreSecretCipher
import com.pesacast.android.webhook.SecretCipher

class PreferencesManager(
    context: Context,
    cipher: SecretCipher = KeystoreSecretCipher(),
) {

    private val prefs: SharedPreferences =
        context.getSharedPreferences("pesacast_prefs", Context.MODE_PRIVATE)

    // The WiFi pairing token is the key to the encrypted channel, so it is stored encrypted. Older
    // versions kept it in plain text under "wifi_token"; MigratingSecret upgrades it on first read.
    private val wifiTokenKeeper = WifiTokenKeeper(
        secret = MigratingSecret(
            cipher = cipher,
            get = { key -> prefs.getString(key, null) },
            put = { key, value -> prefs.edit { if (value == null) remove(key) else putString(key, value) } },
            encryptedKey = KEY_WIFI_TOKEN_ENC,
            legacyPlaintextKey = KEY_WIFI_TOKEN,
        ),
        getFlag = { prefs.getBoolean(KEY_WIFI_TOKEN_RESET, false) },
        setFlag = { prefs.edit { putBoolean(KEY_WIFI_TOKEN_RESET, it) } },
    )

    var mirroringEnabled: Boolean
        get() = prefs.getBoolean(KEY_MIRRORING, true)
        set(value) = prefs.edit { putBoolean(KEY_MIRRORING, value) }

    // Setup checklist (ADR-0015)
    /** The user said they changed their phone maker's autostart / background setting. */
    var setupOemAcknowledged: Boolean
        get() = prefs.getBoolean(KEY_SETUP_OEM_ACK, false)
        set(value) = prefs.edit { putBoolean(KEY_SETUP_OEM_ACK, value) }

    /** Result of the last end-to-end test: true passed, false failed, null never run. */
    var setupLastTestPassed: Boolean?
        get() = if (prefs.contains(KEY_SETUP_TEST)) prefs.getBoolean(KEY_SETUP_TEST, false) else null
        set(value) = prefs.edit { if (value == null) remove(KEY_SETUP_TEST) else putBoolean(KEY_SETUP_TEST, value) }

    var setupLastTestAt: Long
        get() = prefs.getLong(KEY_SETUP_TEST_AT, 0L)
        set(value) = prefs.edit { putLong(KEY_SETUP_TEST_AT, value) }

    /** Setup opens by itself once, on the first launch. */
    var setupOpened: Boolean
        get() = prefs.getBoolean(KEY_SETUP_OPENED, false)
        set(value) = prefs.edit { putBoolean(KEY_SETUP_OPENED, value) }

    /** The user chose to see payments on this phone without sending them anywhere. */
    var phoneOnly: Boolean
        get() = prefs.getBoolean(KEY_PHONE_ONLY, false)
        set(value) = prefs.edit { putBoolean(KEY_PHONE_ONLY, value) }

    /** Off by default: the phone's Messages app usually makes a sound already. */
    var paymentSound: Boolean
        get() = prefs.getBoolean(KEY_SOUND, false)
        set(value) = prefs.edit { putBoolean(KEY_SOUND, value) }

    /** What the user calls their till, since its messages do not say. Only shown on this phone. */
    var tillName: String?
        get() = prefs.getString(KEY_TILL_NAME, null)
        set(value) = prefs.edit { putString(KEY_TILL_NAME, value?.trim()?.ifEmpty { null }) }

    var look: Look
        get() = Look.of(prefs.getString(KEY_LOOK, null))
        set(value) = prefs.edit { putString(KEY_LOOK, value.id) }

    // Payments (ADR-0016)
    /** When a desktop was last connected; a desktop unused for a while is not reported as missing. */
    var desktopLastConnectedAt: Long
        get() = prefs.getLong(KEY_DESKTOP_LAST, 0L)
        set(value) = prefs.edit { putLong(KEY_DESKTOP_LAST, value) }

    val smsAccess = SmsAccessLog(
        get = { key -> if (prefs.contains(key)) prefs.getLong(key, 0L) else null },
        put = { key, value -> prefs.edit { if (value == null) remove(key) else putLong(key, value) } },
    )

    // WiFi transport
    var wifiEnabled: Boolean
        get() = prefs.getBoolean(KEY_WIFI_ENABLED, false)
        set(value) = prefs.edit { putBoolean(KEY_WIFI_ENABLED, value) }

    var wifiToken: String?
        get() = wifiTokenKeeper.current()
        set(value) = wifiTokenKeeper.write(value)

    /** The stored token, or a fresh one. Notes a reset if the stored token could not be read. */
    fun wifiTokenOrRegenerate(generate: () -> String): String = wifiTokenKeeper.tokenOrRegenerate(generate)

    /** True once if the WiFi token was replaced because Android reset secure storage. */
    fun consumeWifiTokenResetNotice(): Boolean = wifiTokenKeeper.consumeResetNotice()

    var wifiPort: Int
        get() = prefs.getInt(KEY_WIFI_PORT, 7877)
        set(value) = prefs.edit { putInt(KEY_WIFI_PORT, value) }

    // Legacy (unused — kept to avoid clearing existing installs' prefs)
    @Deprecated("Unused — Classic Bluetooth was removed")
    var macDeviceAddress: String?
        get() = prefs.getString(KEY_MAC_ADDRESS, null)
        set(value) = prefs.edit { putString(KEY_MAC_ADDRESS, value) }

    @Deprecated("Unused — Classic Bluetooth was removed")
    var macDeviceName: String?
        get() = prefs.getString(KEY_MAC_NAME, null)
        set(value) = prefs.edit { putString(KEY_MAC_NAME, value) }

    companion object {
        private const val KEY_MIRRORING    = "mirroring_enabled"
        private const val KEY_WIFI_ENABLED = "wifi_enabled"
        private const val KEY_WIFI_TOKEN   = "wifi_token"          // legacy plaintext, migrated away
        private const val KEY_WIFI_TOKEN_ENC = "wifi_token_enc"
        private const val KEY_SETUP_OEM_ACK = "setup_oem_ack"
        private const val KEY_SETUP_TEST = "setup_last_test_passed"
        private const val KEY_SETUP_TEST_AT = "setup_last_test_at"
        private const val KEY_SETUP_OPENED = "setup_opened"
        private const val KEY_PHONE_ONLY = "phone_only"
        private const val KEY_SOUND = "payment_sound"
        private const val KEY_TILL_NAME = "till_name"
        private const val KEY_LOOK = "look"
        private const val KEY_WIFI_TOKEN_RESET = "wifi_token_reset_notice"
        private const val KEY_DESKTOP_LAST = "desktop_last_connected"
        private const val KEY_WIFI_PORT    = "wifi_port"

        // Legacy keys — not removed to avoid data loss on upgrade
        private const val KEY_MAC_ADDRESS  = "mac_device_address"
        private const val KEY_MAC_NAME     = "mac_device_name"
    }
}
