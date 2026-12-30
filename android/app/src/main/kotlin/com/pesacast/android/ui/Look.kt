package com.pesacast.android.ui

import android.app.UiModeManager
import android.content.Context
import android.os.Build
import androidx.appcompat.app.AppCompatDelegate

/** Light or dark. [Auto] follows the phone. Saved by [id], so the names can change. */
enum class Look(val id: String) {
    Auto("auto"),
    Light("light"),
    Dark("dark"),
    ;

    /** Changes every open screen at once. */
    fun apply(context: Context) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            // The system then also knows it before the app has started, for the opening screen.
            context.getSystemService(UiModeManager::class.java).setApplicationNightMode(
                when (this) {
                    Auto -> UiModeManager.MODE_NIGHT_AUTO
                    Light -> UiModeManager.MODE_NIGHT_NO
                    Dark -> UiModeManager.MODE_NIGHT_YES
                },
            )
        } else {
            AppCompatDelegate.setDefaultNightMode(
                when (this) {
                    Auto -> AppCompatDelegate.MODE_NIGHT_FOLLOW_SYSTEM
                    Light -> AppCompatDelegate.MODE_NIGHT_NO
                    Dark -> AppCompatDelegate.MODE_NIGHT_YES
                },
            )
        }
    }

    companion object {
        fun of(id: String?): Look = entries.firstOrNull { it.id == id } ?: Auto
    }
}
