package com.pesacast.android.ui

import androidx.activity.ComponentActivity
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import com.pesacast.android.payments.HomeMonitor
import com.pesacast.android.payments.HomeSnapshot
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.launch

const val HOME_TICK_MS = 15_000L

/** Calls [render] with the state of the phone and its destinations for as long as [activity] is on screen. */
class HomeWatcher(activity: ComponentActivity, render: (HomeSnapshot) -> Unit) {
    private val changes = MutableSharedFlow<Unit>(extraBufferCapacity = 1)

    init {
        activity.lifecycleScope.launch {
            activity.repeatOnLifecycle(Lifecycle.State.STARTED) {
                HomeMonitor(activity.applicationContext).snapshots(HOME_TICK_MS, changes).collect { render(it) }
            }
        }
    }

    /** Settings do not announce their changes, so call this after making one. */
    fun refresh() {
        changes.tryEmit(Unit)
    }
}
