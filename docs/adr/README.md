# Architecture decision records

Why the code is the way it is. See [the template](0000-template.md) and [CONTRIBUTING.md](../../CONTRIBUTING.md#architecture-decision-records).

| ADR | Title | Status |
|---|---|---|
| [0001](0001-record-architecture-decisions.md) | Record architecture decisions | Accepted |
| [0002](0002-ble-primary-transport.md) | Use BLE GATT notify as the primary transport | Accepted |
| [0003](0003-wifi-transport-token-websocket.md) | Add a token-authenticated WebSocket WiFi transport | Accepted (handshake superseded by 0011) |
| [0004](0004-dedupe-in-desktop-ingest.md) | Deduplicate transactions in the desktop ingest pipeline | Accepted |
| [0005](0005-foreground-service-connected-device.md) | Run transports in a `connectedDevice` foreground service | Accepted |
| [0006](0006-local-broadcast-rejects-browser-origins.md) | Local broadcast server rejects browser origins | Accepted |
| [0007](0007-vendor-btleplug.md) | Vendor and patch `btleplug` | Accepted |
| [0008](0008-changesets-and-version-sync.md) | Version with Changesets and sync to Android/Cargo | Accepted |
| [0009](0009-conventional-commits-and-lint-gates.md) | Enforce Conventional Commits and lint gates | Accepted (one workflow superseded by 0049) |
| [0010](0010-mdns-discovery-on-desktop.md) | Discover the phone over mDNS on the desktop | Accepted |
| [0011](0011-encrypt-wifi-transport.md) | Encrypt the WiFi transport with a PSK-authenticated key exchange | Accepted (timeline superseded by 0012) |
| [0012](0012-remove-wifi-v1-plaintext.md) | Remove the unencrypted WiFi v1 protocol | Accepted |
| [0013](0013-phone-webhook-delivery.md) | Deliver transactions to a webhook directly from the phone | Accepted (retries amended by 0037) |
| [0014](0014-android-hardening.md) | Android hardening: no backup, minimal permissions, secrets encrypted at rest | Accepted |
| [0015](0015-setup-checklist-and-provisioning.md) | Guide phone setup from inside the app, and provision it from outside | Accepted (links amended by 0044) |
| [0016](0016-payment-history-on-the-phone.md) | Keep a payment history on the phone, with the delivery result of each payment | Accepted |
| [0017](0017-destinations-and-setup-screens.md) | Treat the desktop and the server as destinations, and open setup one step at a time | Accepted (one server changed by 0034) |
| [0018](0018-self-hosted-server.md) | Add a self-hosted server | Accepted (HTTPS amended by 0032) |
| [0019](0019-server-storage.md) | Store server data in SQLite or Postgres through one writer | Accepted |
| [0020](0020-server-trust-boundary.md) | Decide what the server trusts, and answer so that no payment is lost | Accepted |
| [0021](0021-server-sign-in.md) | Sign in to the server without email | Accepted |
| [0022](0022-server-backups.md) | Back up the server to its own disk every night, without the key | Accepted (Postgres amended by 0032) |
| [0023](0023-server-webhooks-and-api.md) | Give other software payments by signed webhook and by a read-only API | Accepted |
| [0026](0026-website-with-astro.md) | Build the website and docs with Astro and allow our own scripts | Accepted |
| [0027](0027-website-on-cloudflare.md) | Host the website on Cloudflare and publish it by hand | Accepted |
| [0028](0028-server-installer.md) | Install the server from a package or with one script, as a Linux service with HTTPS of its own | Superseded by 0032 |
| [0029](0029-website-visit-counts.md) | Count visits to the website with Cloudflare | Accepted |
| [0030](0030-apt-and-dnf-first.md) | Put apt and dnf first in the server guide | Superseded by 0032 |
| [0031](0031-server-guide-in-three-steps.md) | Set the server up in three steps, with the package settings on our website | Accepted (packages amended by 0032) |
| [0032](0032-docker-only.md) | Set the server up with Docker only, and back up either database | Accepted |
| [0033](0033-server-checks-for-updates.md) | Let the server ask GitHub for a newer version | Accepted |
| [0034](0034-several-servers-on-the-phone.md) | Send payments from the phone to several servers | Accepted |
| [0035](0035-android-app-checks-for-updates.md) | Let the Android app ask GitHub for a newer version | Accepted |
| [0036](0036-till-messages.md) | Read till messages, and keep the till apart from M-PESA | Accepted |
| [0037](0037-phone-keeps-unsent-payments.md) | Keep a payment on the phone until the server takes it | Accepted |
| [0038](0038-server-activity-log.md) | Record who did what in the server's own database | Accepted |
| [0039](0039-server-roles.md) | Give people one of four roles, and only the businesses and numbers they need | Accepted |
| [0040](0040-server-invites.md) | Let owners invite people with a link they pass on themselves | Accepted |
| [0041](0041-server-shared-devices.md) | End sign-ins on shared devices, and remind owners about phones | Accepted |
| [0042](0042-server-more-than-a-password.md) | Ask for more than a password: codes from an app, and passkeys | Accepted |
| [0043](0043-owners-decide-how-long-sign-ins-last.md) | Let owners decide how long sign-ins last | Accepted |
| [0044](0044-setup-links.md) | Connect a phone to a server with a link that holds a one-time code | Accepted |
| [0045](0045-phone-check-ins.md) | Let the phone tell a server that it still works, every 15 minutes | Accepted |
| [0046](0046-docker-hub-too.md) | Publish the server's image on Docker Hub too | Accepted |
| [0047](0047-email-and-sms-adapters.md) | Send email and SMS through adapters, with generic ones first | Accepted |
| [0048](0048-server-email-and-sms-settings.md) | Let owners connect their own email and SMS provider, and email invites | Accepted (one point replaced by 0050) |
| [0049](0049-ci-by-part.md) | Run only the checks a change needs, and end in one result | Accepted (browser projects changed by 0051) |
| [0050](0050-payment-alerts.md) | Let owners make alerts that send an email or SMS about a payment | Accepted |
| [0051](0051-five-browser-projects.md) | Test the server's pages in five browser projects instead of seven | Accepted |
