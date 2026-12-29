package com.pesacast.android.payments

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class SmsAccessLogTest {
    private val values = mutableMapOf<String, Long>()
    private val log = SmsAccessLog(values::get) { k, v -> if (v == null) values.remove(k) else values[k] = v }

    @Test
    fun `never having had access is not a gap`() {
        log.note(false, 100)
        assertNull(log.gap())
        assertNull(log.lastWorkingAt)
        log.note(true, 200)
        assertNull(log.gap())
    }

    @Test
    fun `a gap starts when access was last seen and ends when it returns`() {
        log.note(true, 100)
        log.note(true, 150)
        log.note(false, 300)
        log.note(false, 400)
        assertEquals(SmsAccessLog.Gap(150, null), log.gap())
        log.note(true, 500)
        assertEquals(SmsAccessLog.Gap(150, 500), log.gap())
        log.note(true, 600)
        assertEquals("the finished gap is remembered", SmsAccessLog.Gap(150, 500), log.gap())
    }
}
