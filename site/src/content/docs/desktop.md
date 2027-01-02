---
title: Desktop app
search: M-PESA payment alerts on Mac and Windows
description: Install the free desktop app on a Mac or Windows computer, connect it to your Android phone, and see each M-PESA payment as it arrives.
intro: See each payment on a Mac or Windows computer, with a notification.
---

![The desktop app with a list of invented payments. The newest is KES 1,200 from Grace Achieng.](../../assets/desktop.png)

It shows payments, and can't send money. [What it is good for](/mpesa-on-computer).

## Install it

Download it from the [releases page](https://github.com/davidamunga/pesacast/releases/latest): the `.dmg` for a Mac, or the `.exe` for Windows. There is no Linux version yet.

Use the same version on the phone and the computer.

## Connect over Wi-Fi

Use Wi-Fi if you can. It is encrypted and reaches further. Both must be on the same network.

1. On the phone, open **Destinations**, then **A computer**, and turn on **Let computers connect over Wi-Fi**. It shows a pairing token.
2. On the computer, open **Connect**. Under **Wi-Fi**, press **Find my phone** and choose yours.
3. Paste the token and press **Connect**.

Not found? Type the IP address that the phone shows. Don't use a guest network, which often keeps devices apart.

**Keep the token private.** Anyone on your network who has it can see your payments. To shut someone out, press **Get a new token** on the phone.

## Connect over Bluetooth

1. Turn on Bluetooth on both.
2. On the phone, open **Destinations**, then **A computer**, and tap **Use Bluetooth**.
3. On the computer, open **Connect**. Under **Bluetooth**, press **Find my phone**, then **Connect** next to your phone.

PesaCast adds no encryption of its own to Bluetooth, so use Wi-Fi if others are close. Some phones can't connect this way.

## Get the payments out

- **Export to Excel** saves the list as a file.
- **Send to your software** posts payments to a web address. It doesn't sign them, so it is better to send [from the phone](/docs/from-the-phone) or [a server](/docs/server).

The desktop app works with one phone at a time. For more, use a server.
