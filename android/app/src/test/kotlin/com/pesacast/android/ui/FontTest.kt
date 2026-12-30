package com.pesacast.android.ui

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class FontTest {
    /**
     * Google Play services downloads our font. On a phone that has not been online yet, getFont throws
     * and closes the app. A font set in a layout or style falls back to the phone's own.
     */
    @Test
    fun `no code asks for a font directly`() {
        val source = listOf("src/main/kotlin", "app/src/main/kotlin").map(::File).first { it.exists() }
        val files = source.walkTopDown().filter { it.extension == "kt" }.toList()
        assertTrue(files.isNotEmpty())
        val asking = files.filter { file -> Regex("""\bgetFont\(|\bR\.font\.""").containsMatchIn(file.readText()) }
        assertEquals(emptyList<String>(), asking.map { it.name })
    }
}
