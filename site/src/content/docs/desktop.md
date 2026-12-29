---
title: Desktop app
search: M-PESA payment alerts on Mac and Windows
description: Install the free desktop app on a Mac or Windows computer, connect it to your Android phone, and see each M-PESA payment as it arrives.
intro: Shows each payment on a Mac or Windows computer, with a notification. It connects straight to the phone.
---

![The desktop app with a list of invented payments. The newest is KES 1,200 from Grace Achieng.](../../assets/desktop.png)

It can only show payments. It can't send money. [What it is good for](/mpesa-on-computer).

## Install it

Download it from the [releases page](https://github.com/davidamunga/pesacast/releases/latest): the `.dmg` for a Mac, or the `.exe` for Windows. There is no Linux version yet.

Use the same version on the phone and the computer. The app asks GitHub if there is a newer version.

## Connect over Wi-Fi

Use Wi-Fi if you can. It is encrypted, and it reaches further. The phone and the computer must be on the same network.

1. On the phone, open **Destinations**, then **A computer**, and turn on **Let computers connect over WiFi**. It shows a pairing token.
2. On the computer, open **Connect**, then **WiFi**, and press **Find my phone**.
3. Paste the token and press **Connect**.

If it doesn't find the phone, type the IP address that the phone shows. A guest network often keeps devices apart, so use the main one.

**Keep the token to yourself.** Whoever has it, and is on your network, can see your payments. To shut someone out, press **Get a new token** on the phone.

## Connect over Bluetooth

1. Turn on Bluetooth on both.
2. Open the desktop app. It looks for the phone by itself.
3. Open PesaCast on the phone. The two connect.

PesaCast adds no encryption of its own to Bluetooth, so use Wi-Fi in a place where others are close. Some phones can't connect this way at all.

## Get the payments out

- **Export to Excel** saves the list as a file.
- The app can also send payments to a web address, like the phone does. It signs nothing, and proves itself with an access token only. For software, it is better to send [from the phone](/docs/from-the-phone) or from [a server](/docs/server).

The desktop app talks to one phone at a time. For more phones, use a server.
