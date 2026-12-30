package com.pesacast.android.setup

import com.pesacast.android.webhook.TestResult
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private data class FakeState(
    override val sdkInt: Int = 34,
    override val manufacturer: String = "Google",
    override val smsGranted: Boolean = true,
    override val notificationsGranted: Boolean = true,
    override val ignoringBatteryOptimizations: Boolean = true,
    override val serverOn: Boolean = true,
    override val computerSetUp: Boolean = false,
    override val phoneOnly: Boolean = false,
    override val oemStepAcknowledged: Boolean = false,
    override val lastTestPassed: Boolean? = true,
) : DeviceState

private val NEW_PHONE = FakeState(
    smsGranted = false, notificationsGranted = false, ignoringBatteryOptimizations = false, serverOn = false, lastTestPassed = null,
)

class SetupChecklistTest {

    private fun ids(state: DeviceState) = SetupChecklist.evaluate(state).map { it.id }
    private fun done(state: DeviceState, id: StepId) = SetupChecklist.evaluate(state).single { it.id == id }.done
    private fun current(state: DeviceState, later: Set<StepId> = emptySet(), picked: StepId? = null) =
        SetupChecklist.current(SetupChecklist.evaluate(state), later, picked)

    @Test
    fun `a fully set up phone has nothing left to do`() {
        assertTrue(SetupChecklist.evaluate(FakeState()).all { it.done })
        assertNull(current(FakeState()))
    }

    @Test
    fun `steps come in the order a person should do them`() {
        assertEquals(listOf(StepId.Sms, StepId.Notifications, StepId.Battery, StepId.Destination, StepId.Test), ids(NEW_PHONE))
        assertEquals(StepId.entries, ids(NEW_PHONE.copy(manufacturer = "Infinix")))
        assertTrue(SetupChecklist.evaluate(NEW_PHONE).none { it.done })
    }

    @Test
    fun `one step is open at a time, starting with sms`() {
        assertEquals(StepId.Sms, current(NEW_PHONE))
        assertEquals(StepId.Notifications, current(NEW_PHONE.copy(smsGranted = true)))
    }

    @Test
    fun `a step put off for later is passed over, but can be picked again`() {
        val state = FakeState(ignoringBatteryOptimizations = false, lastTestPassed = null)
        val later = setOf(StepId.Battery)
        assertEquals(StepId.Test, current(state, later))
        assertEquals(StepId.Battery, current(state, later, picked = StepId.Battery))
        assertNull("nothing is open once the rest is put off", current(state, later + StepId.Test))
    }

    @Test
    fun `a picked step gives way to the next one when it is done`() {
        val state = FakeState(lastTestPassed = null)
        assertEquals(StepId.Test, current(state, picked = StepId.Battery))
    }

    @Test
    fun `sms and a destination cannot be put off`() {
        assertEquals(setOf(StepId.Sms, StepId.Destination), StepId.entries.filterNot(SetupChecklist::canWait).toSet())
    }

    @Test
    fun `the way around blocked sms access is offered only on android 13 and up while sms is missing`() {
        assertTrue(SetupChecklist.smsMayBeBlocked(FakeState(smsGranted = false, sdkInt = 33)))
        assertFalse(SetupChecklist.smsMayBeBlocked(FakeState(smsGranted = true, sdkInt = 34)))
        assertFalse(SetupChecklist.smsMayBeBlocked(FakeState(smsGranted = false, sdkInt = 30)))
    }

    @Test
    fun `the notification step exists only on android 13 and up`() {
        assertFalse(StepId.Notifications in ids(FakeState(sdkInt = 31)))
        assertFalse(done(FakeState(notificationsGranted = false), StepId.Notifications))
    }

    @Test
    fun `a server, a computer, or choosing this phone only settles where payments go`() {
        val none = FakeState(serverOn = false)
        assertFalse(done(none, StepId.Destination))
        for (state in listOf(none.copy(serverOn = true), none.copy(computerSetUp = true), none.copy(phoneOnly = true))) {
            assertTrue(done(state, StepId.Destination))
        }
    }

    @Test
    fun `there is no test when payments stay on this phone`() {
        assertFalse(StepId.Test in ids(FakeState(serverOn = false, phoneOnly = true)))
        assertTrue("a server added later can be tested", StepId.Test in ids(FakeState(serverOn = true, phoneOnly = true)))
    }

    @Test
    fun `the test is done only once it has passed`() {
        assertFalse(done(FakeState(lastTestPassed = null), StepId.Test))
        assertFalse(done(FakeState(lastTestPassed = false), StepId.Test))
        assertTrue(done(FakeState(lastTestPassed = true), StepId.Test))
    }

    @Test
    fun `the brand specific step appears for known makers and is confirmed by the user`() {
        assertFalse(StepId.OemBackground in ids(FakeState(manufacturer = "Google")))
        assertFalse(done(FakeState(manufacturer = "TECNO"), StepId.OemBackground))
        assertTrue(done(FakeState(manufacturer = "TECNO", oemStepAcknowledged = true), StepId.OemBackground))
    }

    @Test
    fun `makers are recognised from the build manufacturer string`() {
        assertEquals(OemFamily.Transsion, SetupChecklist.oemFamily("TECNO"))
        assertEquals(OemFamily.Transsion, SetupChecklist.oemFamily("Infinix"))
        assertEquals(OemFamily.Transsion, SetupChecklist.oemFamily("itel"))
        assertEquals(OemFamily.Transsion, SetupChecklist.oemFamily("Transsion Holdings"))
        assertEquals(OemFamily.Xiaomi, SetupChecklist.oemFamily("Xiaomi"))
        assertEquals(OemFamily.Oppo, SetupChecklist.oemFamily("realme"))
        assertEquals(OemFamily.Vivo, SetupChecklist.oemFamily("vivo"))
        assertEquals(OemFamily.Samsung, SetupChecklist.oemFamily("samsung"))
        assertEquals(OemFamily.Huawei, SetupChecklist.oemFamily("HONOR"))
        assertNull(SetupChecklist.oemFamily("Google"))
        assertNull(SetupChecklist.oemFamily("HMD Global"))
        assertNull(SetupChecklist.oemFamily(""))
    }
}

class TestReportTest {
    private val ok = ServerTest("Books", TestResult.Success(200))
    private val failed = ServerTest("Till", TestResult.Failure("The server answered HTTP 500"))

    @Test
    fun `one working destination passes, even if a computer is away`() {
        assertTrue(TestReport(listOf(ok), desktops = 0, desktopExpected = false).passed)
        assertTrue(TestReport(listOf(ok), desktops = 0, desktopExpected = true).passed)
        assertTrue(TestReport(emptyList(), desktops = 2, desktopExpected = true).passed)
    }

    @Test
    fun `a failing server fails the test even if a computer and another server worked`() {
        assertFalse(TestReport(listOf(ok, failed), desktops = 1, desktopExpected = true).passed)
    }

    @Test
    fun `a computer that is away did not get anything, so that is not a pass`() {
        val r = TestReport(emptyList(), desktops = 0, desktopExpected = true)
        assertFalse(r.passed)
        assertFalse(r.nothingToTest)
    }

    @Test
    fun `with no destination there is nothing to test`() {
        val r = TestReport(emptyList(), desktops = 0, desktopExpected = false)
        assertTrue(r.nothingToTest)
        assertFalse(r.passed)
    }
}
