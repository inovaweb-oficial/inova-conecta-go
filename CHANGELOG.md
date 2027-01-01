# Changelog

All notable changes to Inova Conecta Go. Details and how-tos in the
[security guide](docs/security.md) and in [docs/api.md](docs/api.md).
From 1.3.0 on, also [in Portuguese](docs/pt-BR/CHANGELOG.md).

## 1.3.2

### Fixed
- **Each story stopped the connection for 30 seconds.** A story posted from the phone was looked up on WhatsApp as if it were a
  group, and the answer never came. Meanwhile messages and receipts of that connection waited in line, so several stories in a
  row could delay them by many minutes. Contacts' stories, with "Ignore status" off, went through the same lookup. Since 1.3.0.
- **A group whose data WhatsApp does not return** no longer stops the connection on every message: after a lookup with no answer,
  the next attempt is one minute later and the messages go out without the group data meanwhile.

### Changed
- **Diagnostics no longer warns about quick reconnections.** When WhatsApp or the network closes the link and the connection comes
  back within 30 seconds, it now shows as **Quick reconnections**, as information only. It becomes a warning with 6 or more in
  the last hour. The log records of the same reconnection no longer raise **Warnings and errors** either.
- **Drops** are now the ones that take more than 30 seconds, and the check also shows how long the longest one took.

## 1.3.1

### Fixed
- **Sending to a group by its ID without `@g.us`** failed with "number ... is not registered on WhatsApp", because the ID was
  checked as if it were a phone number. Groups now go straight through, in both ID formats.
- **Events lost when two connections published at the same instant**, with "Event handler panicked" in the log. It only affected
  RabbitMQ with the default queue format (`descriptive`), where the queue name could also come out wrong.

## 1.3.0

### Added
- **Alerts tab:** a message by Telegram, e-mail or webhook when a connection drops and does not come back (5 minutes by
  default), logs out, is banned or is opened elsewhere, when it returns, and when a backup fails. Several drops become one
  message, connections can be excluded, and alerts that could not be sent are retried for 24 hours. Routes `/server/alerts`.
- **Backup tab:** automatic encrypted copy every day without stopping the connections (7 daily and 4 weekly), manual
  copy, download, restore and optional upload to any S3-compatible storage. Routes `/server/backups`.
- **Change servers without scanning the QRs again:** stop the connections and download the copy on the old server, restore
  it on the new one. The new server keeps its own keys.
- **Number health:** each connection shows green, yellow or red, comparing deliveries, new contacts, replies, repeated content
  and pace with what is normal for that number, with the reasons, what to do and the last 30 days. It learns for 7 days, alerts
  when it gets worse or is back to normal, and never holds a message. Route `GET /instances/{id}/health` and field `health`.
- **Post stories (WhatsApp Status):** `POST /send/story` with text on a colored background, photo or video with caption,
  or audio, as JSON or file upload. Delete with `/message/delete` and chat `status@broadcast`.
  Views arrive as `Receipt` events, even with "Ignore status" on (which still hides the stories of your contacts).
- **Stories posted from the phone:** the new `Story` event, subscription `STORY`, reports stories posted or deleted from the
  phone, even with "Ignore status" on. It is off by default and never includes your contacts' stories.
- **View-once messages:** the new `ViewOnce` event, subscription `VIEW_ONCE`, tells that one arrived, from whom and when.
  The content is not delivered to linked devices and only opens on the phone. Off by default.
- **Read the WhatsApp Business catalog:** `GET /instances/{id}/catalog` lists the products of the connected account
  (name, description, price, code, status and photos), 50 per page, read-only.
- **Rename a connection** without disconnecting it: pencil next to the name in the panel, `PUT /instances/{id}/name`
  and the MCP tool `renomear_conexao`. The ID, the key and the session stay the same, and the webhook receives
  `InstanceUpdated` with `changed: ["name"]`. With the default queue format, the next events go to queues with the new name.
- **12 new MCP tools** (41 in total): number health, catalog, stories, alerts and backups. Posting or deleting a story, deleting a
  backup and resuming paused connections ask for confirmation in the conversation. Downloading and restoring backups, moving
  servers, and alert and S3 passwords and destinations stay panel-only.

