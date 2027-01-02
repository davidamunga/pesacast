---
title: Install over USB
search: Install PesaCast on a phone over USB
description: A script that downloads the PesaCast app, checks its checksum, installs it over USB and grants the permissions a computer can grant.
intro: A script downloads the app, checks that it is the one we published, and installs it from a computer.
---

You need a USB cable, `adb` (Android platform-tools) and `bash`. On Windows, use Git Bash or WSL.

## 1. Let the computer in

1. On the phone, open **Settings**, then **About phone**, and tap **Build number** seven times.
2. Turn on **USB debugging** in **Developer options**.
3. Plug the phone in, and accept the question it asks.

## 2. Get the script

This also shows what it would do:

```bash
git clone https://github.com/davidamunga/pesacast
cd pesacast
scripts/setup-phone.sh --dry-run
```

## 3. Run it

```bash
scripts/setup-phone.sh
```

It stops if the file doesn't match its checksum. Don't install such a file.

Then [finish the setup steps](/docs/phone#finish-the-setup-steps) on the phone. The [notes on the script](https://github.com/davidamunga/pesacast/blob/main/docs/phone-setup-script.md) list all options, and how to undo it.
