package com.pesacast.android.setup

import com.pesacast.android.webhook.TestResult

/**
 * What a test did (ADR-0015). [server] is null if no server was tested, [desktops] is how many
 * connected computers got the test payment, and [desktopExpected] says whether one should be there.
 *
 * It passes when at least one destination worked and the server, if there is one, did not fail. A
 * computer that is not connected right now is mentioned, but does not fail the test.
 */
data class TestReport(val server: TestResult?, val desktops: Int, val desktopExpected: Boolean) {
    val nothingToTest: Boolean get() = server == null && desktops == 0 && !desktopExpected
    val computerMissed: Boolean get() = desktopExpected && desktops == 0
    val passed: Boolean get() = server !is TestResult.Failure && (server != null || desktops > 0)
}
