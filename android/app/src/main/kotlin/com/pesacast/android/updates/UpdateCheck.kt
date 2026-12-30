package com.pesacast.android.updates

import android.content.Context
import android.content.SharedPreferences
import android.util.Log
import androidx.core.content.edit
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL

private const val TAG = "UpdateCheck"

/**
 * Looks on GitHub for a newer version of this app (ADR-0035). It only tells: the browser downloads
 * the file and Android installs it. The request says nothing about this phone or its version.
 */
class UpdateCheck(
    private val prefs: SharedPreferences,
    private val installed: Version?,
    private val fetch: () -> String = ::askGitHub,
    private val now: () -> Long = System::currentTimeMillis,
) {
    constructor(context: Context) : this(
        context.getSharedPreferences("pesacast_updates", Context.MODE_PRIVATE),
        Version.parse(context.packageManager.getPackageInfo(context.packageName, 0).versionName),
    )

    /** Whether to look without being asked. */
    var on: Boolean
        get() = prefs.getBoolean(KEY_ON, true)
        set(value) = prefs.edit { putBoolean(KEY_ON, value) }

    /** When GitHub was last asked, or null if never. */
    val lookedAt: Long? get() = prefs.getLong(KEY_AT, 0L).takeIf { it > 0 }

    /** Whether GitHub gave no answer the last time, so that what is known may be old. */
    val failed: Boolean get() = prefs.getBoolean(KEY_FAILED, false)

    /** The newer version that is known, if any. Nothing any more once it is installed. */
    val newer: Release?
        get() {
            val version = Version.parse(prefs.getString(KEY_VERSION, null)) ?: return null
            val url = prefs.getString(KEY_URL, null)?.takeIf(Release::isOurs) ?: return null
            return if (installed != null && version > installed) Release(version, url) else null
        }

    /** The newer version, unless the user said "not now" to it less than a week ago. */
    val toOffer: Release?
        get() = newer?.takeIf { on && !(it.version.toString() == prefs.getString(KEY_LATER, null) && within(KEY_LATER_AT, WEEK_MS)) }

    fun notNow(release: Release) = prefs.edit {
        putString(KEY_LATER, release.version.toString())
        putLong(KEY_LATER_AT, now())
    }

    /** True if it is time to look again without being asked. */
    fun due(): Boolean = on && installed != null && !within(KEY_AT, if (failed) HOUR_MS else DAY_MS)

    /** Asks GitHub and remembers the answer. Blocking. */
    fun look() {
        val found = try {
            Release.newest(fetch())
        } catch (e: IOException) {
            failure(e)
            null
        } catch (e: RuntimeException) { // not the list that was expected
            failure(e)
            null
        }
        prefs.edit {
            putLong(KEY_AT, now())
            putBoolean(KEY_FAILED, found == null)
            if (found != null) {
                putString(KEY_VERSION, found.version.toString())
                putString(KEY_URL, found.url)
            }
        }
    }

    private fun failure(e: Exception) {
        Log.w(TAG, "Could not look for a newer version: ${e.javaClass.simpleName}")
    }

    /** False for a time in the future, which only a changed clock can cause. */
    private fun within(key: String, ms: Long): Boolean = now() - prefs.getLong(key, 0L) in 0 until ms

    private companion object {
        const val KEY_ON = "on"
        const val KEY_AT = "looked_at"
        const val KEY_FAILED = "failed"
        const val KEY_VERSION = "version"
        const val KEY_URL = "url"
        const val KEY_LATER = "later_version"
        const val KEY_LATER_AT = "later_at"

        const val HOUR_MS = 60L * 60 * 1000
        const val DAY_MS = 24 * HOUR_MS
        const val WEEK_MS = 7 * DAY_MS
    }
}

private const val RELEASES = "https://api.github.com/repos/davidamunga/pesacast/releases?per_page=30"
private const val MOST_BYTES = 4 * 1024 * 1024

private fun askGitHub(): String {
    val conn = URL(RELEASES).openConnection() as HttpURLConnection
    try {
        conn.connectTimeout = 10_000
        conn.readTimeout = 10_000
        conn.setRequestProperty("Accept", "application/vnd.github+json")
        conn.setRequestProperty("User-Agent", "PesaCast-Android") // GitHub wants one. Not which version
        if (conn.responseCode != 200) throw IOException("GitHub refused")
        val body = ByteArrayOutputStream()
        conn.inputStream.use { stream ->
            val buffer = ByteArray(16 * 1024)
            while (true) {
                val n = stream.read(buffer)
                if (n < 0) break
                body.write(buffer, 0, n)
                if (body.size() > MOST_BYTES) throw IOException("The answer is too long")
            }
        }
        return body.toString("UTF-8")
    } finally {
        conn.disconnect()
    }
}
