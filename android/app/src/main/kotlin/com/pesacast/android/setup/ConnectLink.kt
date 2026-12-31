package com.pesacast.android.setup

import java.net.URLDecoder

/**
 * A setup link: `https://pesacast.com/connect#to=<https address>&code=<one-time code>` (ADR-0044).
 * Anyone can send one, so everything in it is checked before any of it is shown. The website's page
 * follows the same rules (`site/src/scripts/setup-link.ts`). Pure Kotlin, so every rule is unit tested.
 */
class ConnectLink private constructor(
    /** Where the phone changes the code for the token and secret. */
    val to: String,
    /** The host that this phone will really connect to, always in its ASCII form. */
    val host: String,
    /** True for an internationalised name (`xn--...`), which the screen flags as unusual. */
    val isPunycode: Boolean,
    val code: String,
) {
    companion object {
        private const val PAGE = "https://pesacast.com/connect"
        private const val MAX_ADDRESS = 500
        private val HOST = Regex("[a-z0-9.-]+(:[0-9]+)?") // so no IPv6 address, which nobody can recognise
        private val CODE = Regex("[A-Za-z0-9_-]{20,200}")

        /** Null if [text] is not a complete setup link. */
        fun parse(text: String?): ConnectLink? {
            if (text == null || !text.startsWith("$PAGE#")) return null
            val fields = text.substringAfter('#').split('&').groupBy({ it.substringBefore('=') }, { it.substringAfter('=', "") })
            // Said twice, a value could be shown here and used there. Others are for later versions.
            val to = fields["to"]?.singleOrNull()?.let(::decode) ?: return null
            val code = fields["code"]?.singleOrNull()?.let(::decode) ?: return null
            if (!CODE.matches(code) || to.length > MAX_ADDRESS || to.any { it.code !in 0x21..0x7E } || '#' in to) return null
            val valid = ProvisionRequest.parse(to, null, null) as? ProvisionRequest.Valid ?: return null
            val host = valid.displayHost.lowercase()
            if (!HOST.matches(host) || host.substringAfter(':', "443").toIntOrNull() !in 1..65535) return null
            return ConnectLink(to, host, valid.isPunycode, code)
        }

        private fun decode(value: String): String? = try {
            URLDecoder.decode(value, "UTF-8")
        } catch (_: IllegalArgumentException) {
            null
        }
    }
}
