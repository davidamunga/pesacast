package com.pesacast.android.setup

import com.google.gson.JsonObject
import com.google.gson.JsonParser
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class ConnectLinkTest {

    /** Shared with the tests of the website, which has a page for the same links. */
    private val cases: JsonObject by lazy {
        val file = generateSequence(File("").absoluteFile) { it.parentFile }
            .map { File(it, "docs/setup-link-cases.json") }.first { it.exists() }
        JsonParser.parseString(file.readText()).asJsonObject
    }

    private fun text(case: JsonObject) = cases["page"].asString + case["after"].asString

    @Test
    fun `reads the links that must work`() {
        val all = cases["works"].asJsonArray.map { it.asJsonObject }
        assertTrue(all.isNotEmpty())
        for (case in all) {
            val link = ConnectLink.parse(text(case))
            assertNotNull(case.toString(), link)
            assertEquals(case["host"].asString, link!!.host)
            assertEquals(case["to"].asString, link.to)
            assertEquals(case["host"].asString.startsWith("xn--"), link.isPunycode)
        }
    }

    @Test
    fun `refuses the others`() {
        val all = cases["refused"].asJsonArray.map { it.asJsonObject }
        assertTrue(all.size > 20)
        for (case in all) assertNull(case["why"].asString, ConnectLink.parse(text(case)))
        assertNull(ConnectLink.parse(null))
    }

    @Test
    fun `refuses what is too long, and broken escapes`() {
        val code = "K7QF2M9DX4TRB8WN3HPC"
        fun link(to: String, code: String) = ConnectLink.parse("https://pesacast.com/connect#to=$to&code=$code")
        assertNotNull(link("https://a.example/c", "x".repeat(200)))
        assertNull(link("https://a.example/c", "x".repeat(201)))
        assertNull(link("https://a.example/" + "x".repeat(500), code))
        assertNull(link("https://a.example/%zz", code))
    }

    @Test
    fun `another app cannot use another address for this screen`() {
        val rest = "#to=https://shop.example.com/c&code=K7QF2M9DX4TRB8WN3HPC"
        for (page in listOf("http://pesacast.com/connect", "https://pesacast.com.evil.example/connect", "https://pesacast.com/connected", "pesacast://connect")) {
            assertNull(page, ConnectLink.parse(page + rest))
        }
    }

    @Test
    fun `does not show its code when it is printed`() {
        val link = ConnectLink.parse("https://pesacast.com/connect#to=https://shop.example.com/c&code=K7QF2M9DX4TRB8WN3HPC")
        assertFalse("K7QF2M9DX4TRB8WN3HPC" in link.toString())
    }
}
