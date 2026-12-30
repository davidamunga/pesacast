package com.pesacast.android.updates

import com.pesacast.android.webhook.FakePreferences
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException

class UpdateCheckTest {
    private val files = "https://github.com/davidamunga/pesacast/releases/download"
    private val hour = 60L * 60 * 1000
    private val prefs = FakePreferences()
    private var now = 1_800_000_000_000L
    private var answer: () -> String = { list(release("0.12.0")) }

    private fun check(installed: String = "0.11.0") = UpdateCheck(prefs, Version.parse(installed), { answer() }, { now })

    private fun release(
        version: String,
        tag: String = "pesacast@$version",
        url: String? = "$files/$tag/pesacast-$version.apk",
        draft: Boolean = false,
        prerelease: Boolean = false,
    ): String {
        val assets = listOfNotNull("$files/$tag/latest.json", url).joinToString(",") { """{"browser_download_url":"$it"}""" }
        return """{"tag_name":"$tag","draft":$draft,"prerelease":$prerelease,"assets":[$assets]}"""
    }

    private fun list(vararg releases: String) = releases.joinToString(",", "[", "]")

    @Test
    fun `the newest release is found by number, not by order`() {
        val r = Release.newest(list(release("0.9.0"), release("0.12.0"), release("0.10.1")))
        assertEquals("0.12.0", r?.version.toString())
        assertEquals("$files/pesacast@0.12.0/pesacast-0.12.0.apk", r?.url)
    }

    @Test
    fun `releases of the server, drafts and releases whose file is not there yet are passed over`() {
        val r = Release.newest(
            list(
                release("3.0.0", tag = "pesacast-server@3.0.0"),
                release("0.15.0", draft = true),
                release("0.14.0", prerelease = true),
                release("0.13.0", url = null),
                release("0.12.0"),
            ),
        )
        assertEquals("0.12.0", r?.version.toString())
    }

    @Test
    fun `a file anywhere else is never offered`() {
        assertTrue("as GitHub writes it", Release.isOurs("$files/pesacast%400.11.0/pesacast-0.11.0.apk"))
        for (url in listOf(
            "http://github.com/davidamunga/pesacast/releases/download/a.apk",
            "https://github.com/someone/pesacast/releases/download/a.apk",
            "https://github.com.evil.example/davidamunga/pesacast/releases/download/a.apk",
            "$files/../../../../someone/else/a.apk",
            "$files/pesacast@0.12.0/a.exe",
        )) {
            assertFalse(url, Release.isOurs(url))
            assertNull(Release.newest(list(release("0.12.0", url = url))))
        }
    }

    @Test
    fun `a newer version is offered, the same or an older one is not`() {
        check().look()
        assertEquals("0.12.0", check().toOffer?.version.toString())
        assertNull(check("0.12.0").newer)
        assertNull("a version of one's own that is ahead", check("0.13.0").newer)
    }

    @Test
    fun `not now is quiet for a week, but the version can still be found`() {
        check().look()
        check().notNow(check().newer!!)
        assertNull(check().toOffer)
        assertEquals("0.12.0", check().newer?.version.toString())
        now += 7 * 24 * hour
        assertEquals("0.12.0", check().toOffer?.version.toString())
    }

    @Test
    fun `not now is only about that version`() {
        check().look()
        check().notNow(check().newer!!)
        answer = { list(release("0.12.1")) }
        check().look()
        assertEquals("0.12.1", check().toOffer?.version.toString())
    }

    @Test
    fun `github is asked once a day, and an hour after a failure`() {
        assertTrue(check().due())
        check().look()
        now += 23 * hour
        assertFalse(check().due())
        now += hour
        assertTrue(check().due())

        answer = { throw IOException("offline") }
        check().look()
        assertTrue(check().failed)
        assertEquals("what was known stays known", "0.12.0", check().newer?.version.toString())
        assertFalse(check().due())
        now += hour
        assertTrue(check().due())
        now -= 300 * hour
        assertTrue("a clock that was wrong does not stop it", check().due())
    }

    @Test
    fun `an answer that makes no sense is a failure, not a crash`() {
        for (text in listOf("", "<html>", "{}", "[1]", """[{"tag_name":null}]""", "[]")) {
            answer = { text }
            check().look()
            assertTrue(text, check().failed)
            assertNull(check().newer)
        }
    }

    @Test
    fun `turned off, it neither looks nor offers by itself`() {
        check().look()
        check().on = false
        now += 48 * hour
        assertFalse(check().due())
        assertNull(check().toOffer)
        assertEquals("0.12.0", check().newer?.version.toString())
    }
}
