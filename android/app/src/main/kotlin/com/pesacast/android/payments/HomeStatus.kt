package com.pesacast.android.payments

/** Everything the one status line on Payments depends on. */
data class HomeInputs(
    val smsGranted: Boolean,
    val serviceRunning: Boolean,
    val online: Boolean,
    val desktopInUse: Boolean,
    val desktopConnected: Boolean,
    val serverOn: Boolean,
    /** The server was on, but Android reset the storage that held its token or secret. */
    val serverCredentialsUnreadable: Boolean,
    /** The last attempt failed and delivery is waiting to retry, or paused until the user fixes it. */
    val serverFailing: Boolean,
)

enum class Tone { Ok, Warning, Problem }

/** What to tell the user, worst first. The order here is the order of [HomeStatus.of]. */
enum class HomeKind(val tone: Tone) {
    SmsOff(Tone.Problem),
    Stopped(Tone.Warning),
    Unread(Tone.Warning),
    ServerCredentialsLost(Tone.Warning),
    Offline(Tone.Warning),
    ServerFailing(Tone.Warning),
    ComputerAway(Tone.Warning),
    NotDelivered(Tone.Warning),
    PhoneOnly(Tone.Ok),
    Ready(Tone.Ok),
    Working(Tone.Ok),
}

/**
 * [count] is how many payments or messages the status is about. [lastSentAt] and [lastSentTo]
 * describe the newest delivery, and [paymentKey] a payment to open, where the kind uses them.
 */
data class HomeStatus(
    val kind: HomeKind,
    val count: Int = 0,
    val lastSentAt: Long? = null,
    val lastSentTo: Set<Destination> = emptySet(),
    val paymentKey: String? = null,
) {
    companion object {
        /** A payment that failed for good is worth a warning for a day; its row says so for longer. */
        private const val NOT_DELIVERED_MS = 24L * 60 * 60 * 1000

        fun of(i: HomeInputs, s: PaymentsState, now: Long): HomeStatus {
            fun waitingFor(d: Destination) =
                s.payments.count { it.deliveries[d]?.state == DeliveryState.Waiting }

            val waitingServer = if (i.serverOn) waitingFor(Destination.Server) else 0
            val waitingDesktop = if (i.desktopInUse) waitingFor(Destination.Desktop) else 0
            val failed = s.payments.filter { p ->
                p.deliveries.any { (to, d) ->
                    val inUse = if (to == Destination.Server) i.serverOn else i.desktopInUse
                    // Nothing to fix for a destination the user has turned off, now or while it waited.
                    inUse && d.state == DeliveryState.NotSent && d.reason != NotSentReason.TurnedOff && now - d.at < NOT_DELIVERED_MS
                }
            }
            return when {
                !i.smsGranted -> HomeStatus(HomeKind.SmsOff)
                !i.serviceRunning -> HomeStatus(HomeKind.Stopped)
                s.unread.isNotEmpty() -> HomeStatus(HomeKind.Unread, s.unread.size)
                i.serverCredentialsUnreadable -> HomeStatus(HomeKind.ServerCredentialsLost)
                i.serverOn && !i.online -> HomeStatus(HomeKind.Offline, waitingServer)
                i.serverFailing && waitingServer > 0 -> HomeStatus(HomeKind.ServerFailing, waitingServer)
                !i.desktopConnected && waitingDesktop > 0 -> HomeStatus(HomeKind.ComputerAway, waitingDesktop)
                failed.isNotEmpty() -> HomeStatus(HomeKind.NotDelivered, failed.size, paymentKey = failed.first().key)
                !i.serverOn && !i.desktopInUse -> HomeStatus(HomeKind.PhoneOnly)
                s.payments.isEmpty() -> HomeStatus(HomeKind.Ready)
                else -> working(s)
            }
        }

        private fun working(s: PaymentsState): HomeStatus {
            fun sentAt(p: Payment) = p.deliveries.values.filter { it.state == DeliveryState.Sent }.maxOfOrNull { it.at }
            val last = s.payments.filter { sentAt(it) != null }.maxByOrNull { sentAt(it) ?: 0 }
                ?: return HomeStatus(HomeKind.Working)
            return HomeStatus(
                HomeKind.Working,
                lastSentAt = sentAt(last),
                lastSentTo = last.deliveries.filterValues { it.state == DeliveryState.Sent }.keys,
            )
        }
    }
}
