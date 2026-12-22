# Changelog

All notable changes to Inova Conecta Go. Details and how-tos in the
[security guide](docs/security.md) and in [docs/api.md](docs/api.md).

## Unreleased

### Changed
- **Recommended RabbitMQ settings** in `deploy/rabbitmq.conf`: `max_channels_per_connection = 2048`
  (RabbitMQ 4.4 defaults to 256, and consumers that open one channel per queue, such as InovaWeb, stop
  receiving events at about 25 connections), `max_connections = 20000` and `tcp_listen_options.backlog = 4096`.
- **RabbitMQ memory alarm fixed:** RabbitMQ does not read the container memory limit, so the 60% alarm was
  calculated over the whole server and never fired before Docker killed the container.
  `total_memory_available_override_value` now matches `RABBITMQ_MEMORY` (default `1GB`): keep both equal.

### Docs
- New **RabbitMQ settings** section in the production guide: values and why, memory limit, one user per
  consumer, how to check and apply, symptoms.
- New **AGENTS.md** with the installation and operation rules for AI assistants.
- Keys and passwords are generated with `openssl rand -hex 32`: Base64 may produce a `/`, which breaks the
  database and RabbitMQ addresses.

## 1.1.0

### Added
- **Poll votes decrypted:** the `Message` event of a vote keeps the encrypted `pollUpdateMessage` and gains
  `data.pollVote` (`pollMessageId`, `pollName`, `selectedOptions`, `selectedHashes`, `known`). Options of every poll
  sent or received are kept for 30 days (table `ic_polls`) to translate the vote.
- **Round video (PTV) replies:** the quote of a round video sent as a reply now comes in `quoted`.
- **Welcome screen with optional email:** the first panel visit asks for an email for project news, with
  **Skip**. Skipped installations get a discreet **News? Enter your email** box in the panel footer; once an email is
  saved, nothing asks again. Routes `GET/POST /setup/email` (open, answer once) and `GET/PUT /server/email` (global key).
- **Anonymous heartbeat** (`HEARTBEAT_URL`, default: the project license server `https://telemetria.inovaweb.com.br/heartbeat.php`; `off` turns it off): random installation code + version (no IP field), first one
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