### Fixed
- **Message status stuck on "Sent":** a receipt that arrived before the message was saved was lost. It is now applied right after.
- **`POST /instances/{id}/send/text`** now saves the message status too, like the other send routes.
- **Docker Compose:** the Postgres health check no longer shows "variable is not set" warnings when
  `POSTGRES_USER` and `POSTGRES_DB` are not in `.env`.
- **Chat settings stuck out of sync** (`mismatching LTHash`): the collection is now downloaded again and, if it
  still does not match, a copy is requested from the phone (at most once every 6 hours). Before, every new change failed forever.
- **Messages that arrive without content** are now tracked: the log says whether each one was recovered or not,
  with contact and time.
- **Quieter logs and diagnostics:** harmless library notices moved to `debug`, so they no longer turn the
  connection checklist yellow. A hidden or missing profile picture is no longer logged as an error, and real
  picture failures now show the connection. API responses are unchanged.
- **Connection checklist stuck on red** for 24 hours after drops that were already over: only drops in the last hour
  raise an alert now. Older ones are shown as information, with how long ago the last one was.
- **One-time codes and access tokens** received from WhatsApp are never written to the log, not even in `debug`.

### Changed
- **Faster panel:** the files are now sent compressed (161 KB instead of 670 KB on the first visit) and only when they
  change, each page is loaded separately, pages open with the last known data and the heavy blur animations are gone.
- **Credits** in the panel, `NOTICE` and docs now show 2027.
- **Recommended RabbitMQ settings** in `deploy/rabbitmq.conf`: `max_channels_per_connection = 2048`
  (RabbitMQ 4.4 defaults to 256, and consumers that open one channel per queue, such as InovaWeb, stop
  receiving events at about 25 connections), `max_connections = 20000` and `tcp_listen_options.backlog = 4096`.
- **RabbitMQ memory alarm fixed:** RabbitMQ does not read the container memory limit, so the 60% alarm was
  calculated over the whole server and never fired before Docker killed the container.
  `total_memory_available_override_value` now matches `RABBITMQ_MEMORY` (default `1GB`): keep both equal.

### Docs
- New **RabbitMQ settings** section in the production guide: values and why, memory limit, one user per
  consumer, how to check and apply, symptoms.
- Production guide: how to read the notices about messages without content and chat settings out of sync.
- Events guide corrected: after a rename, the old queues stay until the connection is deleted.
- New **From 1.1.0 to 1.3.0** section in the Docker tutorial, and examples of the alerts, backup and number health bodies in the API guide.
- Brazilian Portuguese guides of the panel and of the events rewritten, now matching the English ones.
- Receipts corrected: "audio played" was listed, but it was never published.
- New **AGENTS.md** with the installation and operation rules for AI assistants.
- Keys and passwords are generated with `openssl rand -hex 32`: Base64 may produce a `/`, which breaks the
  database and RabbitMQ addresses.

### Upgrading
- **Update `docker-compose.yml`** to get the backups volume; without it, recreating the container deletes the backups
  kept on the server.
- The database gains five small tables (`ic_alert_*` and `ic_health_*`) and two columns in `ic_message_status`, created on start.
- Nothing to change in `.env`.
- To get the Docker Compose and RabbitMQ fixes, also update `docker-compose.yml` and `rabbitmq.conf`:
  changing only the image does not bring them.
- A system that reads RabbitMQ queues by a fixed name must be updated after a connection is renamed.

## 1.1.0

### Added
- **Poll votes decrypted:** the `Message` event of a vote keeps the encrypted `pollUpdateMessage` and gains
  `data.pollVote` (`pollMessageId`, `pollName`, `selectedOptions`, `selectedHashes`, `known`). Options of every poll
  sent or received are kept for 30 days (table `ic_polls`) to translate the vote.
- **Round video (PTV) replies:** the quote of a round video sent as a reply now comes in `quoted`.
- **Welcome screen with optional email:** the first panel visit asks for an email for project news, with
  **Skip**. Skipped installations get a discreet **News? Enter your email** box in the panel footer; once an email is
  saved, nothing asks again. Routes `GET/POST /setup/email` (open, answer once) and `GET/PUT /server/email` (global key).
