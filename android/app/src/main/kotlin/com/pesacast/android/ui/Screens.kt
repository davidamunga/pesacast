package com.pesacast.android.ui

import android.content.ActivityNotFoundException
import android.content.ClipData
import android.content.Context
import android.content.Intent
import android.content.res.ColorStateList
import android.net.Uri
import android.os.Build
import android.os.PersistableBundle
import android.provider.Settings
import android.widget.CompoundButton
import android.widget.ImageView
import android.widget.TextView
import android.widget.Toast
import androidx.core.content.ContextCompat
import androidx.core.view.isVisible
import androidx.core.widget.ImageViewCompat
import com.pesacast.android.R
import com.pesacast.android.payments.Tone
import android.content.ClipboardManager as Clipboard

/** Sets the switch without calling its listener, then listens for the user. */
fun CompoundButton.bind(checked: Boolean, onChange: (Boolean) -> Unit) {
    setOnCheckedChangeListener(null)
    // The setting is the truth. Android restoring an old state would look like the user's own tap.
    isSaveEnabled = false
    isChecked = checked
    setOnCheckedChangeListener { _, on -> onChange(on) }
}

/** Shows [value], or hides the view. Writes only changes, so a screen reader does not repeat itself. */
fun TextView.showText(value: CharSequence?) {
    isVisible = !value.isNullOrEmpty()
    if (text.toString() != value?.toString().orEmpty()) text = value
}

val Tone.ink: Int
    get() = when (this) {
        Tone.Ok -> R.color.brand
        Tone.Warning -> R.color.warning
        Tone.Problem -> R.color.problem
    }

val Tone.tint: Int
    get() = when (this) {
        Tone.Ok -> R.color.brand_tint
        Tone.Warning -> R.color.warning_tint
        Tone.Problem -> R.color.problem_tint
    }

/** A tick or a warning sign, in the colour that goes with it. */
fun ImageView.showTone(tone: Tone) {
    setImageResource(if (tone == Tone.Ok) R.drawable.ic_check else R.drawable.ic_alert)
    ImageViewCompat.setImageTintList(this, ColorStateList.valueOf(ContextCompat.getColor(context, tone.ink)))
}

fun Context.appInfoIntent(): Intent =
    Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", packageName, null))

/** Not every phone has every settings screen; app info always exists. */
fun Context.openSettings(action: String) {
    try {
        startActivity(Intent(action))
    } catch (_: ActivityNotFoundException) {
        startActivity(appInfoIntent())
    }
}

fun Context.openWebPage(url: String) {
    try {
        startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url)))
    } catch (_: ActivityNotFoundException) {
        Toast.makeText(this, R.string.no_browser, Toast.LENGTH_LONG).show()
    }
}

/** Copies something private: it is hidden from the clipboard preview and from keyboard suggestions. */
fun Context.copyPrivately(label: String, text: String) {
    val clip = ClipData.newPlainText(label, text)
    // ClipDescription.EXTRA_IS_SENSITIVE on Android 13+; some keyboards read the same key on 12.
    clip.description.extras = PersistableBundle().apply { putBoolean("android.content.extra.IS_SENSITIVE", true) }
    getSystemService(Clipboard::class.java)?.setPrimaryClip(clip)
    // Android 13 and newer shows its own confirmation.
    if (Build.VERSION.SDK_INT < 33) Toast.makeText(this, R.string.toast_copied, Toast.LENGTH_SHORT).show()
}
