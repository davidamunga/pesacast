package com.pesacast.android.ui

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import com.pesacast.android.payments.HomeKind
import com.pesacast.android.payments.HomeMonitor
import com.pesacast.android.payments.HomeSnapshot
import com.pesacast.android.payments.PaymentRow
import com.pesacast.android.payments.PaymentRows
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.flow.mapLatest

private const val SERVICE_START_GRACE_MS = 1_500L

@OptIn(ExperimentalCoroutinesApi::class)
class MainViewModel(app: Application) : AndroidViewModel(app) {

    private val homeRefresh = MutableSharedFlow<Unit>(extraBufferCapacity = 1)

    /** Both tabs. Collected only while the app is on screen, so nothing ticks in the background. */
    val home: Flow<Pair<HomeSnapshot, List<PaymentRow>>> =
        HomeMonitor(app).snapshots(tickMs = HOME_TICK_MS, refresh = homeRefresh)
            .mapLatest { snapshot ->
                // The service needs a moment to start with the app; do not flash "stopped" meanwhile.
                if (snapshot.status.kind == HomeKind.Stopped) delay(SERVICE_START_GRACE_MS)
                snapshot to PaymentRows.build(snapshot.payments, snapshot.gap, snapshot.at)
            }
            .flowOn(Dispatchers.Default)

    /** Re-reads permissions and settings, which do not announce their changes. */
    fun refreshHome() {
        homeRefresh.tryEmit(Unit)
    }
}
