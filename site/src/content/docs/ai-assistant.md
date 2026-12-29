---
title: Use an AI assistant
search: Build an M-PESA integration with AI
description: Prompts for Claude, ChatGPT and other AI assistants that point to the PesaCast guides, and how to check the assistant's work.
intro: Copy a prompt into Claude, ChatGPT or the assistant you already use. It points to the PesaCast guides, so the assistant doesn't have to guess.
---

## 1. What do you need help with?

```text title="Prompt" tab="My website" prose
Add PesaCast payments to my website.

Read https://pesacast.com/llms.txt first and follow the webhook guide exactly. Do not guess the format.

- Check the signature on the raw body, and refuse old timestamps.
- Save the payment and match it to its order in one database transaction, so a repeat never counts twice.
- Count only payments with "direction": "received", and check the amount.
- An M-PESA message is not proof of payment. Make a person approve each order. Daraja can't confirm these payments, because they go to a phone number and not to a paybill or till.
- Keep the signing secret in an environment variable. Never print it.

First look at my project and tell me which files you will change. Then write a test that sends the same payment twice.
```

```text title="Prompt" tab="My server" prose
Help me set up a PesaCast server, one step at a time.

Read https://pesacast.com/llms.txt first and follow the server guide. Ask me whether it runs on a computer in the shop or on a rented server.

- Show me each command and what it does before you run it.
- I will put passwords and tokens in the .env file myself. Never ask me to paste them here.
- After each step, check that it worked before you go on.
```

```text title="Prompt" tab="A problem" prose
A payment did not arrive in PesaCast. Help me find out why.

Read https://pesacast.com/llms.txt first. Ask me one question at a time. Start with these two:

- Was it sent to a phone number, or to a till or paybill? Tills and paybills don't work yet.
- Does the payment show in the PesaCast app on the phone?

Never ask me for a token, a password or a full M-PESA message.
```

The assistant has to be able to open web pages. If it can't, open the guide you need, press **Copy page for AI**, and paste that too.

> **What you type goes to the company behind the assistant.** Never paste a token, a password or a customer's message.

## 2. Check its work

Assistants make mistakes, and this is about money. Before you go live:

- When you add the webhook, press **Send a test and start**, and see it arrive.
- Send yourself a small M-PESA payment and see it matched to the right order.
- On the webhook's page, press **Send again** next to that payment. The order must still be paid only once.

Then go through [Before you go live](/docs/go-live).

## The guides as plain text

[pesacast.com/llms.txt](/llms.txt) lists every guide in a form that assistants read well. To give an assistant one page, press **Copy page for AI** on it.