- **Anonymous heartbeat**: random installation code + version (no IP field), first one
  5 minutes after start, then every hour, in the background; the contact email goes once and is only marked
  as sent when the server confirms (`{"ok":true,"emailReceived":true}`). Failures only go to the log.
- **Failed-attempt limit:** an IP that sends too many wrong keys (default 10 in 1 minute) is blocked for a
  while (default 15 minutes) and gets `429` with `Retry-After`. Counts on the native API, the
  Evolution-format API, MCP and `/metrics`.
- **Security tab** in the panel: blocked IPs (reason, since, until) with **Unblock**, blocking rule
  (attempts and block time, no restart), IPs that are never blocked, your IP as seen by the server, and the
  internal address protection (on/off and allowed networks).
- **Internal address protection (SSRF):** when on, media by URL, link preview, profile picture and webhook
  do not reach the internal network; the IP is checked after DNS on every connection and redirect. **Off by
  default** (a new installation works on the first run); turn it on in the panel, recommended in production.
  Trusted networks are allowed in the panel (immediately). `OUTBOUND_PROTECTION` and
  `OUTBOUND_ALLOW_NETWORKS` give the initial values.
- **MCP key:** MCP has its own key (`icmcp_...`), generated, replaced or revoked in the panel (**Server**
  tab) without restarting.
- **`TRUSTED_PROXIES`:** reads the client's real IP from `X-Forwarded-For` / `X-Real-IP` when the
  connection comes from a listed proxy.
- **Panel in English and Brazilian Portuguese**, with a language switch; the API answers diagnostics,
  status reasons and errors in the language of `Accept-Language`.
- Routes: `GET`/`PUT /server/security`, `DELETE /server/security/blocked/{ip}`,
  `GET`/`POST`/`DELETE /server/mcp-key`.
- **Docker image for `amd64` and `arm64`** on [Docker Hub](https://hub.docker.com/r/inovaweb/inova-conecta-go).
- `SECURITY.md`, `CONTRIBUTING.md` and automated tests on GitHub for every push and pull request.
- [Project website](https://conectago.inovaweb.com.br) and [official Telegram group](https://t.me/+0hiBzSmp4Q04M2U5).
- Docs: security guide, reverse proxy with HTTPS (Caddy, Nginx, Traefik), panel screenshots.

### Changed
- **`GLOBAL_API_KEY` must have at least 32 characters** (was 16). The service does not start otherwise.
- **MCP no longer accepts the global key**: use the MCP key or a connection key.
- **Unexpected `500` errors answer a generic message** (`erro interno` / `internal error`); the detail
  stays in the server log. Exception: **message send failures** on the Evolution-format API (`/send/*`,
  reaction, delete, edit) keep returning the real error text, as Evolution Go does.
- The panel is served with security headers (CSP, `X-Frame-Options`, `X-Content-Type-Options`,
  `Referrer-Policy`).

### Fixed
- **Slow webhook delaying RabbitMQ:** every event waited for the webhook answer before the next one. Webhook events are now
  saved in the outbox and sent by a sender of their own per connection, in order, so a slow or offline webhook no longer
  holds RabbitMQ or other connections, and a restart does not lose them.
- **Connection key after changing `TOKEN_ENCRYPTION_KEY`:** the stored copy of a connection key could no longer be
  decrypted, so events (QR code, status) went out without `instanceToken` and the receiver dropped them. Now the first
  request that authenticates with the connection's own key re-encrypts it with the current key and reloads the open
  session (log: `chave da conexão regravada`).

### Upgrading
1. Make sure `GLOBAL_API_KEY` has 32+ characters (`openssl rand -hex 32`).
2. In production, turn on the internal address protection in **Security** > **Internal addresses**; if your
   webhook receiver is on the internal network, allow its IP there first.
3. If an AI uses MCP with the global key, generate the MCP key in **Server** and switch to it.
4. Behind a reverse proxy, set `TRUSTED_PROXIES`.

## 1.0.0

First release.
