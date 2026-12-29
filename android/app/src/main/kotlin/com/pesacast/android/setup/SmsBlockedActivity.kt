package com.pesacast.android.setup

import android.os.Bundle
import androidx.appcompat.app.AppCompatActivity
import com.pesacast.android.databinding.ActivitySmsBlockedBinding
import com.pesacast.android.ui.appInfoIntent
import com.pesacast.android.ui.padForSystemBars

/** How to allow "restricted settings" on Android 13+, which only the user can do, in App info. */
class SmsBlockedActivity : AppCompatActivity() {
    private var opened = false

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val binding = ActivitySmsBlockedBinding.inflate(layoutInflater)
        setContentView(binding.root)
        binding.root.padForSystemBars()
        binding.btnBack.setOnClickListener { finish() }
        binding.btnOpenInfo.setOnClickListener {
            opened = true
            startActivity(appInfoIntent())
        }
    }

    override fun onResume() {
        super.onResume()
        // Back from App info with SMS allowed: there is nothing left to explain.
        if (opened && AndroidDeviceState(this).smsGranted) finish()
    }
}
