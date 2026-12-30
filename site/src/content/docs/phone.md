---
title: Phone
search: Set up the phone that gets M-PESA messages
description: Install PesaCast on Android 8 or newer, on the phone that gets your M-PESA messages. Finish the checklist and send a test payment.
intro: Install the app on the Android phone that gets your M-PESA messages. It takes about fifteen minutes.
buttons:
  - ["Download for Android (about 6 MB)", "apk"]
---

## What you need

- An Android phone, version 8 or newer, with the SIM that gets the M-PESA messages. A spare one that stays plugged in is best. [Which phones work?](/phones)
- A place for the payments to go: the [desktop app](/docs/desktop), a [server](/docs/server) or [your own software](/docs/from-the-phone).

## Install it on the phone

1. On the phone, tap **Download for Android** at the top of this page. The same file is on the [releases page](https://github.com/davidamunga/pesacast/releases/latest). It ends in `.apk`.
2. Open the file. Android asks if your browser may install apps. Allow it for this once.
3. Play Protect may say that it doesn't know the app. Choose the option that lets you go on. Don't turn Play Protect off.

This way you can't easily check the file first. To be sure that it is the one we published, install it from a computer.

## Install it from a computer

A script downloads the app, checks it, installs it over USB, and grants the permissions that a computer can grant. You need a USB cable, `adb` (Android platform-tools) and `bash`. On Windows, use Git Bash or WSL.

1. On the phone, open **Settings**, then **About phone**, and tap **Build number** seven times. Then turn on **USB debugging** in **Developer options**, plug the phone in, and accept the question it asks.
2. Get the script, and see what it would do:

   ```bash
   git clone https://github.com/davidamunga/pesacast
   cd pesacast
   scripts/setup-phone.sh --dry-run
   ```

3. Run it:

   ```bash
   scripts/setup-phone.sh
   ```

It stops if the file doesn't match its checksum. Don't install such a file. The [notes on the script](https://github.com/davidamunga/pesacast/blob/main/docs/phone-setup-script.md) list all options, and how to undo it.

## Finish the setup steps

Open PesaCast. **Set up this phone** shows one step at a time, each with a button that opens the right screen:

- **Read M-PESA messages.** If Android won't let you allow it, open the app's info screen, tap the three dots and choose **Allow restricted settings**. Then try again.
- **Show that it's running.** A small notification stays on the phone while PesaCast works.
- **Keep PesaCast awake.** Without this, payments may arrive late or not at all.
- **Allow auto-start**, on phones whose maker has such a menu.
- **Choose where payments go.** A computer, one or more servers, both, or only this phone.

To see the steps again later, open **Destinations**, then **Check this phone**.

## Send a test

The last step sends a payment marked "Test" to every destination that is on. No money moves. Then send yourself a small M-PESA payment, and see that it shows up. **Do this before you rely on it**, because [some messages aren't read yet](/docs/#what-it-cant-do).

Keep the phone charged, switched on and connected.

## Update it

When you open the app, it tells you if a newer version is out. Tap **Download**, then open the file to install it. Your payments and settings stay. To look yourself, open **Destinations**, then **Check this phone**.
