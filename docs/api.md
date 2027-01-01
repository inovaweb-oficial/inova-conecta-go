# Inova Conecta Go — API documentation

**English** · **[Português (Brasil)](pt-BR/api.md)**

> Version **1.3.2** · license **GPL-3.0-only** with additional terms (see `LICENSE`, `NOTICE` and `THIRD_PARTY_LICENSES.md`).
> The same content is in the panel: **Reference** tab (routes and events) and **Explore API** (try the routes).

Inova Conecta Go is a Go service that keeps messaging accounts connected (paired as a
"linked device") and exposes an HTTP API to:

- create, connect (QR code or pairing code), stop and delete connections;
- send messages (text, media, sticker, location, contact, poll, link, buttons and carousel);
- post stories and read the WhatsApp Business catalog;
- act on messages (react, edit, delete, mark as read, "typing...");
- look up numbers, profile pictures and contacts;
- receive events (incoming messages, receipts, connection status, QR code...) over
  **RabbitMQ** and/or **webhook**;
- follow each number's health, get alerts and make backups.

There are **two APIs** on the same server:

| API | For whom | Format |
|---|---|---|
| [Native API](#5-native-api-instances) (`/instances/...`) | integrating from scratch | simple REST, error messages in Portuguese |
| [Compatible API](#6-compatible-api-evolution-go-format) (`/instance`, `/send`, `/message`, `/user`) | clients already built for the Evolution Go format | same paths, bodies and responses as Evolution Go |

And a **[web panel](#11-web-panel)** at `/painel/` to do everything from the browser.

> The project has no link with Meta or WhatsApp. Use it only with numbers you are
> authorized to operate and respect the messaging service's terms of use.

---

## Contents

1. [Installation](#1-installation)
2. [Configuration](#2-configuration)
3. [Authentication](#3-authentication)
4. [Connection lifecycle](#4-connection-lifecycle)
5. [Native API (`/instances`)](#5-native-api-instances)
6. [Compatible API (Evolution Go format)](#6-compatible-api-evolution-go-format)
7. [Numbers and recipients](#7-numbers-and-recipients)
8. [Events (RabbitMQ and webhook)](#8-events-rabbitmq-and-webhook)
9. [Errors](#9-errors)
10. [Limits and behavior](#10-limits-and-behavior)
11. [Web panel](#11-web-panel)
12. [MCP (AI operating the server)](#12-mcp-ai-operating-the-server)

---

## 1. Installation

### Requirements

| Item | Required | What for |
|---|---|---|
| PostgreSQL 13+ | yes | connections, session keys, event outbox |
| RabbitMQ 3.8+ | no | event delivery to queues (without it, webhook only) |
| ffmpeg | no (the Docker image includes it) | audio as voice notes, stickers from PNG/JPG/GIF, video previews |

### Docker

For production, use the **Docker Compose** in the `deploy/` folder (service + PostgreSQL +
RabbitMQ, with memory limits, health checks and rotating logs). Step by step in
[docker.md](docker.md); operations in [production.md](production.md):

```bash
cd deploy
cp .env.example .env      # fill in the keys (never commit .env)
docker compose up -d --build
```

Only the service, pointing to an existing database and RabbitMQ:

```bash
docker build --build-arg VERSION=1.3.2 -t inova-conecta-go:1.3.2 .

docker run -d --name inova-conecta-go -p 8095:8095 \
  -e DATABASE_URL="postgres://user:password@db:5432/conecta?sslmode=disable" \
  -e GLOBAL_API_KEY="<long-random-global-key>" \
  -e TOKEN_ENCRYPTION_KEY="<another-long-random-key>" \
  -e AMQP_URL="amqp://user:password@rabbit:5672/" \
  inova-conecta-go:1.3.2
```

The tables are created automatically on the first start.

### Without Docker

```bash
cp .env.example .env      # fill in the variables
go run ./cmd/inova-conecta-go
```

### Check that it is up

```bash
curl http://localhost:8095/health
# {"database":"ok","status":"ok","version":"1.3.2"}   (503 if the database does not answer)
```

---

## 2. Configuration

Everything through environment variables (or a `.env` file in the folder where the service runs).

| Variable | Default | Description |
|---|---|---|
| `PORT` | `8095` | API port. |
| `DATABASE_URL` | — (required) | PostgreSQL address. |
| `GLOBAL_API_KEY` | — (required, min. 32) | Global key: full access. Generate it with `openssl rand -hex 32`. |
| `TOKEN_ENCRYPTION_KEY` | — (required, min. 16) | Encrypts each connection key in the database. **Do not change it later**: stored keys stop opening. |
| `AMQP_URL` | empty | RabbitMQ for events. Empty = webhook only. |
| `QUEUE_MAX_LENGTH` | `0` | **Initial** message limit per RabbitMQ queue (0 = no limit). Once changed in the panel, the value saved in the database wins. See [RabbitMQ queue limit](#rabbitmq-queue-limit). |
| `RABBITMQ_MANAGEMENT_URL` | empty | RabbitMQ management API, used to write the limit policy (e.g. `http://user:password@rabbit:15672`). Empty = same host and user as `AMQP_URL`, port 15672. |
| `QUEUE_NAMING` | `descriptive` | Queue names: `descriptive` = `<company>.<connection>.<id>.<event>` (easy to find in the RabbitMQ UI); `classic` = `<id>.<event>`, like Evolution Go, for consumers that only read that format. |
| `QR_MAX_CODES` | `4` | QR codes without a scan before stopping the connection (1 to 4; above 4 means 4). |
| `RESTORE_DELAY_MS` | `300` | Delay between connections when reconnecting everything on start. |
| `DEVICE_NAME` | `Inova Conecta` | Name shown on the phone under "Linked devices". |
| `CHECK_USER_EXISTS` | `true` | Before sending, checks that the number has an account and uses the number returned by the server (handles the Brazilian 9th digit). The result is cached in memory for 30 min. |
| `MEDIA_MAX_MB` | `100` | Maximum size of a media file received for sending. |
| `FFMPEG_PATH` | `ffmpeg` | ffmpeg executable (name in PATH or full path). |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error`. |
| `LOG_FORMAT` | `text` | `text` (human readable) or `json` (one JSON line per record, for log collectors such as Loki). |
| `LIB_LOG_LEVEL` | `warn` | Log level of the connection library (very verbose in `debug`). |
| `BACKUP_DIR` | `backups` (`/backups` in the image) | Folder of the [backups](#backups). In Docker, mount a volume there (the project's Compose already does). |
| `PANEL_ENABLED` | `true` | Web panel at `/painel/`. `false` turns it off. |
| `MCP_ENABLED` | `false` | **Initial** value of the [MCP](#12-mcp-ai-operating-the-server) server at `/mcp`. Afterwards the panel decides (Server tab), saved in the database. |
| `MCP_READONLY` | `false` | Initial value of the MCP read-only mode (view, diagnose, logs). Also changed in the panel. |
| `CORS_ORIGINS` | empty | Origins allowed to call the API from a browser, comma-separated (e.g. a panel hosted on another domain). Empty = only the server itself; `*` = any. |
| `METRICS_KEY` | empty | Key for `GET /metrics` only (Prometheus/Grafana), with no access to the rest of the API. Empty = only the global key opens it. Minimum 16 characters. |
| `TRUSTED_PROXIES` | empty | Reverse proxies in front of the service (HAProxy, Nginx, Caddy), as IPs or CIDRs, comma-separated. Only for connections coming from them is the client's real IP read from `X-Forwarded-For` / `X-Real-IP`, so the [failed-attempt limit](#failed-attempt-limit) blocks the right IP. Empty = the connection's IP. |
| `OUTBOUND_PROTECTION` | `false` | **Initial** state of the [internal address protection](#internal-address-protection-ssrf) (SSRF). Off by default; turn it on in the panel (**Security** tab), recommended in production. After it is saved in the panel, the database value wins. |
| `OUTBOUND_ALLOW_NETWORKS` | empty | Internal networks the service may call when the protection is on, as CIDRs or IPs, comma-separated (e.g. `10.0.0.12` or `172.18.0.0/16`). Only the initial value: later changed in the panel (**Security** tab). See [Internal address protection](#internal-address-protection-ssrf). |

---

## 3. Authentication

> Keys, IP blocking, internal address protection, HTTPS and troubleshooting, step by step:
> **[security guide](security.md)**.

Every route (except `/health`; `/metrics` also accepts the `METRICS_KEY`) requires a key
in the **`apikey`** header.

| Key | What it is | Access |
|---|---|---|
| **Global** (`GLOBAL_API_KEY`) | set at installation | everything: create, list and delete connections, and operate any of them |
| **Connection** (`token`) | one per connection, chosen at creation or generated by the service | only that connection |

- In the native API the key can also go as `Authorization: Bearer <key>`.
- In the compatible API, the connection key **is** what tells which connection to use
  (routes like `/send/text` have no ID in the path).
- Each connection key is stored encrypted (and hashed for checking). It can be read later
  by whoever has the global key or the key itself.

### Language of the responses

The native API answers in Portuguese by default. Send `Accept-Language: en` (or `en-US`)
to get the **diagnostics checklist**, the **status reasons** in the history and the
**error messages** in English. Without the header, or with `pt-BR`, nothing changes. The
web panel sends the header with the language chosen in it. The compatible API (Evolution Go
format) always answers in English, as Evolution Go does.

```bash
curl -H "apikey: $GLOBAL_API_KEY" -H "Accept-Language: en" http://localhost:8095/instances/unknown
# {"error":"connection not found"}
```

```bash
curl -H "apikey: $GLOBAL_API_KEY" http://localhost:8095/instances
```

---

## 4. Connection lifecycle

### Statuses

| Status | Meaning |
|---|---|
| `created` | created, never connected |
| `connecting` | opening the connection |
| `qr` | waiting for the QR code or pairing code to be read |
| `connected` | connected and ready to send and receive |
| `reconnecting` | dropped; the service is trying to come back on its own |
| `disconnected` | stopped (API request or service shut down) |
| `logged_out` | the device was unlinked from the phone; it must pair again |
| `qr_expired` | more than `QR_MAX_CODES` QR codes without a scan; pairing was closed |
| `banned` | temporary account block |
| `replaced` | another connection opened with the same session; this one stopped |

### Rules

1. **Start with no clicks:** on startup, the service reconnects every paired, active
   connection on its own. It never generates a QR code on startup.
2. **QR never loops:** at most **4** QR codes per attempt (`QR_MAX_CODES`). After the last
   one without a scan, the connection **stops** (`qr_expired`) and only comes back with a
   new connect request, which starts again from QR 1.
3. **Logged out from the phone** (`logged_out`): the session keys are deleted and the
   connection does not come back on its own.
4. **Network drop:** the connection tries to come back on its own, with growing backoff.
5. **Events are not lost:** the messaging server only gets the acknowledgement of a
   message after the event has been published (or saved in the outbox).

### Typical flow

1. Create the connection (`POST /instances` or `POST /instance/create`).
2. Connect (`POST /instances/{id}/connect` or `POST /instance/connect`).
3. Scan the QR code (`GET /instances/{id}/qr.png`) with the phone under
   **Linked devices > Link a device**, or type the pairing code (when the connection was
   requested with `phone`).
4. Wait for the `Connected` event (or the `connected` status).

---

## 5. Native API (`/instances`)

JSON responses. Errors: `{"error": "message"}` (see [Errors](#9-errors)).

### Connection object

```json
{
  "id": "9ce35207-e415-4518-8783-4533f25568d8",
  "name": "sales",
  "tenant": "My Company",
  "jid": "5511999998888:51@s.whatsapp.net",
  "status": "connected",
  "statusReason": "",
  "autoConnect": true,
  "qrCount": 0,
  "settings": {
    "webhookUrl": "https://my-system.example/webhook",
    "events": ["MESSAGE", "CONNECTION", "QRCODE", "READ_RECEIPT", "PICTURE"],
    "rabbitmq": true,
    "alwaysOnline": false,
    "rejectCall": false,
    "readMessages": false,
    "ignoreGroups": false,
    "ignoreStatus": false,
    "msgRejectCall": ""
  },
  "proxy": { "protocol": "socks5", "host": "proxy.example.com", "port": "1080", "username": "ana", "hasPassword": true },
  "createdAt": "2026-12-14T09:00:00-03:00",
  "updatedAt": "2026-12-14T09:05:00-03:00",
  "connected": true,
  "loggedIn": true,
  "profileName": "Profile name"
}
```

- `proxy` only appears when the connection has a proxy; the password is never returned
  (`hasPassword` tells whether one is stored).
- `profileName` is the account's profile name, when connected.

### Settings (`settings`)

| Field | Type | Description |
|---|---|---|
| `tenant` | text (up to 64) | Name of the company that owns the connection. Goes in every event and in the `descriptive` queue name. |
| `webhookUrl` | http(s) URL | Where events are POSTed. Empty = no webhook. |
| `events` | list | Subscribed events ([list](#subscriptions)). Empty = default `MESSAGE, CONNECTION, QRCODE, READ_RECEIPT, PICTURE`. |
| `rabbitmq` | bool | Publishes events to RabbitMQ (requires `AMQP_URL`). |
| `alwaysOnline` | bool | `true`: stays "online" all the time. `false` (recommended): announces "offline" on connect and is online only while "typing"; back to offline 10 s later. An account that is always online makes the owner's phone stop receiving notifications. With `false`, the connection also goes online for a few seconds every 20 h, so the linked device is not removed for inactivity. |
| `rejectCall` | bool | Rejects voice/video calls automatically. |
| `readMessages` | bool | Marks incoming messages as read. |
| `ignoreGroups` | bool | Does not publish group events. |
| `ignoreStatus` | bool | Does not publish status (stories) events. Views of the stories posted by the connection itself (`Receipt` with `state: "Read"`) and the `Story` event are still sent. |
| `msgRejectCall` | text | Message sent to the caller when `rejectCall` rejects the call. |

### Routes

| Method and path | Key | Description |
|---|---|---|
| `GET /health` | none | Health, version and database: `200` with `{"status":"ok","database":"ok","version":"1.3.2","panel":"index-AbC123.js"}`; `503` if the database does not answer within 2 s (used by the Docker healthcheck). `panel` is the main file of the embedded panel: an open panel compares it with its own and refreshes when it changes. |
| `GET /metrics` | global or `METRICS_KEY` | Server numbers in Prometheus format. See [production.md](production.md#metrics). |
| `POST /instances` | global | Creates a connection. |
| `GET /instances` | global | Lists the connections. |
| `GET /instances/{id}` | global or connection | Data of one connection. |
| `DELETE /instances/{id}` | global | Deletes the connection: logs out of the device, deletes the keys, its events waiting in the outbox and **its RabbitMQ queues** (with whatever is in them). If RabbitMQ is down, the queues are deleted later on their own (hourly). |
| `PUT /instances/{id}/name` | global or connection | Renames the connection: `{"name": "sales"}` (1 to 64 letters, digits, dot, hyphen or underscore). It stays online with the same ID, key and session. The webhook gets `InstanceUpdated` with `changed: ["name"]`. See [queue names](events.md) if your system reads RabbitMQ. |
| `GET /instances/{id}/catalog?limit=&after=` | global or connection | Reads the catalog of the connected account (WhatsApp Business), read-only. Up to 50 products per page: `{"products": [{"id", "retailerId", "name", "description", "price", "currency", "url", "hidden", "status", "images": [{"url", "thumbnail"}]}], "next"}`. `price` is in the currency (`89.9`), `0` = no price. For the next page send `next` in `after`; no `next` = last page. Image addresses are **temporary**: download them right away. `409` = not connected, `422` = WhatsApp did not give access to the catalog, `504` = no answer in time |
| `PUT /instances/{id}/settings` | global or connection | Changes tenant, webhook, events, RabbitMQ and options. Takes effect immediately. The body replaces all settings. |
| `PUT /instances/{id}/proxy` | global or connection | Saves, changes or removes the proxy. Takes effect from the next connection. |
| `GET /instances/{id}/token` | global or connection | Shows the connection key. |
| `POST /instances/{id}/token` | global | Generates a new key (the old one stops working). |
| `POST /instances/{id}/connect` | global or connection | Connects (QR or pairing code). |
| `GET /instances/{id}/qr` | global or connection | Current QR code as text. |
| `GET /instances/{id}/qr.png` | global or connection | Current QR code as a PNG image. |
| `POST /instances/{id}/disconnect` | global or connection | Turns off without deleting the session (does not come back on its own at startup). |
| `POST /instances/{id}/logout` | global or connection | Logs out of the device and deletes the keys (must pair again). |
| `POST /instances/{id}/send/text` | global or connection | Sends a text. |

#### `POST /instances` — create

Body: `name` (required; 1 to 64 letters, digits, `.`, `-` or `_`), `token`
(optional; 16 to 128 characters without spaces; empty = generated), `proxy` (optional,
[format below](#put-instancesidproxy--proxy)) and the [settings](#settings-settings).

```bash
curl -X POST http://localhost:8095/instances \
  -H "apikey: $GLOBAL_API_KEY" -H "Content-Type: application/json" \
  -d '{"name":"sales","tenant":"My Company","webhookUrl":"https://my-system.example/webhook","rabbitmq":true}'
```

Response `201`: `{"instance": {...}, "token": "<connection-key>"}`.
Errors: `400` (invalid name, token, URL or event), `409` (key already in use).

#### `PUT /instances/{id}/proxy` — proxy

```json
{ "protocol": "socks5", "host": "proxy.example.com", "port": "1080", "username": "ana", "password": "secret" }
```

- `protocol`: `http` (default), `https` or `socks5`; `port` from 1 to 65535; user and password optional.
- An empty `password` with the same `username` **keeps** the stored password.
- An empty `host` **removes** the proxy.
- The password is stored encrypted in the database (like the connection key).
- The proxy is used for the connection and for media upload/download, from the next connection on.

Response `200`: the [connection object](#connection-object). Error `400` with the reason (invalid protocol, host or port).

#### `POST /instances/{id}/connect` — connect

Optional body: `{"phone": "5511999998888"}` to pair with a **code** instead of a QR.

Response `200`: `{"instance": {...}, "pairingCode": "ABCD-EFGH"}` (`pairingCode` only
when `phone` was sent). Without `phone`, read the QR at `/qr` or `/qr.png`.

#### `GET /instances/{id}/qr`

Response `200`: `{"code": "<QR text>", "count": 2, "maxCount": 4}`, where `count` is how many QR codes
were generated in this round and `maxCount` is the limit (`QR_MAX_CODES`). `409` if the connection is not waiting for pairing.

#### `GET /instances/{id}/qr.png`

PNG image, 320×320. `404` if no QR is available right now.

#### `POST /instances/{id}/send/text`

```json
{ "to": "5511999998888", "text": "Hello!" }
```

`to` accepts a number with country code or a JID (`...@s.whatsapp.net`, `...@g.us`, `...@lid`).
Response `200`: `{"id": "3EB0...", "timestamp": "2026-12-14T09:10:00-03:00"}`.
For the other message types, use the [compatible API](#63-sending-send).

---

### Diagnostics and operations

**What is kept:** the checklist is computed on demand (not stored). The **status history**
is kept in the database for **7 days** (automatic daily cleanup) and the diagnostics show the **15** most
recent changes. **Logs** are kept in memory, the last 2,000 server records (lost on restart), and the
diagnostics show the connection's **40** most recent. So the screen does not grow forever; the
**Clear** button (`DELETE /instances/{id}/diagnostics`) deletes the connection's history and logs right away.

| Method and path | Key | Description |
|---|---|---|
| `GET /server/status` | global | Version, uptime, memory, connections by status, RabbitMQ (configured/connected), events waiting in the outbox and settings (ffmpeg, queue naming, QR limit, panel, MCP). |
| `GET /server/settings` | global | Whether MCP is on and read-only (`mcpEnabled`, `mcpReadOnly`) and the queue limit (`queueMaxLength`, 0 = no limit). |
| `GET /server/events` | global | Real-time events for the panel (SSE): `ready`, `instance` (`{kind, id}`) on every change to a connection, `resync` and `: ping` every 25 s. See [Real-time panel](#real-time-panel-and-new-version). |
| `GET /server/resources` | global | CPU, memory and disk of the service, the container and the machine (on Linux). |
| `GET /server/queues` | global | RabbitMQ queues: messages, consumers, state and the per-queue limit. |
| `DELETE /server/queues/{name}/messages` | global | Purges a queue (deletes the ready messages; the queue stays). |
| `GET /server/mcp-audit` | global | MCP audit log (90 days); `limit` and `q` in the query. |
| `GET /server/security` | global | [Failed-attempt limit](#failed-attempt-limit): rules, IPs that are never blocked, IPs blocked now and your IP as the server sees it. |
| `PUT /server/security` | global | Changes `maxFailures` (0 = off), `blockSeconds` (60 to 604800), `allowIPs`, and the [internal address blocking](#internal-address-protection-ssrf) (`outboundEnabled`, `outboundAllow`), immediately and without a restart. |
| `DELETE /server/security/blocked/{ip}` | global | Unblocks an IP right away. |
| `GET /server/mcp-key` | global | Whether there is an [MCP key](#authentication), since when and its last 4 characters (never the key). |
| `POST /server/mcp-key` | global | Generates or replaces the MCP key and returns it **once** (201); the previous one stops working right away. No restart, no effect on the API. |
| `DELETE /server/mcp-key` | global | Revokes the MCP key (use it if it leaked). MCP keeps accepting connection keys. |
| `GET /server/alerts` | global | [Alerts](#alerts): settings, last delivery of each channel and how many are waiting. Secrets are never returned. |
| `PUT /server/alerts` | global | Saves the alerts (Telegram, e-mail, webhook, wait, muted connections). |
| `POST /server/alerts/test` | global | Sends a test through `channel` with what is in the body, without saving. |
| `POST /server/alerts/telegram/chats` | global | Who talked to the bot in the last 24 h, to find the `chatId`. |
| `GET /server/backups` | global | [Backups](#backups): list, settings and last result. `?s3=1` also queries S3. |
| `POST /server/backups` | global | Makes a backup now (201). `{"move": true}` stops the connections first (server move). |
| `PUT /server/backups/settings` | global | Time, how many to keep and S3. Tests S3 before saving. |
| `GET /server/backups/{name}` | global | Downloads the `.icb` file. |
| `DELETE /server/backups/{name}` | global | Deletes it from the server and from S3 (204). |
| `POST /server/backups/restore` | global | Sends a backup (file in the body, or JSON with the `name` of a stored one) and checks it. Nothing changes yet. |
| `POST /server/backups/restore/confirm` | global | Restores: safety copy, restart and swap (202). |
| `DELETE /server/backups/restore` | global | Gives up a restore that was not confirmed. |
| `POST /server/connections/resume` | global | Reopens the connections stopped for a server move. |
| `GET /server/email` | global | [Contact email and heartbeat](#welcome-screen-contact-email-and-heartbeat): state (`pending`, `skipped`, `saved`), email, whether the server confirmed it, installation code and the last heartbeat. |
| `PUT /server/email` | global | Saves the contact email (`{"email": "..."}`), replacing "skipped". `409` if there is already a saved email. |
| `GET /setup/email` | none | State of the welcome screen (`{"state": "pending"}`); never the email. |
| `POST /setup/email` | none | Answers the welcome screen: `{"email": "..."}` or `{"skip": true}`. Only while the state is `pending`; afterwards `409`. |
| `POST /server/restart` | global | Restarts the service (202; shuts down gracefully and Docker starts it again). |
| `PUT /server/settings` | global | Turns MCP and read-only on/off and changes the queue limit, immediately and without a restart. Missing fields stay as they are. See [RabbitMQ queue limit](#rabbitmq-queue-limit). |
| `GET /logs` | global | Latest records (up to 2,000 in memory), **without passwords or keys**. Query filters: `instance` (name or ID), `level` (`debug`, `info`, `warn`, `error`), `q` (text), `since` (`30m`, `2h` or an RFC 3339 date), `limit` (up to 1000). |
| `GET /outbox` | global | Events waiting in the outbox per connection and destination: count, oldest, attempts and last error. Filter: `instance` (ID). |
| `GET /instances/{id}/logs` | global or connection | Same filters as `/logs`, only for this connection. |
| `GET /instances/{id}/history` | global or connection | Status changes in the **last 7 days** (connected, dropped, QR, QR expired, logged out…), newest first. `limit` up to 500. |
| `GET /instances/{id}/diagnostics` | global or connection | **Connection checklist** (see below). |
| `GET /instances/{id}/health` | global or connection | **Number health** (see [below](#number-health)). |
| `DELETE /instances/{id}/diagnostics` | global or connection | **Clears the diagnostics:** deletes the connection's status history and its in-memory logs (`{"history": 12, "logs": 38}` = how many were deleted). Does not touch the connection. |
| `POST /instances/{id}/reconnect` | global or connection | Drops and reopens the connection. |
| `POST /instances/{id}/webhook/test` | global or connection | Sends a `WebhookTest` event (same envelope as real events) straight to the webhook and returns `{ok, status, ms, error, response}`. |

**Diagnostics** (`GET /instances/{id}/diagnostics`) return `status` (`ok`, `warn` or
`fail`), `summary`, `checks` (each with `label`, `status`, `detail` and `hint` = what
to do), `history` (latest changes), `pending` (waiting events) and `recentLogs`. The items:

| Item | What it checks |
|---|---|
| Paired session | whether a session (number) is stored |
| Connected now | whether it is online; if not, why (QR, reconnecting, logged out, QR expired, ban, opened elsewhere, stopped) |
| Comes back on restart | whether it reconnects when the service starts |
| Drops in the last 24 h | how many times it stayed offline for **more than 30 seconds**, how long ago the last one was and how long the longest took. Only drops in the **last hour** raise an alert (up to 3 = warning, more = unstable); older ones are just information. When it comes back within 30 seconds it is a **quick reconnection**: WhatsApp or the network closed the link and another one opened, which is normal. It is shown as information and only becomes a warning with 6 or more in the last hour. Service restarts do not count |
| Event destination | warns if there is neither webhook nor RabbitMQ |
| Webhook responds | a `HEAD` on the address (no event sent); for a real delivery use `webhook/test` |
| RabbitMQ | enabled on the connection but no `AMQP_URL`; connected; or failing with events waiting |
| Events waiting in the outbox | how many, since when and the last error (becomes a failure after 30 min) |
| Proxy | which one is in use |
| Events sent | the current subscription |
| Warnings and errors (30 min) | how many warning/error records the connection had. Records of the link closing and reopening are not counted here: the drops item already covers them |

The status history is stored in `ic_instance_events` and deleted after 7 days.

## 6. Compatible API (Evolution Go format)

Same paths, bodies and responses as Evolution Go, for those who already have a client
in that format.

- `apikey` header: the **connection key** (or the global key, on the admin routes).
- Success: `{"message": "success", "data": ...}`.
- Error: `{"error": "message"}` (messages in English, as in Evolution Go).

### 6.1 Instance (`/instance`)

| Method and path | Key | Description |
|---|---|---|
| `POST /instance/create` | global | Creates a connection with the chosen key. |
| `GET /instance/all` | global | Lists the connections. |
| `GET /instance/info/{id}` | global | Data of one connection. |
| `DELETE /instance/delete/{id}` | global | Deletes the connection (same as `DELETE /instances/{id}`, including the RabbitMQ queues). |
| `POST /instance/forcereconnect/{id}` | global or connection | Reconnects using the stored session of the number. |
| `POST /instance/connect` | connection | Saves webhook/events/RabbitMQ and connects. |
| `GET /instance/qr` | connection | Current QR code. |
| `GET /instance/status` | connection | Whether it is connected. |
| `POST /instance/disconnect` | connection | Turns off without deleting the session. |
| `POST /instance/reconnect` | connection | Drops and reopens. |
| `DELETE /instance/logout` | connection | Logs out of the device and deletes the keys. |
| `GET /instance/{id}/advanced-settings` | connection | Advanced options. |
| `PUT /instance/{id}/advanced-settings` | connection | Changes the advanced options. |

#### `POST /instance/create`

```json
{
  "name": "Sales",
  "token": "chosen-key-with-16-to-128-characters",
  "tenant": "My Company",
  "advancedSettings": {
    "alwaysOnline": false, "rejectCall": true, "msgRejectCall": "We do not take calls.",
    "readMessages": false, "ignoreGroups": true, "ignoreStatus": true
  }
}
```

`name` is required (up to 100 characters, may repeat across connections); `token` is
required and unique. Response: the [instance object](#instance-object-evolution-go-format).

#### Instance object (Evolution Go format)

```json
{
  "id": "9ce35207-...", "name": "Sales", "token": "<key>",
  "webhook": "https://my-system.example/webhook", "rabbitmqEnable": "enabled",
  "websocketEnable": "", "natsEnable": "",
  "jid": "5511999998888:51@s.whatsapp.net",
  "qrcode": "data:image/png;base64,...|<QR text>",
  "connected": true, "expiration": 0, "disconnect_reason": "",
  "events": "MESSAGE,CONNECTION,QRCODE", "os_name": "Inova Conecta",
  "proxy": "", "client_name": "", "createdAt": "2026-12-14T09:00:00-03:00",
  "alwaysOnline": false, "rejectCall": false, "msgRejectCall": "",
  "readMessages": false, "ignoreGroups": false, "ignoreStatus": false,
  "tenant": "My Company", "status": "connected"
}
```

`tenant` and `status` are Inova Conecta Go extras.

#### `POST /instance/connect`

```json
{
  "webhookUrl": "https://my-system.example/webhook",
  "subscribe": ["MESSAGE", "SEND_MESSAGE", "READ_RECEIPT", "CONNECTION", "QRCODE"],
  "rabbitmqEnable": "enabled",
  "phone": "",
  "history": { "from": "2026-11-01", "to": "2026-11-30", "groups": false }
}
```

- A missing field keeps the saved value; `rabbitmqEnable: "enabled"` turns RabbitMQ on.
- `phone` (optional) requests a pairing code instead of a QR.
- With the connection already open, it only updates the settings (does not drop it).
- `history` (optional, Inova Conecta Go only): [chat history import](#chat-history-import)
  on the **next pairing**. Dates as `YYYY-MM-DD` (the whole day), `YYYY-MM-DDTHH:MM`
  or RFC3339; empty `to` = until now; `groups` includes group chats. `null` (or `{}`)
  cancels the request; missing keeps it. The request appears in the connection object
  (`GET /instances/{id}`) as `historyImport` and is deleted when the import finishes.

Response: `{"jid": "...", "webhookUrl": "...", "eventString": "MESSAGE,...", "pairingCode": "..."}`.

#### `GET /instance/qr`

Response: `{"qrcode": "data:image/png;base64,...", "code": "<QR text>"}`.
Errors: `session already logged in`, `qr code not available yet`.

#### `GET /instance/status`

Response: `{"Connected": true, "LoggedIn": true, "Name": "Profile name"}`.

#### `POST /instance/forcereconnect/{id}`

Body: `{"number": "5511999998888"}`. Looks up the stored session of that number (with or
without the Brazilian 9th digit) and reconnects.

#### Advanced options

Body and response: `alwaysOnline`, `rejectCall`, `msgRejectCall`, `readMessages`,
`ignoreGroups`, `ignoreStatus` (same meaning as the [settings](#settings-settings);
`msgRejectCall` is the text sent to the caller when the call is rejected).

### 6.2 Common send fields

All `/send/*` routes accept:

| Field | Type | Description |
|---|---|---|
| `number` | text | Recipient: number with country code, or JID (`@s.whatsapp.net`, `@g.us`, `@lid`). Required. |
| `formatJid` | bool | `true` applies the [country rule](#7-numbers-and-recipients) to the number. |
| `id` | text | Your own ID for the message (optional). |
| `delay` | number (ms) | Shows "typing..." before sending (max. 30 s). |
| `quoted` | object | Reply to a message: `{"messageId": "...", "participant": "<sender JID>", "text": "<quoted text>", "fromMe": false}`. `text` (or `message`, the full message in the event format) shows as the preview and makes the quote open the original when tapped; without it the quote is empty. Without `participant`: `fromMe: true` uses the connection's number; in a one-to-one chat, the contact. |
| `mentionedJid` | list | Mentioned JIDs. |
| `mentionAll` | bool | Mentions everyone in the group. |
| `forwardingScore` | number | Marks as forwarded. |

Response of every send:

```json
{
  "message": "success",
  "data": {
    "Info": { "ID": "3EB0B624E97D99B205EB8D", "Chat": "...", "Sender": "...",
              "IsFromMe": true, "IsGroup": false, "Timestamp": "...", "Type": "ExtendedTextMessage" },
    "Message": { ... message sent ... }
  }
}
```

`data.Info.ID` is the message ID (use it for reactions, edits, deletes and status).

### 6.3 Sending (`/send`)

| Method and path | Description |
|---|---|
| `POST /send/text` | Text. |
| `POST /send/media` | Photo, video, round video, audio (voice note) or document — JSON or multipart. |
| `POST /send/sticker` | Sticker. |
| `POST /send/location` | Location. |
| `POST /send/contact` | Contact card. |
| `POST /send/poll` | Poll. |
| `POST /send/link` | Text with link preview. |
| `POST /send/button` | Buttons (reply, link, copy, call, Pix). |
| `POST /send/carousel` | Carousel of cards with photo/video and buttons. |
| `POST /send/story` | Story (WhatsApp Status): text, photo, video or audio. |
| `POST /send/list` | **Not supported** (returns `501`; see [limits](#10-limits-and-behavior)). |

#### `POST /send/text`

```json
{ "number": "5511999998888", "text": "Hello! *bold* _italic_", "formatJid": true }
```

#### `POST /send/media` (JSON)

```json
{
  "number": "5511999998888",
  "type": "image",
  "url": "https://example.com/photo.jpg",
  "caption": "Caption",
  "filename": "photo.jpg",
  "mimetype": "image/jpeg"
}
```

- `type`: `image`, `video`, `ptv` (round video), `audio` (always sent as a voice
  note) or `document`.
- `url`: http(s) address, data URI (`data:image/png;base64,...`) **or plain base64**.
- `caption`: caption (photo, video and document).
- `filename` (or `fileName`): document name.
- `mimetype` (or `mimeType`): declared type; for documents it takes precedence over the extension.

#### `POST /send/media` (multipart)

Form fields: `file` (the file), `number`, `type`, and optionally
`caption`, `filename`, `mimetype`, `formatJid` (`"true"`/`"false"`), `id`, `delay`,
`mentionAll`, `mentionedJid` (repeated or comma-separated) and `quoted` (JSON
`{"messageId":"...","participant":"..."}`, or the fields `quoted.messageId` and
`quoted.participant`).

```bash
curl -X POST http://localhost:8095/send/media -H "apikey: $CONNECTION_KEY" \
  -F number=5511999998888 -F type=document -F caption="Your invoice" \
  -F file=@invoice.pdf
```

#### `POST /send/sticker`

```json
{ "number": "5511999998888", "sticker": "https://example.com/sticker.png" }
```

`sticker` accepts a URL, data URI or base64. WebP is sent as is; PNG/JPG become 512×512
WebP; **GIF becomes an animated sticker** (up to 6 s). Without ffmpeg, WebP only.

#### `POST /send/location`

```json
{ "number": "5511999998888", "latitude": -23.5505, "longitude": -46.6333,
  "name": "Praça da Sé", "address": "São Paulo - SP" }
```

#### `POST /send/contact`

```json
{ "number": "5511999998888",
  "vcard": { "fullName": "Maria Silva", "organization": "Example Store", "phone": "5511988887777" } }
```

The card shows the "Message" button when the phone has an account.

#### `POST /send/poll`

```json
{ "number": "5511999998888", "question": "Which time do you prefer?",
  "options": ["Morning", "Afternoon", "Evening"], "maxAnswer": 1 }
```

From 2 to 12 distinct options. `maxAnswer`: `1` = single answer; `0` = multiple.

#### `POST /send/link`

```json
{ "number": "5511999998888", "text": "See our website: https://example.com",
  "title": "", "description": "", "imgUrl": "" }
```

Title, description and image are read from the page (Open Graph) when not given in the
body. If the page does not respond, the message goes without a preview. `url` may be sent
separately: if it is not in the text, it is appended at the end.

#### `POST /send/button`

```json
{
  "number": "5511999998888",
  "title": "Confirm the order?",
  "description": "Order #123 — $89.90",
  "footer": "Example Store",
  "imageUrl": "",
  "buttons": [
    { "type": "reply", "id": "yes", "displayText": "Yes" },
    { "type": "reply", "id": "no", "displayText": "No" }
  ]
}
```

| `type` | Fields | Effect |
|---|---|---|
| `reply` | `displayText`, `id` | Reply button (up to 3). |
| `url` | `displayText`, `url` | Opens the link. |
| `copy` | `displayText`, `copyCode` | Copies the code. |
| `call` | `displayText`, `phoneNumber` | Calls the number. |
| `pix` | `name`, `key`, `keyType` (`phone`, `email`, `cpf`, `cnpj`, `random`), `currency` | Pix (Brazilian instant payment) with a key (alone in the message). |

Rules: up to 3 `reply` buttons; `reply` does not mix with `url`/`copy`/`call`;
`pix` goes alone. `imageUrl` or `videoUrl` put a media on top.
The title is shown in bold before the description.

#### `POST /send/carousel`

```json
{
  "number": "5511999998888",
  "body": "Check out the deals",
  "footer": "Example Store",
  "cards": [
    {
      "header": { "title": "Sneakers", "subtitle": "$199", "imageUrl": "https://example.com/sneakers.jpg" },
      "body": { "text": "Sizes 34 to 44" },
      "footer": "Free shipping",
      "buttons": [ { "type": "REPLY", "displayText": "I want this one", "id": "sneakers" } ]
    }
  ]
}
```

From 1 to 10 cards. Card buttons: `REPLY` (`id` = reply), `URL` (`id` = address),
`CALL` (`id` = phone), `COPY` (`copyCode`). Pix is not accepted in the carousel.

#### `POST /send/story`

Posts to the account's **Status** (stories). It has no `number`: one request per story.

```json
{ "type": "text", "text": "New arrivals today!", "backgroundColor": "#6D28D9", "textColor": "#FFFFFF", "font": "bold" }
{ "type": "image", "url": "https://example.com/photo.jpg", "caption": "Only this week" }
```

| Field | Use |
|---|---|
| `type` | `text`, `image`, `video` (mp4) or `audio` (always a voice note). |
| `text` | Text story, up to 700 characters. |
| `url` | File: http(s) address, data URI or base64. In multipart, send it in the `file` field. |
| `caption` | Caption of the photo or video. |
| `backgroundColor` | `#RRGGBB`, for text and audio. Default `#075E54`. |
| `textColor` | `#RRGGBB`, for text. Default white. |
| `font` | For text: `system` (default), `bold`, `script`, `breeze`, `calistoga`, `exo` or `typewriter`. |

- The response is the same as any send, plus `recipients`: how many contacts the story was addressed to. They are the
  contacts **saved in the phone's address book**, following the Status privacy chosen on the phone. It is not the number
  of views, and fewer people may get it: usually, only those who also have your number saved.
- **Delete:** `POST /message/delete` with `{"chat": "status@broadcast", "messageId": "<data.Info.ID>"}`.
- Receipts arrive in the `Receipt` event with `Chat` = `status@broadcast`, the viewer in `identity.sender` and the story
  IDs in `MessageIDs`: `state` is `Read` for a view and `Delivered` for a delivery. With `ignoreStatus` on, only the views
  are sent. Contacts with read receipts turned off do not appear.
- **Stories posted from the phone:** subscribe to `STORY` to receive a `Story` event, with the same `data` as `Message` and
  `Chat` = `status@broadcast`. Deleting one from the phone also sends `Story`, with a `protocolMessage` of type `REVOKE` whose
  `key.ID` is the deleted story. It works with `ignoreStatus` on, never includes your contacts' stories, and does not repeat
  what was posted through `/send/story`. Stories posted before connecting are not imported.
- Stories disappear after 24 hours. Keep videos short and avoid posting many in a row.

#### Customer replies to buttons

When the customer taps a button, a `Message` event arrives:

- reply button: `buttonsResponseMessage` (with `selectedButtonID`) and the chosen text
  also in `conversation`;
- carousel button: `templateButtonReplyMessage` (`selectedID`, `selectedDisplayText`);
- in addition, a `ButtonClick` event with `buttonId`, `buttonText` and the message ID.

### 6.4 Messages (`/message`)

| Method and path | Body | Response (`data`) |
|---|---|---|
| `POST /message/react` | `number`, `id` (message), `reaction` (emoji; empty removes), `fromMe`, `participant` (group) | same as a send |
| `POST /message/edit` | `chat`, `messageId`, `message` (new text) | `{"messageId", "timestamp"}` |
| `POST /message/delete` | `chat`, `messageId` | `{"messageId", "timestamp"}` (deletes for everyone) |
| `POST /message/markread` | `number` (chat), `id` (list of IDs) | `{"timestamp"}` |
| `POST /message/presence` | `number`, `state` (`composing`, `recording`, `paused`), `isAudio` | `{"timestamp"}` |
| `POST /message/status` | `id` | `{"result": {"message_id", "status", "timestamp", "source"}}` |

The edit is sent as `ExtendedTextMessage`, the same type as `/send/text` (with another type the edit is silently ignored). In chats with **disappearing messages**, every send uses the chat's timer (learned from received messages; in groups, the group's).

`/message/status` only knows messages sent through the API (kept for 30 days):
`status` goes from `Sent` to `Delivered` and `Read` as receipts arrive.

### 6.5 User (`/user`)

| Method and path | Body | Response (`data`) |
|---|---|---|
| `POST /user/check` | `number` (list), `formatJid` | `{"Users": [{"Query", "IsInWhatsapp", "JID", "RemoteJID", "LID", "PhoneNumber", "VerifiedName"}]}` |
| `POST /user/avatar` | `number`, `preview` | `{"url", "id", "type", "direct_path"}` |
| `GET /user/contacts` | — | list of `{"Jid", "Found", "FirstName", "FullName", "PushName", "BusinessName"}` |
| `POST /user/profileName` | `name` | `{"success": true}` — **changes the account's profile name** |
| `POST /user/profilePicture` | `image` (URL, data URI or base64; up to 10 MB) | `{"success": true}` — **changes the account's profile picture** |

In `/user/check`, when the server answers only with the LID, `JID` and `RemoteJID` contain
the LID, and `LID` and `PhoneNumber` carry the pair (when known).

---

## 7. Numbers and recipients

- Use the number with country code, digits only: `5511999998888`.
- JIDs are also accepted: `...@s.whatsapp.net` (number), `...@g.us` (group), `...@lid`
  (hidden identifier).
- With `CHECK_USER_EXISTS=true`, before sending the service asks the server whether the
  number has an account, first as given and then with the country rule, and uses the
  number it returns:
  - **Brazil:** removes the 9th digit from mobile numbers with area code 31 and above when
    the account is old (without the 9);
  - **Mexico:** removes the "1" of mobile numbers after 52;
  - **Argentina:** removes the "9" after 54.
- The result is kept in memory for 30 min (5 min when there is no account).

---

## 8. Events (RabbitMQ and webhook)

### Delivery

- **RabbitMQ** (`rabbitmq: true` and `AMQP_URL` set): one queue per connection and
  event, created automatically (*quorum* type, durable).
  - `QUEUE_NAMING=classic`: `<connection-id>.<event in lowercase>`,
    e.g. `9ce35207-....message`, `9ce35207-....receipt`.
  - `QUEUE_NAMING=descriptive` (default): `<tenant>.<connection>.<id>.<event>` (no
    accents, lowercase, hyphens). Without a tenant (`tenant` empty): `sem-empresa`.
  - **Main queues are created with the connection** (on connect, on reconnect at
    startup and on settings change), before the first event: `message`,
    `sendmessage`, `receipt`, `connected`, `disconnected`, `loggedout`,
    `pairsuccess`, `qrcode`, `qrtimeout` and `picture` (only those of subscribed events).
    So consumers find all of them at once, on the first event. The queues of the other
    (rarer) events are created on first use.
  - **Deleting the connection deletes its queues** (see `DELETE /instances/{id}`).
- **Webhook** (`webhookUrl`): `POST` with `Content-Type: application/json` and
  `User-Agent: inova-conecta-go`, 8 s timeout. Answer `2xx`; any other response
  counts as a failure. Redirects are not followed. With the internal address protection on, a webhook on an internal address (same
  machine or private network) only works if it is allowed in the **Security** tab (or `OUTBOUND_ALLOW_NETWORKS`)
  (see [Internal addresses blocked](#internal-address-protection-ssrf)).
- **No loss:** if the destination is down, the event goes to the outbox in
  PostgreSQL and is retried **in the same order**, destination by destination, with growing
  backoff. It is only discarded after 7 days (RabbitMQ) or 24 h (webhook).

- **Independent destinations:** RabbitMQ and webhook can be on together or alone. Each connection has its own webhook
  sender, one event at a time and in order: a slow webhook does not delay RabbitMQ or other connections.
  After a restart or a lost answer the same event may arrive twice; answer fast and ignore repeats.

### Envelope

Every event has the same envelope:

```json
{
  "event": "Message",
  "instanceId": "9ce35207-e415-4518-8783-4533f25568d8",
  "instanceName": "Sales",
  "tenant": "My Company",
  "instanceToken": "<connection key, so the receiver can verify the source>",
  "state": "",
  "data": { ... }
}
```

### Subscriptions

The connection's `events`/`subscribe` field chooses what is published:

| Subscription | Events |
|---|---|
| `MESSAGE` | `Message` (received, and sent from the phone), `ButtonClick` |
| `SEND_MESSAGE` | `SendMessage` (sent through the API) |
| `READ_RECEIPT` | `Receipt` (delivered, read) |
| `CONNECTION` | `Connected`, `Disconnected`, `LoggedOut`, `ConnectFailure`, `TemporaryBan`, `PairSuccess`, `OfflineSyncCompleted`, `KeepAliveTimeout`, `KeepAliveRestored` |
| `QRCODE` | `QRCode`, `QRTimeout`, `QRSuccess` |
| `PICTURE` | `Picture` (profile/group picture change) |
| `CONTACT` | `Contact`, `PushName` |
| `PRESENCE` | `Presence` (online/offline) |
| `CHAT_PRESENCE` | `ChatPresence` ("typing..."), `Archive` |
| `CALL` | `CallOffer`, `CallAccept`, `CallTerminate`, `CallOfferNotice`, `CallRelayLatency` |
| `GROUP` | `GroupInfo`, `JoinedGroup` |
| `LABEL` | `LabelEdit`, `LabelAssociationChat`, `LabelAssociationMessage` |
| `NEWSLETTER` | `NewsletterJoin`, `NewsletterLeave` |
| `BUTTON_CLICK` | `ButtonClick` |
| `STORY` | `Story` (a story posted or deleted from the phone) |
| `VIEW_ONCE` | `ViewOnce` (notice of a view-once message, without the content) |
| `ALL` | all |

### `Message` (received message)

`data` carries `Info` (ID, chat, sender, date, whether it is a group...), `Message` (the
content, in the protocol format: `conversation`, `extendedTextMessage`,
`imageMessage`, `audioMessage`...) and `identity`:

```json
"identity": {
  "chat":   { "lid": "10000000000001@lid", "phone": "5511999998888@s.whatsapp.net" },
  "sender": { "lid": "10000000000001@lid", "phone": "5511999998888@s.whatsapp.net" }
}
```

- `identity` **always carries the LID and the number** when the service knows the pair;
  whatever is unknown comes empty.
- In groups, `groupData` (group name) also comes and, when the message is a reply,
  `quoted`.
- Media is **not** downloaded: `url`, `directPath` and `mediaKey` in the message allow
  downloading and decrypting it. Thumbnails are removed to keep the event light.
- An edit arrives as a `protocolMessage` of type `MESSAGE_EDIT` with the new content in
  `editedMessage`; a delete as a `protocolMessage` of type `REVOKE`.

### `ViewOnce` (view-once message)

The server does not deliver the content of view-once messages to linked devices, only a notice that one arrived. Subscribe to
`VIEW_ONCE` to receive it as a `ViewOnce` event: `data` carries `Info` (ID, chat, sender, date), `identity` and, in groups,
`groupData`, in the same format as `Message`. There is no `Message` field, and no way to know if it was a photo, a video or
audio: it can only be opened on the phone. One sent from the account's own phone may arrive with `IsFromMe: true`. If the
content ever comes, it arrives as a regular `Message`, not as `ViewOnce`.

### `Receipt` (receipt)

`data` carries `MessageIDs`, `Chat`, `Sender`, `Timestamp` and `Type`. The envelope brings the ready `state`: `Delivered`,
`Read` or `ReadSelf` (read on another device of the same account). Other receipts, such as "audio played", are not published.

### `QRCode`

`data` carries the QR as an image (data URI) and as text, the QR number (`count`) and the
limit (`maxCount`). After the last one without a scan comes `QRTimeout`.

### Chat history import

The messaging server only sends the history at **pairing** (scanning the QR or typing the
code), and how far back it goes **is decided by the phone**; the connection only asks for a
limit in days. With the request saved (`history` in `POST /instance/connect`):

1. at pairing, the service asks the phone for the full history of the days in the period
   (only in this connection's pairing package);
2. on each history package, it filters the messages of the period (no status, no channels,
   no service-notice chat `0@s.whatsapp.net` and no `@bot` accounts; groups only if requested)
   and sends them in batches of up to 50, oldest first;
3. at the end it deletes the request (an import applies to one pairing).

The old `HISTORY_SYNC` event (raw history package) was removed: the subscription is accepted and ignored.

**Webhook only, never RabbitMQ**, regardless of the subscribed events (requires
the connection's `webhookUrl`). Events:

| Event | `data` |
|---|---|
| `HistoryImport` | `{"status": "started", "from", "to", "groups"}` at pairing; `{"status": "done", "messages", "chunks"}` at the end; `{"status": "cancelled", ...}` if cancelled |
| `HistoryContacts` | `{"items": [{"phone", "lid", "name"}]}`, batches of up to 500: the name the phone has for each imported chat (address book, then profile name, then business name; without a name it is left out). Sent right after `done` and again 2 min later (address book names arrive after the messages). `phone`/`lid` may be empty |
| `HistoryMessages` | `{"items": [...], "syncType", "chunkOrder", "progress"}`: each item has **the same format as the `data` of the `Message` event** (with `Info`, `Message` and `identity`) |

The end is sent when the full history (100%) arrives or after 5 min without a new package
(also when the phone sends nothing for the period: `messages: 0`). Old media
may no longer download (the links expire). Metric: `inova_conecta_history_messages_total`.

#### Cancel the import

`DELETE /instance/history` (connection key), no body. Deletes the request and, if the
import is running, stops sending batches (even in the middle of a package) and notifies
the webhook with `HistoryImport` `{"status": "cancelled", "messages", "chunks"}`.
Batches already sent are not taken back: the receiver decides what to do with them.

```json
{ "data": { "cancelled": true, "wasRunning": true }, "message": "success" }
```

`wasRunning: false`: no import was running (only the request, if any, was deleted).

### `InstanceUpdated` (connection settings changed)

So that whoever keeps a copy of the settings stays up to date (e.g. a change made directly in the
panel). Sent **only via webhook**, with no subscription needed, every time one of these routes saves
an **actual** change (no change, nothing is sent):

| Route | `source` |
|---|---|
| `PUT /instances/{id}/name`, `PUT /instances/{id}/settings`, `PUT /instances/{id}/proxy`, `POST /instances/{id}/token` (panel, MCP, global key) | `inova` |
| `POST /instance/connect`, `PUT /instance/{id}/advanced-settings` (Evolution Go format) | `evolution` |

```json
{
  "event": "InstanceUpdated",
  "instanceId": "9ce35207-...", "instanceName": "sales", "tenant": "My Company",
  "instanceToken": "connection-key",
  "data": {
    "source": "inova",
    "changed": ["events", "alwaysOnline"],
    "name": "sales", "tenant": "My Company",
    "settings": { "webhookUrl": "...", "events": ["MESSAGE", "QRCODE"], "rabbitmq": true,
                  "alwaysOnline": true, "rejectCall": true, "msgRejectCall": "...",
                  "readMessages": false, "ignoreGroups": false, "ignoreStatus": true },
    "proxy": { "protocol": "http", "host": "proxy.example.com", "port": "3128", "username": "", "hasPassword": false }
  }
}
```

- `changed`: names of the fields that changed (`name`, `tenant`, `webhookUrl`, `events`, `rabbitmq`,
  `alwaysOnline`, `rejectCall`, `msgRejectCall`, `readMessages`, `ignoreGroups`, `ignoreStatus`,
  `proxy`, `token`); `settings` and `proxy` already hold the new values (the proxy password is never sent).
- **Key change** (`changed` contains `token`): the notice is signed with the **old** key (the one the
  receiver knows) and carries the new one in `data.token`.
- Webhook changed: the notice goes to the **new** one; webhook removed: it goes to the **old** one (telling
  it that it will no longer receive events).

### Number health

An estimate of how risky the number's behavior looks, computed every 5 minutes and compared with what is normal **for that number**.
It only shows and alerts: it never holds or changes a message. `GET /instances/{id}/health` returns the `level` (`learning`,
`green`, `yellow` or `red`), the reasons with what to do (`signals`), the counts (`numbers`) and the last 30 days (`days`).
`GET /instances` brings the same level in the `health` field.

```json
{
  "level": "yellow", "since": "2026-12-22T10:00:00-03:00", "checkedAt": "2026-12-22T10:05:00-03:00", "newConnection": false,
  "signals": [{ "id": "undelivered", "level": "yellow", "value": 0.38, "normal": 0.09, "text": "...", "hint": "..." }],
  "numbers": { "sent": 100, "undelivered": 38, "normalUndelivered": 0.09, "newContacts": 12, "normalNewContacts": 10,
    "called": 60, "replied": 21, "sameText": 4, "perMinute": 2 },
  "days": [{ "day": "2026-12-22", "sent": 100, "undelivered": 38, "newContacts": 12, "replied": 5 }]
}
```

`text` and `hint` come in the language of `Accept-Language`. While learning, `learningUntil` says until when. `level` is empty when the
connection has no number yet.

| Signal | Yellow | Red |
|---|---|---|
| `undelivered`: not delivered within 6 h (at least 30 messages) | over 25% and twice the normal | over 50% and twice the normal |
| `new_contacts`: new contacts messaged in 24 h | 30 and 3x the normal | 100 and 5x the normal |
| `replies`: new contacts who reply within 48 h (at least 30) | under 10% | – |
| `same_text`: people who got the same content in 1 h | 50 | 200 |
| `speed`: people per minute, 5 minutes in a row | 20 | – |
| `banned`: temporary ban | – | for 3 days |

- Three yellows make a red. These limits are our own starting point: WhatsApp does not publish its limits.
- In the first **7 days** the level is `learning` and only `banned` and `same_text` count. Connections less than **14 days** old use half of the quantity limits.
- `same_text` and `speed` ignore people who wrote in the last 24 hours, so greetings and support replies do not count. They stay for 24 hours.
- The level gets worse right away and better only after 1 hour. While offline, it is kept for up to 24 hours.
- Counts what the API sends to people. Groups, stories, edits, reactions and what is typed on the phone are left out.
- Contacts in the phone's address book are not new. Pairing another number starts over.
- Stored: daily counts (90 days) and a scrambled code of each contact (180 days without a conversation). Never the text.
- It is an estimate: nobody is told who blocked or reported the number, and green does not guarantee there will be no ban.

### Alerts

A message by **Telegram**, **e-mail** (SMTP) and/or **webhook**, set in the panel (Alerts tab) or through the API:

| When | Alert |
|---|---|
| A connection is offline and does not come back | after `waitMinutes` (default 5) |
| Logged out of the phone, temporary ban, same session opened elsewhere | immediately |
| It came back after an alert | immediately, with how long it was offline (`recovered`) |
| A backup failed or did not reach S3 | immediately (`backups`) |
| A number's [health](#number-health) turned yellow or red, or is back to normal | at the next check, every 5 minutes (`health`) |

- Disconnecting through the panel or the API, waiting for a QR, a service restart shorter than the wait and a server move do not alert.
- Several drops together become one message. The same problem is reported once.
- An alert that could not be sent (e.g. the server itself lost internet) waits in the database and is retried for 24 hours.
- All connections alert, including new ones; `muted` lists the exceptions.
- If the whole server goes down, it cannot alert: use an external monitor on `GET /health`.
- The bot token and the e-mail password are encrypted in the database and never returned.

Body of `PUT /server/alerts` (always send the whole configuration):

```json
{
  "serverName": "VPS 1", "waitMinutes": 5, "recovered": true, "backups": true, "health": true,
  "lang": "en", "muted": [],
  "telegram": { "enabled": true, "chatId": "-1001234567890" }, "telegramToken": "<bot-token>",
  "webhook": { "enabled": false, "url": "" },
  "email": { "enabled": false, "host": "smtp.example.com", "port": 465, "security": "tls",
    "user": "alerts@example.com", "from": "alerts@example.com", "to": ["team@example.com"] }, "emailPassword": ""
}
```

`waitMinutes` goes from 1 to 1440, `lang` (`pt-BR` or `en`) is the language of the messages, `muted` takes connection IDs and `security` is
`tls`, `starttls` or `none`. Empty `telegramToken` and `emailPassword` keep the saved ones; `GET` only says whether they exist
(`hasToken`, `hasPassword`). `POST /server/alerts/test` takes the same body plus `"channel": "telegram"`, `"email"` or `"webhook"`.

The webhook receives a JSON POST. `text` and `content` carry the ready message, so a Slack or Discord webhook address works directly:

```json
{
  "event": "alert", "type": "connections", "server": "VPS 1", "at": "2026-12-22T10:05:00-03:00",
  "subject": "[VPS 1] Connection problem: sales", "text": "...", "content": "...",
  "items": [{ "kind": "down", "instanceId": "9ce35207-...", "instanceName": "sales", "tenant": "My Company",
    "number": "5511999998888", "reason": "", "since": "2026-12-22T10:00:00-03:00", "offlineSeconds": 300 }]
}
```

`type`: `connections`, `health`, `backup` or `test`. `kind`: `down`, `logged_out`, `banned`, `replaced`, `recovered`, `backup_error`, `health_yellow`, `health_red` or `health_green`.

### Backups

A copy of the whole database (connections, session keys, settings), made without stopping the connections. The `.icb` file is
compressed and **encrypted with `TOKEN_ENCRYPTION_KEY`**: without that key, nobody opens it. How to use it, restore it and change
servers without scanning the QRs again: [production guide](production.md#backup-and-restore).

- Automatic every day at 03:00 (time zone in `TZ`), keeping 7 daily and 4 weekly. Manual ones stay until deleted.
- Stored in `BACKUP_DIR` and, optionally, on any S3-compatible storage.
- Restoring requires the same version of Inova Conecta Go that made the backup.
- **Never open the same connections on two servers.** The copy made with `move: true` stops them on the old one for this reason.

Body of `PUT /server/backups/settings` (`daily` 1 to 60, `weekly` 0 to 52; an empty `s3SecretKey` keeps the saved one):

```json
{ "enabled": true, "time": "03:00", "daily": 7, "weekly": 4,
  "s3": { "enabled": true, "endpoint": "https://s3.example.com", "region": "", "bucket": "backups", "folder": "conecta", "accessKey": "<access-key>" },
  "s3SecretKey": "<secret-key>" }
```

Restoring takes two calls: `POST /server/backups/restore` checks the file and shows what is in it, and
`POST /server/backups/restore/confirm` restores it. For a backup from another server, send its `TOKEN_ENCRYPTION_KEY` in the
`X-Backup-Key` header of the first one (`422` = missing or wrong key, `409` = made by another version).

```bash
curl -X POST http://localhost:8095/server/backups/restore -H "apikey: $GLOBAL_API_KEY" \
  -H "Content-Type: application/octet-stream" --data-binary @auto-20261222-030000.icb
curl -X POST http://localhost:8095/server/backups/restore/confirm -H "apikey: $GLOBAL_API_KEY"
```

### Failed-attempt limit

Every wrong key (`401` response to a request that sent a key) counts against the client's IP: native API,
compatible API, MCP and `/metrics`. When an IP reaches **`maxFailures` wrong keys within 1 minute** (default
**10**), it is **blocked for `blockSeconds`** (default **15 minutes**): every call answers `429` with the
`Retry-After` header, even with the right key. Requests without a key do not count.

- **Configure** in the panel (**Security** tab) or with `PUT /server/security`: the number of attempts
  (0 turns blocking off) and the block time (presets of 2 min, 10 min, 15 min and 1 hour, or any value from 1
  minute to 7 days). Saved in the database; takes effect immediately.
- **Unblock** an IP in the **Security** tab or with `DELETE /server/security/blocked/{ip}` (e.g. your own system
  had an old key and got blocked). Blocks are kept in memory, so a restart also clears them.
- **Never block** trusted IPs (e.g. the server of the system that uses the API): `allowIPs` in the same
  screen. The panel shows your IP as the server sees it, with a button to allow it.
- `/health` and the panel files keep opening for a blocked IP; its API calls stay blocked. If your own
  browser gets blocked, unblock it from another IP or wait for the time to pass.
- **Behind a proxy** (HAProxy, Nginx, Caddy), set `TRUSTED_PROXIES` to its IP. Otherwise every client shows
  up with the proxy's IP and one block would hit everyone. The `X-Forwarded-For` / `X-Real-IP` headers are
  only trusted when the connection comes from those proxies.

### Internal address protection (SSRF)

Some features make the **server** fetch an address that comes from the API: media by URL (`/send/media`,
sticker, button and carousel images), link preview, profile picture and **webhook** (including **Test
webhook** and the diagnostics check). With the protection **on**, none of them reaches the **internal
network**: a key holder cannot use the server to read internal services (e.g. the cloud metadata address
`169.254.169.254` or the RabbitMQ management port) and send them out as a message.

- **Off by default:** a new installation comes with the protection **off**, so everything works on the
  first run (including a webhook on the same machine or private network). **In production, turn it on**:
  panel, **Security** tab > **Internal addresses (SSRF)** > **Turn protection on**, or `PUT /server/security`
  with `outboundEnabled: true`. `OUTBOUND_PROTECTION=true` turns it on from the start (initial value,
  while nothing was saved in the panel).
- **Blocked when on:** loopback (`127.0.0.0/8`, `::1`), private networks (`10/8`, `172.16/12`,
  `192.168/16`, `fc00::/7`), link-local (`169.254/16`, `fe80::/10`), CGNAT (`100.64/10`), multicast,
  reserved and documentation ranges and NAT64.
- **How:** the check runs on the IP **already resolved by DNS**, right before each connection. So it
  also applies to **every redirect** (each one opens a new connection) and to DNS that changes the IP
  between the lookup and the connection. `HTTP_PROXY` variables are ignored for these requests.
- **Allowing a trusted destination:** before turning it on, allow what must stay reachable, e.g. the
  system that receives the webhook on the internal network: panel (**Security** tab > **Internal
  addresses**) or `PUT /server/security` (`outboundAllow`). It takes effect **immediately, without a
  restart**, and is saved in the database. `OUTBOUND_ALLOW_NETWORKS` only gives the initial value (while
  nothing was saved in the panel); an invalid value there stops the service at startup with a message saying
  which item is wrong. Allow only what is needed.
- **When something is blocked:** media sending fails with `internal address blocked`, the webhook event
  waits in the outbox (diagnostics show **Internal address blocked** with what to do) and **Test webhook**
  returns the same message.

### RabbitMQ queue limit

If a queue's consumer stops (e.g. the consuming system is down), messages pile up in RabbitMQ
until memory or disk runs out. The limit prevents this: **each queue keeps at most N messages** and,
beyond that, RabbitMQ **drops only the oldest ones** (the queue is never emptied).

- **Where to configure:** panel, **Server** tab > *RabbitMQ queue limit*, or
  `PUT /server/settings` with `{"queueMaxLength": 15000}` (from 0 to 10,000,000; **0 removes the limit**).
  Saved in the database; `QUEUE_MAX_LENGTH` only gives the initial value.
- **How it works:** a RabbitMQ **policy** named `inova-conecta-limite-filas`
  (`pattern: ".*"`, `apply-to: queues`, `max-length: N`, `overflow: drop-head`, priority 0), written
  through the management API (port 15672). It applies to **all queues of the vhost**, including existing
  ones, and changes immediately, **without recreating queues**. Your own policy with a higher priority wins over ours.
  If RabbitMQ is down at startup, the service retries every minute; through the
  `PUT`, if RabbitMQ does not accept it, it answers **502** and nothing changes.
- **Alert:** every minute the service checks the queues. A queue with messages **equal to or above the
  limit** is dropping the oldest ones: it shows up in `GET /server/status` (`queueLimit.atLimit`),
  in a warning on the panel's Dashboard and Server tab, in the log (`WARN`, once every 10 min per queue)
  and in the metrics `inova_conecta_queue_max_length` and `inova_conecta_queues_at_limit`.

```json
"queueLimit": {
  "limit": 15000, "applied": true, "checkedAt": "2026-12-15T13:40:00-03:00",
  "atLimit": [{ "name": "my-company.sales.9ce35207.message", "messages": 15000 }]
}
```

A queue at the limit almost always means a **stopped or slow consumer**: check the consumer before
raising the number.

---

## 9. Errors

| Code | When |
|---|---|
| `400` | Invalid body, missing required field, invalid number, invalid media or button type. |
| `401` | Missing key, or no access to that route/connection. |
| `404` | Connection not found. |
| `409` | Key already used by another connection; connection not connected or not waiting for pairing (native API). |
| `413` | Media larger than `MEDIA_MAX_MB`. |
| `429` | Too many wrong keys from this IP: it is [blocked for a while](#failed-attempt-limit) (`Retry-After` header with the seconds left). |
| `500` | Send failure (compatible API: the real error text of the messaging library, e.g. `server returned error 479`), connection without an active session (compatible API: `no active session found`) or an unexpected internal failure (generic message). |
| `501` | Unsupported feature (`/send/list`). |
| `504` | Timeout. |

Error body, in both APIs: `{"error": "message"}`. Unexpected internal failures answer `500` with a generic
message (`internal error`); the detail goes only to the server log. Exception: message **send** failures on
the compatible API (`/send/*`, reaction, delete, edit) return the real error text, as Evolution Go does. In the native API, the message follows
`Accept-Language` (see [Language of the responses](#language-of-the-responses)).

---

## 10. Limits and behavior

- **Media:** up to `MEDIA_MAX_MB` (default 100 MB).
  - **Photo:** JPEG and PNG are sent as they are; WebP and GIF become JPEG; sent with width,
    height and thumbnail.
  - **Video:** MP4/MOV only; with ffmpeg, sent with duration, size and thumbnail.
  - **Audio:** always as a voice note (ogg/opus) with duration and waveform;
    without ffmpeg, only ogg/opus is accepted.
  - **Document:** the type comes from the declared one, then the extension, then the content.
    No PDF page thumbnail.
- **Buttons and carousel:** sent in the format the messaging server accepts today
  (native flow). Tested on iPhone: they show up, and taps come back as events.
- **List (`/send/list`): not supported.** No list format shows up on
  iPhone: the new list is delivered but not displayed, and the old one is rejected by the
  server. The route answers `501`. Use up to 3 buttons or a numbered text menu.
- **Poll votes:** decrypted automatically. The `Message` event keeps the original `pollUpdateMessage` and
  gains `data.pollVote` = `{ pollMessageId, pollName, selectedOptions[], selectedHashes[], known }`
  (`selectedOptions` empty = vote removed). To translate the vote, the options of each poll sent or received
  are kept for 30 days; a poll older than that (or created before the connection existed) comes with
  `known: false` and only the hashes (SHA-256 of each option text).
- **Groups:** sending to `...@g.us` works with the same routes; `mentionAll`
  mentions everyone.
- **Channels (newsletter):** sending is not supported yet.
- **Profile:** `/user/profileName` and `/user/profilePicture` change the real profile of the
  connected account.

---

## 11. Web panel

Open `http://<server>:8095/painel/` (the root `/` redirects there). Tab navigation at the
top (**Home**, **Connections**, **Server**, **Security**, **Alerts**, **Backup**, **Logs**, **Explore API**, **Reference**) and an **account menu**
(server, light/dark/system appearance, language and sign out). The panel guide is in [panel.md](panel.md).

**Language:** the panel is in **Brazilian Portuguese** and **English**. Choose it on the sign-in
screen or in the account menu (flag before the name); the screen switches right away. The choice
is kept in the browser; on the first visit the browser's language decides. The panel sends
`Accept-Language` to the API, so the diagnostics and the error messages also come in that language.

### Welcome screen, contact email and heartbeat

**Welcome screen (optional email).** The first time the panel is opened on an installation, it shows a
**Welcome** screen with an optional email field ("We only use it to send you project news") and a
**Skip** button. Then it goes to the sign-in screen and never shows the welcome screen again on that installation.

- What the installation stores (table `ic_settings`, key `contact_email`): one of three states:
  `pending` (nobody answered yet), `skipped` or `saved` (with the email).
- **Skipped:** the panel goes straight to the sign-in screen from then on. After signing in, a small box at the
  bottom of the panel (**News? Enter your email**) still offers the field, with no pop-up. Typing an
  email there saves it right away and replaces "skipped".
- **Saved:** nothing asks for an email on that installation again. A new installation (another
  database) starts from scratch.
- The open routes (`/setup/email`) only tell the state, never the email, and only accept an answer
  **once**. After that, only the global key changes it (`PUT /server/email`, only while there is no saved email).

**Heartbeat.** The service sends an anonymous signal in the background to the project license
server (`https://telemetria.inovaweb.com.br/heartbeat.php`):
the first one **30 seconds** after it starts, then **every hour**. It never blocks anything; a failure only
goes to the log (`falha no sinal de vida`) and it tries again on the next one. It is always sent: there is no setting to turn it off.

What goes in the signal:

| Field | What it is |
|---|---|
| `installId` | Random code of the installation (UUID v4), created once and kept in `ic_settings` (`install_id`). It does not come from the machine, the IP or any connection. |
| `version` | Inova Conecta Go version. |
| `email` | Only while the saved email has not been confirmed by the server. Goes once; if the server does not confirm, it goes again on the next signal. |
| `sentAt` | Time of the signal (UTC, RFC 3339). |

Nothing else is sent: no IP field, connection name, number, message or key.

**Server format (for whoever builds the receiver).** `POST` to the address above with
`Content-Type: application/json` and `User-Agent: inova-conecta-go/<version>`:

```json
{"installId":"c75ed2cf-5937-407e-9797-fbeede83c954","version":"1.3.2","email":"you@company.com","sentAt":"2026-12-18T02:40:35Z"}
```

Expected answer: **HTTP 200** with JSON

```json
{"ok": true, "emailReceived": true}
```

- `ok: true` = signal received. Any other status, or a body out of this format, counts as a failure (log only).
- `emailReceived: true` = the email was stored; only then does the installation mark it as sent and stop
  sending it. Answer `false` (or leave it out) when there was no email or it was not stored.
- The service waits up to 15 s, does not follow redirects and reads at most 64 KB of the answer. Use `https://`.
- The same `installId` repeats on every signal: use it as the key (one row per installation, update `version` and
  last seen).

The panel shows the state with `GET /server/email` (global key): `state`, `email`, `sent`, `sentAt`, `installId`,
`heartbeatEnabled`, `lastHeartbeat` and `lastError`.

### Real-time panel and new version

- **Real time:** the panel opens `GET /server/events` (SSE, read with `fetch` so it can send the key)
  and, on every change to a connection (created, deleted, status, settings, proxy, key), coming from the
  panel, the API, MCP or the connection itself, reloads Home, the Connections list and the open
  connection right away. If the channel drops (e.g. service restarting), it retries on its own (1 s up to 30 s) and
  reloads everything when it comes back. Periodic polling (15 s) is only a fallback.
- **New version without Shift+F5:** `index.html` is served with `Cache-Control: no-store` (never cached)
  and the `assets/` files (hashed names) with `immutable` (cached forever, since they never
  change). The open panel checks `panel` in `GET /health` every 60 s, when returning to the tab and when
  the channel reconnects: if it changed, a hidden tab reloads on its own and a visible one shows the notice
  **A new version of the panel is available · Update now**.
- The panel's API calls use `cache: no-store` (never a response cached by the browser).

- **Sign in:** API URL and the `GLOBAL_API_KEY`. The key is kept only in the browser tab
  (`sessionStorage`) and goes in the `apikey` header of each call; closing the tab signs out.
- **Home:** total connections, connected, waiting for pairing and with problems;
  **server** card (version, uptime, RabbitMQ, waiting events, ffmpeg, MCP);
  short list and shortcuts.
- **Logs:** live server records (no secrets), filtered by connection,
  level, period and text; click a record to see the details.
- **Connections:** on open, no connection is selected (the middle shows "Select a connection").
  The list on the left has its own scroll (handles hundreds of connections; only the list scrolls, search and
  filters stay fixed), with search and filters All / Online / Stopped; the details of the selected
  connection are on the right, with the sections:
  - **Overview:** number, profile, tenant, webhook, RabbitMQ, creation date and the
    key (show, copy, generate a new one);
  - **Diagnostics:** the connection checklist with what to do, **Reconnect**,
    **Test webhook** and **Clear** (deletes the connection's history and logs) buttons, status history and latest logs, each with its own scroll;
  - **Connect:** QR code (up to 4, with "QR x of 4") or pairing code; goes back
    to the overview on its own when connected;
  - **Events:** webhook URL, RabbitMQ, tenant and what to send;
  - **Options:** always online, reject calls (with a message), mark as read,
    ignore groups and status;
  - **Proxy;**
  - **Test** (with the connection online): text, buttons (1 or 3 reply buttons, copy, link,
    call, Pix, grouped actions) and carousel, using the connection's own key;
  - **Danger zone:** disconnect, log out of the device and delete, with confirmation.
- **New connection:** name, tenant, key (optional) and proxy (optional); the key is shown
  on creation and "Connect now" opens the Connect section directly.
- **Explore API:** request bar (route, connection for `{id}` and key) with keyboard route
  search (**Ctrl+K**); body and response side by side (status and time);
  history of the latest calls; copies the `curl` command.
- **Reference:** route index, explanation of each one (who may call it, parameters,
  body fields) and ready-made examples in **cURL, JavaScript and Python** with the response;
  the **OpenAPI** file to download, in English (`/painel/openapi.json`) or Portuguese
  (`/painel/openapi.pt-BR.json`), importable into Swagger, Postman or Insomnia. The panel
  shows the one of the chosen language.

Panel hosted at **another address**: allow that address in `CORS_ORIGINS`.
The panel only uses the API; everything it does can be done through the API.

**No chat or message history (by design):** Inova Conecta Go does not store
or show conversations. Received and sent messages are forwarded immediately via
[webhook and RabbitMQ](#8-events-rabbitmq-and-webhook), as in Evolution Go; storing and
showing conversations is the job of the system that consumes the API.

---

## 12. MCP (AI operating the server)

Inova Conecta Go has an **MCP** (Model Context Protocol) server at `/mcp`. With it,
an AI (Claude Code, Claude Desktop or another MCP client) can view, diagnose and
operate the connections: the same things the panel does.

### Turning it on

From the panel: **Server** tab, at the top, next to Connections (MCP section). There are two
switches, **Enable MCP** and **Read only**, which take effect immediately, without a restart. The choice is
saved in the database (`ic_settings` table) and keeps working after a restart.

Through the API (global key):

```bash
curl http://localhost:8095/server/settings -H "apikey: $GLOBAL_API_KEY"
curl -X PUT http://localhost:8095/server/settings -H "apikey: $GLOBAL_API_KEY" \
  -H "Content-Type: application/json" -d '{"mcpEnabled": true, "mcpReadOnly": false}'
```

`MCP_ENABLED` and `MCP_READONLY` in the environment only give the **initial value** (while nobody
has changed it in the panel). When off, `/mcp` answers `503` ("o MCP está desligado neste servidor",
i.e. MCP is turned off on this server).

Transport: **Streamable HTTP**, stateless (each call is independent).

### Authentication

In the `Authorization: Bearer <key>` header (or `apikey`):

- **MCP key** (full access): the MCP's **own** key, separate from the global key. Generate it in
  the panel (**Server** tab > **MCP key**) or with `POST /server/mcp-key`; it starts with `icmcp_`
  and is shown **only once**. If it leaks (e.g. pasted into a chat with an AI), revoke it or generate
  another one: it stops working right away, **without restarting and without affecting the API**.
  Only its hash is stored.
- **a connection key:** the AI only sees and operates that connection (good for giving limited
  access). Server-wide tools (status, outbox, create) are refused.
- **The global key does NOT work on MCP** (`401` with a message saying to use the MCP key). This
  keeps the key that controls everything out of AI conversations.

The tools call the API itself internally: with a connection key, using that key; with the MCP key,
using the global key, which never leaves the server. The same validations and limits apply.
**Keys never appear in responses** (`"token": "***"`), and the logs are already free of secrets.
The audit log records the caller as `chave do MCP` (MCP key) or `chave da conexão <name>`.

### Connecting Claude

Claude Code (command line):

```bash
claude mcp add --transport http inova-conecta https://api.your-domain.com/mcp \
  --header "Authorization: Bearer <MCP_KEY>"
```

Or in the project's `.mcp.json` file (keep the key in an environment variable, never in the file):

```json
{
  "mcpServers": {
    "inova-conecta": {
      "type": "http",
      "url": "https://api.your-domain.com/mcp",
      "headers": { "Authorization": "Bearer ${INOVA_CONECTA_MCP_KEY}" }
    }
  }
}
```

### Tools

Tool names and parameters are in Portuguese. The tools accept the connection by **name or ID**
(`conexao`). With a connection key, the field may be left empty.

| Tool | Kind | What it does |
|---|---|---|
| `status_servidor` | read | Version, uptime, connections by status, RabbitMQ, waiting events (MCP key only). |
| `listar_conexoes` | read | Connections with status, number, profile and settings. |
| `ver_conexao` | read | Data of one connection. |
| `diagnosticar_conexao` | read | The [checklist](#diagnostics-and-operations) with what to do, history and recent logs. **Start here.** |
| `limpar_diagnostico` | change | Deletes the connection's status history and in-memory logs (does not touch the connection). |
| `ver_historico` | read | Status changes in the last 7 days. |
| `ver_logs` | read | Logs filtered by connection, level, text and period. |
| `ver_fila_saida` | read | Waiting events per destination, with the last error (MCP key only). |
| `ver_qr` | read | Current QR text and "x of 4" (to scan it, open the panel). |
| `conferir_numeros` | read | Checks whether numbers have an account (correct number with/without the 9th digit, and LID). |
| `ver_recursos` | read | CPU, memory and disk: of the service, the container (Docker limits) and the machine (MCP key only). |
| `ver_filas_rabbitmq` | read | RabbitMQ queues: messages (total, ready, unacknowledged), consumers, state and per-queue limit (MCP key only). |
| `ver_configuracoes_servidor` | read | MCP on/read-only and queue limit (MCP key only). |
| `ver_auditoria_mcp` | read | Everything the AI did through MCP, with a filter (MCP key only). |
| `ver_saude_numero` | read | [Number health](#number-health): level, reasons with what to do, counts and the last 30 days. |
| `ver_catalogo` | read | WhatsApp Business catalog of the connected account, in pages (`limite`, `apos`). |
| `ver_alertas` | read | [Alert](#alerts) settings, last delivery of each channel and how many are waiting (MCP key only; passwords and the webhook path are hidden). |
| `listar_backups` | read | [Backups](#backups), settings and last result; `incluirS3` also queries S3 (MCP key only). |
| `criar_conexao` | change | Creates a connection (MCP key only; its key is not shown). |
| `alterar_configuracoes` | change | Changes only the given fields: tenant, webhook, events, RabbitMQ, always online, reject calls (and message), mark as read, ignore groups and status. |
| `renomear_conexao` | change | Changes the connection name (`novoNome`) without disconnecting. |
| `alterar_proxy` | change | Saves or removes (empty host) the proxy. |
| `conectar` | change | Opens the connection; without a session, generates a QR or pairing code (with `telefone`). |
| `desconectar` | change | Turns off keeping the session. |
| `reconectar` | change | Drops and reopens. |
| `testar_webhook` | change | Sends a test event to the webhook and shows the response. |
| `enviar_mensagem_teste` | change | Sends a test text (only to a number given by the user). |
| `alterar_configuracoes_servidor` | change | Changes the per-queue RabbitMQ message limit (`limiteFilas`, 0 = no limit). It does **not** turn MCP or read-only on/off: that is panel-only (MCP key only). |
| `alterar_alertas` | change | Wait time, what to alert, channels on/off, and muted connections (`silenciar`, `reativar`). Tokens, passwords and destinations are panel-only (MCP key only). |
| `testar_alerta` | change | Sends a test alert through a channel already set up in the panel (MCP key only). |
| `fazer_backup` | change | Makes a backup now, without stopping the connections (MCP key only). |
| `alterar_backup` | change | Automatic backup: on/off, time, how many to keep and S3 on/off. The S3 address and keys are panel-only (MCP key only). |
| `gerar_nova_chave` | **destructive** | Replaces the connection key (the old one stops working). |
| `sair_do_aparelho` | **destructive** | Logs out of the device and deletes the session (must pair again). |
| `apagar_conexao` | **destructive** | Deletes the connection, the session and the key. |
| `esvaziar_fila` | **destructive** | Deletes the ready messages of **one** RabbitMQ queue (the queue stays; MCP key only). |
| `reiniciar_servico` | **destructive** | Restarts the service: it shuts down and Docker starts it again; connections come back on their own (MCP key only). There is **no** version rollback through MCP (it would require controlling the machine's Docker). |
| `postar_story` | **confirmation** | Posts a story that the account contacts see for 24 h: text, photo, video or audio (by http(s) address). The code is valid only for that content. |
| `apagar_story` | **confirmation** | Deletes a story for everyone, by its ID. |
| `apagar_backup` | **confirmation** | Deletes a backup from the server and from S3 (MCP key only). |
| `retomar_conexoes` | **confirmation** | Reopens the connections paused for a server move. Never with them already open on the new server (MCP key only). |

**Panel-only on purpose:** downloading a backup (it holds the WhatsApp sessions), restoring and moving to another server.

With `MCP_READONLY=true` only the read tools exist.

### Confirming actions

The actions that cannot be undone or that reach the contacts (`gerar_nova_chave`, `sair_do_aparelho`, `apagar_conexao`, `esvaziar_fila`, `reiniciar_servico`, `postar_story`, `apagar_story`, `apagar_backup`, `retomar_conexoes`) work in **two steps**, and confirmation happens **only in the conversation with the AI** (there is no panel step):

1. The first call **does nothing**: it returns a summary of the action and its target and a **code** such as `B9AD-D217`, valid for **2 minutes**.
2. The AI shows the summary to the user and, only with their authorization, calls again with
   `confirmacao` = the code. The code is valid **once**, only for the same tool, the
   same target (connection, queue or server) and the same key.

In addition, the tools are marked in the protocol as **destructive** (`destructiveHint`)
and the read ones as **read-only** (`readOnlyHint`), so the client asks for approval.

### Audit

Every action done through MCP (including the confirmation request) is recorded:

- **in the database** (`ic_mcp_audit` table, **90 days**): when, tool, target (connection or queue),
  who called (`chave global` = global key, or `chave da conexão <name>` = connection key, never the key itself) and result. Query:
  `GET /server/mcp-audit?limit=&q=`, the `ver_auditoria_mcp` tool and the panel, **Server** tab >
  **AI actions (MCP)**;
- **in the log** as `ação do MCP` (`origem=mcp`): it shows in `GET /logs`, in the panel (Logs) and in the diagnostics.
