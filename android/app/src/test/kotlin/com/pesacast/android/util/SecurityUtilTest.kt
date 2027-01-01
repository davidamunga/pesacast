package com.pesacast.android.util

import android.Manifest
import com.pesacast.android.webhook.SecretCipher
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** A reversible fake: "enc:" prefix. Real encryption is Keystore-backed and needs a device. */
private class FakeCipher(var broken: Boolean = false) : SecretCipher {
    var decrypted = 0
    override fun encrypt(plain: String) = "enc:$plain"
    override fun decrypt(encoded: String): String? {
        decrypted++
        return if (broken || !encoded.startsWith("enc:")) null else encoded.removePrefix("enc:")
    }
}

class MigratingSecretTest {
    private val store = mutableMapOf<String, String>()
    private val cipher = FakeCipher()

    private fun secret() = MigratingSecret(
        cipher,
        get = { store[it] },
        put = { k, v -> if (v == null) store.remove(k) else store[k] = v },
        encryptedKey = "tok_enc",
        legacyPlaintextKey = "tok",
    )

    @Test
    fun `nothing stored reads as null`() {
        assertNull(secret().read())
    }

    @Test
    fun `a value is stored encrypted and read back`() {
        secret().write("abc123")
        assertEquals("enc:abc123", store["tok_enc"])
        assertFalse("plaintext must not be stored", store.containsValue("abc123"))
        assertEquals("abc123", secret().read())
    }

    @Test
    fun `an old plaintext value is migrated on first read and the plaintext removed`() {
        store["tok"] = "legacy-token"
        assertEquals("legacy-token", secret().read())
        assertEquals("enc:legacy-token", store["tok_enc"])
        assertFalse(store.containsKey("tok"))
        // A second read comes from the encrypted copy.
        assertEquals("legacy-token", secret().read())
    }

    @Test
    fun `writing clears a plaintext leftover`() {
        store["tok"] = "old"
        secret().write("new")
        assertFalse(store.containsKey("tok"))
        assertEquals("new", secret().read())
    }

    @Test
    fun `an undecryptable value reads as null and never falls back to plaintext`() {
        secret().write("abc123")
        store["tok"] = "stale-plaintext"
        cipher.broken = true
        assertNull(secret().read())
    }

    @Test
    fun `null or blank clears the secret`() {
        secret().write("abc")
        secret().write(null)
        assertNull(secret().read())
        secret().write("abc")
        secret().write("  ")
        assertNull(secret().read())
        assertTrue(store.isEmpty())
    }
}

class UnreadableSecretTest {
    private val store = mutableMapOf<String, String>()
    private val cipher = FakeCipher()

    private fun secret() = MigratingSecret(
        cipher,
        get = { store[it] },
        put = { k, v -> if (v == null) store.remove(k) else store[k] = v },
        encryptedKey = "tok_enc",
    )

    @Test
    fun `works without a legacy key`() {
        secret().write("abc")
        assertEquals("abc", secret().read())
        assertFalse(secret().hasUnreadableValue())
    }

    @Test
    fun `nothing stored is not an unreadable value`() {
        assertFalse(secret().hasUnreadableValue())
        assertNull(secret().read())
    }

    @Test
    fun `a stored value that cannot be decrypted is reported, and recovers if the key comes back`() {
        secret().write("abc")
        cipher.broken = true
        assertTrue(secret().hasUnreadableValue())
        assertNull(secret().read())
        cipher.broken = false
        assertFalse(secret().hasUnreadableValue())
        assertEquals("abc", secret().read())
    }

    @Test
    fun `a value that was decrypted once is not decrypted again to see if it is readable`() {
        secret().write("abc")
        val secret = secret()
        repeat(5) { assertFalse(secret.hasUnreadableValue()) }
        assertEquals(1, cipher.decrypted)
        store["tok_enc"] = "garbage"
        assertTrue("another value is checked", secret.hasUnreadableValue())
    }

