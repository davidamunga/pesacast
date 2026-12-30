---
title: PesaCast or Daraja?
search: PesaCast or the Daraja API for M-PESA?
description: Daraja is Safaricom's own M-PESA API, for a paybill or till. PesaCast reads the messages on your phone. How they differ, and when to use each.
intro: Daraja is Safaricom's own M-PESA API. If you can get it, use it. PesaCast helps when you only have the messages on a phone.
---

## Compare them

| | Daraja API | PesaCast |
|---|---|---|
| Customers pay to | A paybill or till | A phone number or till |
| Ask a customer to pay | Yes. They get a prompt and enter their PIN (STK Push) | No |
| Who tells you about a payment | Safaricom | The message on your phone |
| Safe to release orders automatically | Yes, if you check Safaricom's answer | No. A message can be faked, late or missing |
| To start | A paybill or till, an admin for it, and Safaricom's Go Live steps | An Android phone, and an app you install from a file |

From Safaricom's pages in December 2026: [Getting started](https://developer.safaricom.co.ke/apis/GettingStarted), [M-PESA Express](https://developer.safaricom.co.ke/apis/MpesaExpressSimulate) and [Transaction Status](https://developer.safaricom.co.ke/apis/TransactionStatus).

## Use Daraja if

- Customers pay at an online checkout.
- Your software releases goods or adds credit by itself.
- You have a paybill. PesaCast can't read those messages yet.

## Use PesaCast if

- Customers pay to a phone number, or to a till that you have no Daraja access for.
- A person looks at each order before it goes out.
- You want payments on a computer, or in your own software, without applying for anything.

To get payments into your software, use [a webhook from your server](/docs/webhook), or post them [straight from the phone](/docs/from-the-phone).

## Daraja can't confirm everything PesaCast shows

Daraja covers payments on your business account: your paybill or till. Your software can't ask it about a payment to a phone number, and about a payment to your till only if you have set up Daraja for that till. Otherwise, let a person check the M-PESA or till balance.

You can use both side by side, each for its own payments.
