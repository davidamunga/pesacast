package com.pesacast.android

import android.app.Application
import com.pesacast.android.util.PreferencesManager

class PesaCastApp : Application() {
    override fun onCreate() {
        super.onCreate()
        PreferencesManager(this).look.apply(this) // before the first screen is drawn
    }
}
