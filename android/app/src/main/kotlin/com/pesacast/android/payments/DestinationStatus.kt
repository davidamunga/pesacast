package com.pesacast.android.payments

import com.pesacast.android.webhook.WebhookStatus

private fun PaymentsState.lastSentTo(destination: Destination): Long? = payments
    .mapNotNull { it.deliveries[destination] }
    .filter { it.state == DeliveryState.Sent }
    .maxOfOrNull { it.at }

private fun PaymentsState.waitingFor(destination: Destination): Int =
    payments.count { it.deliveries[destination]?.state == DeliveryState.Waiting }

enum class ComputerKind(val tone: Tone) {
    NotSetUp(Tone.Ok),
    Off(Tone.Ok),
    ConnectedWifi(Tone.Ok),
    ConnectedBluetooth(Tone.Ok),
    ConnectedBoth(Tone.Ok),
    /** The WiFi server could not start, usually because another app uses its port. */
    WifiFailed(Tone.Problem),
    NotConnected(Tone.Warning),
}

/** The desktop app, over any link. The phone cannot tell one computer from another, so they share a row. */
data class ComputerStatus(val kind: ComputerKind, val lastSentAt: Long? = null, val waiting: Int = 0) {
    companion object {
        fun of(
            setUp: Boolean,
            on: Boolean,
            wifi: Boolean,
            bluetooth: Boolean,
            wifiFailed: Boolean,
            payments: PaymentsState,
        ) = ComputerStatus(
            kind = when {
                !setUp && !wifi && !bluetooth -> ComputerKind.NotSetUp
                !on -> ComputerKind.Off
                wifi && bluetooth -> ComputerKind.ConnectedBoth
                wifi -> ComputerKind.ConnectedWifi
                bluetooth -> ComputerKind.ConnectedBluetooth
                wifiFailed -> ComputerKind.WifiFailed
                else -> ComputerKind.NotConnected
            },
            lastSentAt = payments.lastSentTo(Destination.Desktop),
            waiting = payments.waitingFor(Destination.Desktop),
        )
    }
}

enum class ServerKind(val tone: Tone) {
    /** Android reset the storage that held the token or secret, so it is off until they are entered again. */
    CredentialsLost(Tone.Problem),
    Off(Tone.Ok),
    /** It rejected the token or address; nothing is retried until the user acts. */
    Paused(Tone.Problem),
    /** It does not answer, or answers with an error; PesaCast keeps trying. */
    Failing(Tone.Problem),
    /** It answered, but refused the last payment for good. */
    Refused(Tone.Warning),
    Ready(Tone.Ok),
    Accepting(Tone.Ok),
}

/** One of the user's servers. [label] is what the app calls it. */
data class ServerStatus(
    val destination: Destination,
    val label: String,
    val kind: ServerKind,
    val lastSentAt: Long? = null,
    val waiting: Int = 0,
    /** Given up on, but still in the history, so they can be sent again. */
    val notSent: Int = 0,
    val since: Long? = null,
    val nextTryAt: Long? = null,
    val error: String? = null,
) {
    val off: Boolean get() = kind == ServerKind.Off || kind == ServerKind.CredentialsLost

    companion object {
        fun of(
            destination: Destination,
            label: String,
            credentialsUnreadable: Boolean,
            on: Boolean,
            webhook: WebhookStatus,
            payments: PaymentsState,
        ): ServerStatus {
            val lastSent = payments.lastSentTo(destination)
            return ServerStatus(
                destination = destination,
                label = label,
                kind = when {
                    credentialsUnreadable -> ServerKind.CredentialsLost
                    !on -> ServerKind.Off
                    webhook.paused -> ServerKind.Paused
                    webhook.lastError != null && webhook.pending > 0 -> ServerKind.Failing
                    webhook.lastError != null -> ServerKind.Refused
                    lastSent == null -> ServerKind.Ready
                    else -> ServerKind.Accepting
                },
                lastSentAt = lastSent,
                waiting = webhook.pending,
                notSent = payments.payments.count { it.deliveries[destination]?.state == DeliveryState.NotSent },
                since = webhook.failingSince,
                nextTryAt = webhook.nextTryAt,
                error = webhook.lastError,
            )
        }
    }
}
