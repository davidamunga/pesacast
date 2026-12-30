package com.pesacast.android.setup

import com.pesacast.android.webhook.TestResult

/** What one server, called [label] in the app, answered to a test. */
data class ServerTest(val label: String, val result: TestResult)

/**
 * What a test did (ADR-0015). [servers] has every server that was tested, [desktops] is how many
 * connected computers got the test payment, and [desktopExpected] says whether one should be there.
 *
 * It passes when at least one destination worked and no server failed. A
 * computer that is not connected right now is mentioned, but does not fail the test.
 */
data class TestReport(val servers: List<ServerTest>, val desktops: Int, val desktopExpected: Boolean) {
    val nothingToTest: Boolean get() = servers.isEmpty() && desktops == 0 && !desktopExpected
    val computerMissed: Boolean get() = desktopExpected && desktops == 0
    val passed: Boolean get() = servers.none { it.result is TestResult.Failure } && (servers.isNotEmpty() || desktops > 0)
}
