package com.pesacast.android.webhook

import android.content.SharedPreferences

/** Preferences in memory. A [Map] of them stands in for the files of the app. */
class FakePreferences : SharedPreferences {
    private val values = mutableMapOf<String, Any?>()

    @Synchronized override fun getAll(): MutableMap<String, *> = values.toMutableMap()
    @Synchronized override fun getString(key: String, defValue: String?) = values[key] as String? ?: defValue
    @Synchronized override fun getBoolean(key: String, defValue: Boolean) = values[key] as Boolean? ?: defValue
    @Synchronized override fun contains(key: String) = key in values
    override fun getInt(key: String, defValue: Int) = error("not used")
    @Synchronized override fun getLong(key: String, defValue: Long) = values[key] as Long? ?: defValue
    override fun getFloat(key: String, defValue: Float) = error("not used")
    override fun getStringSet(key: String, defValues: MutableSet<String>?) = error("not used")
    override fun registerOnSharedPreferenceChangeListener(l: SharedPreferences.OnSharedPreferenceChangeListener?) = Unit
    override fun unregisterOnSharedPreferenceChangeListener(l: SharedPreferences.OnSharedPreferenceChangeListener?) = Unit

    override fun edit() = object : SharedPreferences.Editor {
        private var clear = false
        private val changes = mutableMapOf<String, Any?>()

        private fun set(key: String, value: Any?) = apply { changes[key] = value }
        override fun putString(key: String, value: String?) = set(key, value)
        override fun putBoolean(key: String, value: Boolean) = set(key, value)
        override fun putInt(key: String, value: Int) = set(key, value)
        override fun putLong(key: String, value: Long) = set(key, value)
        override fun putFloat(key: String, value: Float) = set(key, value)
        override fun putStringSet(key: String, value: MutableSet<String>?) = set(key, value)
        override fun remove(key: String) = set(key, null)
        override fun clear() = apply { clear = true }
        override fun apply() { commit() }
        override fun commit(): Boolean = synchronized(this@FakePreferences) {
            if (clear) values.clear()
            for ((key, value) in changes) if (value == null) values.remove(key) else values[key] = value
            true
        }
    }
}