    @Test
    fun `a key lost while the app runs is noticed by the next read`() {
        secret().write("abc")
        val secret = secret()
        assertFalse(secret.hasUnreadableValue())
        cipher.broken = true
        assertNull(secret.read())
        assertTrue(secret.hasUnreadableValue())
    }

    @Test
    fun `saving a new value replaces an unreadable one`() {
        secret().write("abc")
        cipher.broken = true
        cipher.broken = false
        store["tok_enc"] = "garbage"
        assertTrue(secret().hasUnreadableValue())
        secret().write("fresh")
        assertFalse(secret().hasUnreadableValue())
        assertEquals("fresh", secret().read())
    }
}

class WifiTokenKeeperTest {
    private val store = mutableMapOf<String, String>()
    private val cipher = FakeCipher()
    private var flag = false

    private fun keeper() = WifiTokenKeeper(
        MigratingSecret(cipher, { store[it] }, { k, v -> if (v == null) store.remove(k) else store[k] = v }, "enc", "plain"),
        getFlag = { flag },
        setFlag = { flag = it },
    )

    @Test
    fun `first use generates and stores a token without a notice`() {
        assertEquals("new-1", keeper().tokenOrRegenerate { "new-1" })
        assertEquals("new-1", keeper().tokenOrRegenerate { "never-used" })
        assertFalse(keeper().consumeResetNotice())
    }

    @Test
    fun `an unreadable token is replaced and the user is told once`() {
        keeper().write("old")
        cipher.broken = true
        assertEquals("new-2", keeper().tokenOrRegenerate { "new-2" })
        cipher.broken = false
        assertEquals("new-2", keeper().current())
        assertTrue(keeper().consumeResetNotice())
        assertFalse("only once", keeper().consumeResetNotice())
    }

    @Test
    fun `a readable token is never replaced`() {
        keeper().write("keep-me")
        assertEquals("keep-me", keeper().tokenOrRegenerate { "other" })
        assertFalse(keeper().consumeResetNotice())
    }
}

class PermissionPlanTest {
    private val sms = Manifest.permission.RECEIVE_SMS
    private val btConnect = Manifest.permission.BLUETOOTH_CONNECT
    private val btAdvertise = Manifest.permission.BLUETOOTH_ADVERTISE
    private val notifications = Manifest.permission.POST_NOTIFICATIONS

    @Test
    fun `scan is never requested and bluetooth is only asked for on android 12 and up`() {
        assertEquals(listOf(btConnect, btAdvertise), PermissionPlan.bluetoothPermissions(34))
        assertEquals(listOf(btConnect, btAdvertise), PermissionPlan.bluetoothPermissions(31))
        assertTrue(PermissionPlan.bluetoothPermissions(30).isEmpty())
    }

    @Test
    fun `a phone without bluetooth never counts as having denied it`() {
        val state = PermissionPlan.evaluate(setOf(sms), 34, hasBluetooth = false)
        assertTrue(state.bluetoothGranted)
        assertTrue(state.canRunService)
    }

    @Test
    fun `sms alone is enough to run the service, so denying bluetooth does not block webhook or wifi`() {
        val state = PermissionPlan.evaluate(setOf(sms), 34)
        assertTrue(state.canRunService)
        assertFalse(state.bluetoothGranted)
        assertFalse(state.notificationsGranted)
    }

    @Test
    fun `without sms the service cannot run even if everything else is granted`() {
        val state = PermissionPlan.evaluate(setOf(btConnect, btAdvertise, notifications), 34)
        assertFalse(state.canRunService)
        assertTrue(state.bluetoothGranted)
    }

    @Test
    fun `on old android versions bluetooth and notification runtime grants are not required`() {
        val state = PermissionPlan.evaluate(setOf(sms), 28)
        assertTrue(state.bluetoothGranted)
        assertTrue(state.notificationsGranted)
    }
}
