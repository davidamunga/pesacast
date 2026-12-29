package com.pesacast.android.payments

import android.content.Context
import android.media.AudioAttributes
import android.media.AudioManager
import android.media.MediaPlayer
import com.pesacast.android.R

/** The optional sound for money received. It follows the phone's notification volume and Do Not Disturb. */
object PaymentSound {
    // Held until it finishes, or it could be garbage collected halfway through.
    private var player: MediaPlayer? = null

    @Synchronized
    fun play(context: Context) {
        player?.release()
        val attributes = AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_NOTIFICATION)
            .setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION)
            .build()
        val session = context.getSystemService(AudioManager::class.java)?.generateAudioSessionId() ?: return
        // Null if the phone cannot play it right now; a missing sound must never affect the payment.
        player = MediaPlayer.create(context.applicationContext, R.raw.payment_received, attributes, session)?.apply {
            setOnCompletionListener(::finished)
            start()
        }
    }

    @Synchronized
    private fun finished(done: MediaPlayer) {
        done.release()
        if (player === done) player = null
    }
}
