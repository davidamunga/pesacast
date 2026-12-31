---
title: Beside nginx or Apache
search: PesaCast server beside nginx or Apache
description: Run the PesaCast server on a computer where nginx, Apache or another web server already has ports 80 and 443.
intro: For a server where nginx, Apache or something else already has ports 80 and 443.
---

<a id="beside-another-web-server"></a>

## 1. Install PesaCast

Paste this in place of [step 2](/docs/server#2-install-it), with your own address:

```bash
mkdir -p ~/pesacast && cd ~/pesacast
curl -fsSLO https://pesacast.com/compose.yaml
curl -fsSL https://pesacast.com/compose.proxy.yaml -o compose.override.yaml
echo "PESACAST_DOMAIN=pay.example.co.ke" > .env
docker compose up -d --wait
docker compose logs server
```

PesaCast is then at `http://127.0.0.1:8080`, which only this server can open.

## 2. Pass your address on

**nginx:** add this site, then run `certbot --nginx` for the certificate:

```nginx
server {
    listen 80;
    server_name pay.example.co.ke;
    client_max_body_size 2m;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_set_header Host $http_host;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_read_timeout 1h;
    }
}
```

**Apache:** add this to the site that has your certificate, with `mod_proxy_http` on:

```apache
ProxyPreserveHost On
ProxyPass / http://127.0.0.1:8080/ flushpackets=on timeout=3600
```

**Traefik or another proxy in a container:** connect it to the network `pesacast_default`, and send your address to `http://server:8080`.

**Don't add a redirect or a login page.** No payment gets through, and older versions of the app delete them.

Then [open the link](/docs/server#3-open-the-link).
