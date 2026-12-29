package com.pesacast.android.payments

/**
 * Remembers when PesaCast last had SMS access, so the app can say which part of a day may be
 * missing. Android does not announce that the permission was removed, so the start of a gap is the
 * last time access was seen working, not the exact moment it was lost.
 */
class SmsAccessLog(private val get: (String) -> Long?, private val put: (String, Long?) -> Unit) {

    data class Gap(val from: Long, val to: Long?)

    /** The last time SMS access was seen working, or null if it was never granted. */
    val lastWorkingAt: Long? get() = get(LAST_OK)

    @Synchronized
    fun note(granted: Boolean, now: Long) {
        val last = get(LAST_OK)
        if (granted) {
            if (get(LOST) != null && last != null) {
                put(GAP_FROM, last)
                put(GAP_TO, now)
            }
            put(LOST, null)
            put(LAST_OK, now)
        } else if (last != null && get(LOST) == null) {
            put(LOST, now)
        }
    }

    /** The current gap (no end yet) or the most recent finished one. */
    fun gap(): Gap? {
        val last = get(LAST_OK)
        if (get(LOST) != null && last != null) return Gap(last, null)
        val from = get(GAP_FROM) ?: return null
        return Gap(from, get(GAP_TO))
    }

    private companion object {
        const val LAST_OK = "sms_last_ok"
        const val LOST = "sms_lost"
        const val GAP_FROM = "sms_gap_from"
        const val GAP_TO = "sms_gap_to"
    }
}
