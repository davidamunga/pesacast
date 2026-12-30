package com.pesacast.android.updates

import com.google.gson.JsonElement
import com.google.gson.JsonParser

/** A version like 0.11.0. Anything else is not one of our releases. */
data class Version(val major: Int, val minor: Int, val patch: Int) : Comparable<Version> {
    override fun compareTo(other: Version) =
        compareValuesBy(this, other, Version::major, Version::minor, Version::patch)

    override fun toString() = "$major.$minor.$patch"

    companion object {
        private val PLAIN = Regex("""(\d{1,6})\.(\d{1,6})\.(\d{1,6})""")

        fun parse(text: String?): Version? {
            val (a, b, c) = PLAIN.matchEntire(text.orEmpty())?.destructured ?: return null
            return Version(a.toInt(), b.toInt(), c.toInt())
        }
    }
}

/** A published version of the Android app, and where its file is. */
data class Release(val version: Version, val url: String) {
    companion object {
        /** The server has releases in the same place, under another name. */
        private const val TAG = "pesacast@"
        private const val FILES = "https://github.com/davidamunga/pesacast/releases/download/"

        /** Only a file in our own releases is ever offered (ADR-0035). */
        fun isOurs(url: String): Boolean =
            url.startsWith(FILES) && url.endsWith(".apk") && ".." !in url && url.all { it.code in 0x21..0x7E }

        /**
         * The newest release with an Android file in GitHub's [json] list of releases, or null if it
         * has none. A release is there some minutes before its files are. Throws if this is no list.
         */
        fun newest(json: String): Release? = JsonParser.parseString(json).asJsonArray.mapNotNull(::read).maxByOrNull { it.version }

        private fun read(element: JsonElement): Release? {
            val release = element.asJsonObject
            if (release["draft"]?.asBoolean == true || release["prerelease"]?.asBoolean == true) return null
            val tag = release["tag_name"]?.asString.orEmpty()
            if (!tag.startsWith(TAG)) return null
            val version = Version.parse(tag.removePrefix(TAG)) ?: return null
            val url = release["assets"]?.asJsonArray.orEmpty()
                .mapNotNull { it.asJsonObject["browser_download_url"]?.asString }
                .firstOrNull(::isOurs) ?: return null
            return Release(version, url)
        }

        private fun Iterable<JsonElement>?.orEmpty(): Iterable<JsonElement> = this ?: emptyList()
    }
}
