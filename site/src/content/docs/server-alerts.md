---
title: Email, SMS and alerts
search: SMS and email alerts for M-PESA payments
description: Connect your own email or SMS provider to your PesaCast server, and get an alert when a payment fits what you choose.
intro: Get an SMS or email when a payment fits what you choose. You use your own provider, and it bills you.
---

Only owners can do this. First set up email or SMS. PesaCast saves the details only if its test works.

## Set up email

1. Search your provider's help for "SMTP". You need the mail server, port, username and password. Some providers want an app password in place of your usual one.
2. Open **Settings**, and press **Set up** beside **Email**.

Email can also send [staff invites](/docs/server-staff).

## Set up SMS

You need a provider that takes messages over the web.

1. Find "send SMS" in your provider's guide for developers.
2. Open **Settings**, and press **Set up** beside **SMS**.
3. Copy in the address, your key, and the example of what to send.
4. In the example, put `{to}`, `{text}` and `{sender}` where the number, message and sender name go:

```json
{
  "phone": "{to}",
  "message": "{text}",
  "sender": "{sender}"
}
```

If your provider signs you in another way, takes a form, or writes numbers differently, open **More options**. If the test fails, compare **See what your server sent** with the guide.

## Make an alert

1. Open **Alerts** and choose how to start, such as **Large payment**.
2. Under **When**, choose money in or out. **Add a condition** limits it to a number, amount, name or time of day. A payment has to fit all of them.
3. Under **Then send**, choose who gets a message. You can send up to 5.
4. Check **What it would have done**, which tries the alert on your last 30 days.
5. Press **Save and turn on**. For someone new, PesaCast asks for your password.
6. Press **Send a test**, and ask them if it arrived.

Open an alert to see what it sent. "Sent" means your provider accepted it, not that it arrived.

> **A message isn't proof of payment.** It can be faked, late or missing. Check your balance before you release goods.

## Limits

| | At most |
|---|---|
| SMS from one alert | 20 a day, unless you change it |
| SMS from your server | 50 a day. Change it under **Daily limit** |
| Emails from all alerts | 200 a day |

A long SMS counts as 2 or more. Payments over an hour late send nothing.

## Stop an alert

- **For a while:** turn it off. Payments that arrive while it's off send nothing, even after you turn it on again.
- **For one person:** remove them under **Who can get alerts**. They get no more messages from any alert of that business.
