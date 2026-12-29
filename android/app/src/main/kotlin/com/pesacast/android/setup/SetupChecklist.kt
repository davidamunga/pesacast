package com.pesacast.android.setup

/** What the setup screen needs to know about the phone. Implemented on Android and faked in tests. */
interface DeviceState {
    val sdkInt: Int
    val manufacturer: String
    val smsGranted: Boolean
    val notificationsGranted: Boolean
    val ignoringBatteryOptimizations: Boolean
    val serverOn: Boolean
    /** A computer has connected before, or WiFi was switched on for one. */
    val computerSetUp: Boolean
    /** The user chose to see payments on this phone only. */
    val phoneOnly: Boolean
    /** The user said they changed the brand-specific autostart setting. */
    val oemStepAcknowledged: Boolean
    /** True if the last end-to-end test passed, false if it failed, null if never run. */
    val lastTestPassed: Boolean?
}

/** The steps in the order a person should do them. */
enum class StepId { Sms, Notifications, Battery, OemBackground, Destination, Test }

data class SetupStep(val id: StepId, val done: Boolean)

enum class OemFamily { Transsion, Xiaomi, Oppo, Vivo, Samsung, Huawei }

object SetupChecklist {

    /** Steps that do not apply to this phone are left out. */
    fun evaluate(s: DeviceState): List<SetupStep> = buildList {
        add(SetupStep(StepId.Sms, s.smsGranted))
        if (s.sdkInt >= 33) add(SetupStep(StepId.Notifications, s.notificationsGranted))
        add(SetupStep(StepId.Battery, s.ignoringBatteryOptimizations))
        // Android has no way to read this setting, so the user confirms it.
        if (oemFamily(s.manufacturer) != null) add(SetupStep(StepId.OemBackground, s.oemStepAcknowledged))
        val sendsSomewhere = s.serverOn || s.computerSetUp
        add(SetupStep(StepId.Destination, sendsSomewhere || s.phoneOnly))
        // With nowhere to send to, there is nothing to test.
        if (sendsSomewhere || !s.phoneOnly) add(SetupStep(StepId.Test, s.lastTestPassed == true))
    }

    /**
     * The step to show open: the one the user [picked], or the first that is neither done nor put
     * off for [later]. Null when nothing is left.
     */
    fun current(steps: List<SetupStep>, later: Set<StepId> = emptySet(), picked: StepId? = null): StepId? {
        val open = steps.filter { !it.done }.map { it.id }
        return picked?.takeIf { it in open } ?: open.firstOrNull { it !in later }
    }

    /** Only reliability suffers without these, so they can wait. */
    fun canWait(id: StepId): Boolean = id != StepId.Sms && id != StepId.Destination

    /**
     * Android 13 and newer can block SMS access for apps installed outside a store until the user
     * allows "restricted settings" in App info.
     */
    fun smsMayBeBlocked(s: DeviceState): Boolean = !s.smsGranted && s.sdkInt >= 33

    /** Which phone makers are known for killing background apps, matched on `Build.MANUFACTURER`. */
    fun oemFamily(manufacturer: String): OemFamily? {
        val m = manufacturer.lowercase()
        return when {
            listOf("tecno", "infinix", "itel", "transsion").any(m::contains) -> OemFamily.Transsion
            listOf("xiaomi", "redmi", "poco").any(m::contains) -> OemFamily.Xiaomi
            listOf("oppo", "realme", "oneplus").any(m::contains) -> OemFamily.Oppo
            listOf("vivo", "iqoo").any(m::contains) -> OemFamily.Vivo
            "samsung" in m -> OemFamily.Samsung
            listOf("huawei", "honor").any(m::contains) -> OemFamily.Huawei
            else -> null
        }
    }
}
