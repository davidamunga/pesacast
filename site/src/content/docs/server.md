---
title: Server
search: Self-hosted server for M-PESA payments
description: Set up your own PesaCast server on Linux in three steps. It gets M-PESA payments from all your phones and shows them in a browser.
intro: Your own server gets the payments from all your phones and shows them in a browser. Three steps set it up.
---

You need a **Linux server** that you rent or own, and a **domain name**.

## 1. Point a name at your server

Where you manage your domain, add an `A` record, like `pay.example.co.ke`, with your server's IP address. At Cloudflare, set it to **DNS only**.

<a id="install-it"></a>

## 2. Install it

Sign in to your server as `root`:

```bash
ssh root@pay.example.co.ke
```

If it only lets you in under another name, run `sudo -i` once you are in. Then paste this:

**Ubuntu or Debian:**

```bash
cd /etc/apt/sources.list.d
curl -fsSLO https://pesacast.com/pesacast.sources
apt update
apt install -y pesacast-server
```

**AlmaLinux, Rocky, Red Hat or Fedora:**

```bash
cd /etc/yum.repos.d
curl -fsSLO https://pesacast.com/pesacast.repo
dnf install -y pesacast-server
```

When that is done, start the setup, with your own address:

```bash
pesacast install pay.example.co.ke
```

It asks before it changes anything, and sets up `https` for you.

## 3. Open the link

At the end it prints a link. Open it and make your account. Then press **Add number**, and follow the page to [connect your phone](/docs/phone).

Send yourself a small payment. It shows on **Payments**. Payments to a till or paybill don't show yet.

**That's it.** Next, [copy the backups](/docs/server-care#back-it-up) to another computer.

## If it doesn't work

Run `pesacast status`. It says what is wrong. Most often the name doesn't point to the server yet, or the company you rent from blocks ports 80 and 443. When you have corrected it, run `pesacast install` with your address again. There is [more help](/docs/troubleshooting#the-server).

## Something else?

- <a id="beside-another-web-server"></a>**nginx or Caddy is on the server already:** the same steps work. For Apache and others, see [another web server](/docs/server-other#beside-another-web-server).
- <a id="other-ways-to-install"></a>**You want Docker, or to check everything yourself:** see [other ways to install](/docs/server-other).
- **It runs on a computer in the shop:** use [Cloudflare Tunnel](/docs/cloudflare-tunnel).
- <a id="move-from-docker-compose"></a>**You have PesaCast with Docker Compose:** see [how to move](/docs/server-other#move-from-docker-compose).
