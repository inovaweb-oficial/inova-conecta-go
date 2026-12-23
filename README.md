<div align="center">

<img src="docs/assets/banner.png" alt="Inova Conecta Go" width="100%">

**English** · **[Português (Brasil)](README.pt-BR.md)**

<br>

[![Version](https://img.shields.io/badge/version-1.3.0-10b981?style=for-the-badge)](https://github.com/inovaweb-oficial/inova-conecta-go/releases)
[![License GPL-3.0](https://img.shields.io/badge/license-GPL--3.0-0f766e?style=for-the-badge)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?style=for-the-badge&logo=go&logoColor=white)](go.mod)
[![Docker](https://img.shields.io/badge/Docker-ready-2496ED?style=for-the-badge&logo=docker&logoColor=white)](docs/docker.md)
[![Docker Hub](https://img.shields.io/badge/Docker%20Hub-image-2496ED?style=for-the-badge&logo=docker&logoColor=white)](https://hub.docker.com/r/inovaweb/inova-conecta-go)
[![Documentation](https://img.shields.io/badge/docs-api.md-14b8a6?style=for-the-badge)](docs/api.md)
[![CI](https://img.shields.io/github/actions/workflow/status/inovaweb-oficial/inova-conecta-go/ci.yml?branch=main&style=for-the-badge&label=CI)](https://github.com/inovaweb-oficial/inova-conecta-go/actions/workflows/ci.yml)
[![Website](https://img.shields.io/badge/website-conectago-10b981?style=for-the-badge)](https://conectago.inovaweb.com.br)
[![Telegram](https://img.shields.io/badge/Telegram-official%20group-26A5E4?style=for-the-badge&logo=telegram&logoColor=white)](https://t.me/+0hiBzSmp4Q04M2U5)
[![Sponsor](https://img.shields.io/badge/sponsor-%E2%9D%A4-db61a2?style=for-the-badge&logo=githubsponsors&logoColor=white)](https://github.com/sponsors/ddgrique)

**[Website](https://conectago.inovaweb.com.br)** ·
**[Telegram group](https://t.me/+0hiBzSmp4Q04M2U5)** ·
**[Docker installation](docs/docker.md)** ·
**[Docker Hub image 🐳](https://hub.docker.com/r/inovaweb/inova-conecta-go)** ·
**[Documentation](docs/api.md)** ·
**[Security](docs/security.md)** ·
**[Issues](https://github.com/inovaweb-oficial/inova-conecta-go/issues)** ·
**[Support](mailto:suporte@inovaweb.com.br)** ·
**[Sponsor ❤️](https://github.com/sponsors/ddgrique)**

</div>

---

## About

**Inova Conecta Go** is an API to connect **multi-device** messaging accounts and integrate them with any system: customer service, CRM, chatbots and automations. Each connection works as a linked device. You pair it with a QR code or a pairing code, and the connection is saved and comes back on its own when the service restarts.

It is written in **Go** on top of the [whatsmeow](https://github.com/tulir/whatsmeow) library. It ships with a **web panel**, an **MCP server** for AI, and event delivery over **webhook and RabbitMQ without losing messages**. The sending routes follow the format most used in the market, so if you already integrate with similar APIs you can switch without rewriting your system.

The project is free and open source, under the **GPL-3.0** license.

> [!NOTE]
> Independent project, not affiliated with Meta Platforms, Inc. or any messaging service. Third-party product names belong to their owners.

## Features

### Connections
- Pairing with a **QR code** or a **pairing code**, with a QR limit so it never loops.
- **Automatic reconnection** with growing backoff, and **all connections resumed** when the service starts.
- **Per-connection proxy** (HTTP, HTTPS and SOCKS5).
- **Automatic protocol version update**: if the server rejects the version, the service fetches the current one and reconnects without asking for a new QR.
- **Rename** a connection without disconnecting it.
- **Smart presence**: the account stays offline by default so **the owner's phone keeps receiving notifications**, and only shows "typing" when your system asks for it.

### Sending
- Text, image, video, document, **voice notes** (converted to ogg/opus), **stickers** (animated too), location, contact, poll and link with preview.
- **Stories (Status)**: text on a colored background, photo, video or audio, with the views reported.
- **Buttons**, **carousel** and **Pix** in the format the server accepts today.
- Reply with a **full quote**, react, **edit**, delete, mark as read and mention everyone in a group.
- **Disappearing messages** respected: the chat timer is learned and applied to what you send.
- Brazilian numbers **with or without the 9th digit**.
- **Read the WhatsApp Business catalog** of the connected account.

### Events
- **Webhook** and **RabbitMQ**, together or separately, with readable queue names: `<company>.<connection>.<id>.<event>`.
- **No event is lost**: if the destination is down, the event waits in the database and is delivered later, **in order**.
- Every person comes with **phone number and LID** (`identity`), already resolved.
- **Configuration changed notice** (`InstanceUpdated`): your system is always up to date, even when someone changes something in the panel.
- **Stories posted from the phone** and **view-once message notices**, optional.
- **Per-queue message limit** for RabbitMQ, set in the panel: if the consumer stops, each queue keeps at most N messages and drops only the oldest ones. The panel warns when a queue reaches the limit.

### Chat history import
- Brings the **history of a period** when pairing, only over webhook, in batches, with **cancellation** at any time.
- At the end, it fills in the contacts' **address book name** and **phone number**.

### Health, alerts and backup
- **Number health**: green, yellow or red per connection, from deliveries, new contacts, replies and pace, compared with what is normal **for that number**, with the reasons and what to do. It never holds a message.
- **Alerts** by Telegram, e-mail or webhook when a connection drops and does not come back, logs out or is banned, when a number's health gets worse and when a backup fails.
- **Backup**: automatic encrypted copy every day without stopping the connections, restore, and optional upload to any S3-compatible storage.
- **Move to another server without scanning the QRs again.**

### Panel, AI and operations
- **Embedded web panel** at `/painel/`: connections, QR on screen, explained events, logs, diagnostics, API **Reference** and an **Explorer** to try the routes.
- The panel updates **in real time** (SSE), and a new version shows up on its own, without a hard refresh.
- **MCP server** at `/mcp`: your AI operates and diagnoses the service remotely (connections, RabbitMQ queues, CPU/memory/disk, settings, restart), in read-only or full mode, with its **own key** (revocable in the panel without restarting; the global key does not work on MCP). Destructive actions ask for confirmation **in the conversation itself**, and everything the AI does is logged for 90 days.
- **Security tab**: failed-attempt limit with IP blocking (attempts and block time configurable, unblock button, IPs that are never blocked) and protection against internal addresses (SSRF), off by default and recommended in production, with allowed networks changed without restarting.
- Panel in **English** and **Brazilian Portuguese**.
- Production **Docker Compose** with Postgres and RabbitMQ, `/health`, **Prometheus** metrics and JSON logs.

### Stability
We started from real, recurring problems of APIs of the same kind. That is why the service:
- does not leave "zombie" connections: if the server stops answering, the connection is rebuilt on its own;
- does not create ghost QR codes after a connection is stopped or deleted;
- recovers the **first message from a new contact** by asking the phone for a copy when it cannot be decrypted;
- puts the message you send from the phone in the **right chat**;
- does not freeze with **large groups**;
- sends a periodic **usage signal** so the linked device is not removed for inactivity;
- isolates each task so an unexpected error does not take down the other connections.

## Screenshots

<table>
<tr>
<td width="50%"><img src="docs/assets/screenshots/home.png" alt="Home"><p align="center"><sub><strong>Home</strong>: connections by status and server summary</sub></p></td>
<td width="50%"><img src="docs/assets/screenshots/connections.png" alt="Connections"><p align="center"><sub><strong>Connections</strong>: list with search and filters, and the details of each connection</sub></p></td>
</tr>
<tr>
<td width="50%"><img src="docs/assets/screenshots/server.png" alt="Server"><p align="center"><sub><strong>Server</strong>: MCP with its own key, RabbitMQ queue limit and AI actions log</sub></p></td>
<td width="50%"><img src="docs/assets/screenshots/security.png" alt="Security"><p align="center"><sub><strong>Security</strong>: blocked IPs with unblock, blocking rule and internal address protection</sub></p></td>
</tr>
</table>

The panel is embedded in the binary at `/painel/`, in **English** and **Brazilian Portuguese** (flag buttons on the sign-in screen and in the account menu). It also has **Logs**, the API **Explorer** and the **Reference**. Full guide in [docs/panel.md](docs/panel.md). <sub>Screenshots with demo data.</sub>

## Ready-to-use image on Docker Hub

<table>
<tr>
<td width="120" align="center"><a href="https://hub.docker.com/r/inovaweb/inova-conecta-go"><img src="https://cdn.simpleicons.org/docker/2496ED" width="72" alt="Docker"></a></td>
<td>

**Don't want to build anything?** The official image is on Docker Hub, ready to run:

### 🐳 [hub.docker.com/r/inovaweb/inova-conecta-go](https://hub.docker.com/r/inovaweb/inova-conecta-go)

[![Docker Hub](https://img.shields.io/badge/Docker%20Hub-inovaweb%2Finova--conecta--go-2496ED?style=for-the-badge&logo=docker&logoColor=white)](https://hub.docker.com/r/inovaweb/inova-conecta-go)
[![Pulls](https://img.shields.io/docker/pulls/inovaweb/inova-conecta-go?style=for-the-badge&logo=docker&logoColor=white&color=2496ED)](https://hub.docker.com/r/inovaweb/inova-conecta-go)
[![Image size](https://img.shields.io/docker/image-size/inovaweb/inova-conecta-go/latest?style=for-the-badge&logo=docker&logoColor=white&color=2496ED)](https://hub.docker.com/r/inovaweb/inova-conecta-go/tags)

</td>
</tr>
</table>

Download the image:

```bash
docker pull inovaweb/inova-conecta-go:latest
```

Run it with your own PostgreSQL (RabbitMQ is optional):

```bash
docker run -d --name inova-conecta-go --restart unless-stopped -p 8095:8095 \
  -e DATABASE_URL="postgres://user:password@your-postgres:5432/conecta?sslmode=disable" \
  -e GLOBAL_API_KEY="$(openssl rand -hex 32)" \
  -e TOKEN_ENCRYPTION_KEY="$(openssl rand -hex 32)" \
  -v inova_conecta_backups:/backups \
  inovaweb/inova-conecta-go:latest
```

Or use it in Docker Compose, in place of `build:`:

```yaml
services:
  inova-conecta:
    image: inovaweb/inova-conecta-go:latest   # or a fixed version, e.g. :1.3.0
    restart: unless-stopped
    ports:
      - "8095:8095"
    environment:
      DATABASE_URL: postgres://user:password@postgres:5432/conecta?sslmode=disable
      GLOBAL_API_KEY: ${GLOBAL_API_KEY}             # at least 32 characters
      TOKEN_ENCRYPTION_KEY: ${TOKEN_ENCRYPTION_KEY}
      AMQP_URL: amqp://user:password@rabbitmq:5672/ # optional
    volumes:
      - backups:/backups                            # automatic backups
volumes:
  backups:
```

Then open `http://localhost:8095/painel/`. Keep the `GLOBAL_API_KEY` and the `TOKEN_ENCRYPTION_KEY` saved: the encryption key can't change after the first start. In production, pin a version tag instead of `latest`. All variables are in [Configuration](#configuration).

## Quick start

> **First time?** Follow the **[step-by-step Docker installation tutorial](docs/docker.md)**: install Docker on the VPS, download the code, generate the keys, start, check, open the panel, HTTPS, firewall, updates and backup.
>
> **Using an AI assistant to install or operate it?** Ask it to read **[AGENTS.md](AGENTS.md)** first: keys, backup and the required **[RabbitMQ settings](docs/production.md#rabbitmq-settings)**.

Requirements: **Docker 24+** with the `docker compose` plugin.

```bash
git clone https://github.com/inovaweb-oficial/inova-conecta-go.git inova-conecta-go
cd inova-conecta-go/deploy
cp .env.example .env
```

Fill in the `.env` (generate each key with `openssl rand -hex 32`, a different one for each field; do not use Base64, its `/` breaks the database address) and start:

```bash
docker compose up -d --build
docker compose ps                 # the three services must become "healthy"
curl http://localhost:8095/health # {"database":"ok","status":"ok","version":"..."}
```

Open `http://localhost:8095/painel/`, sign in with the URL and the `GLOBAL_API_KEY`, and create the first connection.

The same flow through the API:

```bash
# 1. create the connection (returns the id and the connection key)
curl -X POST http://localhost:8095/instances \
  -H "apikey: $GLOBAL_API_KEY" -H "Content-Type: application/json" \
  -d '{"name":"sales","webhookUrl":"https://my-system.example/webhook","events":["MESSAGE","CONNECTION","QRCODE"]}'

# 2. connect and get the QR as an image
curl -X POST http://localhost:8095/instances/<id>/connect -H "apikey: $GLOBAL_API_KEY"
curl http://localhost:8095/instances/<id>/qr.png -H "apikey: $GLOBAL_API_KEY" -o qr.png

# 3. send a message with the connection key
curl -X POST http://localhost:8095/send/text \
  -H "apikey: <connection-key>" -H "Content-Type: application/json" \
  -d '{"number":"5511999999999","text":"Hello!"}'
```

Firewall, backup, HTTPS, metrics and version updates are in **[docs/production.md](docs/production.md)**.

## Configuration

Main variables (the full list and default values are in [docs/api.md, section 2](docs/api.md#2-configuration)):

| Variable | What it is for |
|---|---|
| `DATABASE_URL` | Postgres (connections and session keys) |
| `GLOBAL_API_KEY` | Global key: full access to the API and the panel. **At least 32 characters** (`openssl rand -hex 32`); it does not work on MCP |
| `TOKEN_ENCRYPTION_KEY` | Encrypts each connection key in the database (do not change it after use) |
| `AMQP_URL` | RabbitMQ (optional). Without it, events go only over webhook |
| `QUEUE_MAX_LENGTH` | Initial message limit per RabbitMQ queue (0 = no limit); later changed in the panel, **Server** tab |
| `PORT` | API port (default `8095`) |
| `QUEUE_NAMING` | Queue names: `descriptive` (default) or `classic` |
| `DEVICE_NAME` | Name shown under "Linked devices" |
| `FFMPEG_PATH` | ffmpeg for voice notes, stickers and video previews (the Docker image already includes it) |
| `PANEL_ENABLED`, `MCP_ENABLED`, `MCP_READONLY` | Web panel and MCP server |
| `TRUSTED_PROXIES` | IP of the reverse proxy in front (HAProxy, Nginx, Caddy), so the service sees each client's real IP |
| `OUTBOUND_PROTECTION` | Initial state of the internal address protection (SSRF): `false` by default; turn it on in the panel, **Security** tab (recommended in production) |
| `OUTBOUND_ALLOW_NETWORKS` | Initial list of internal networks the service may call when the protection is on (e.g. a webhook on the same network); later changed in the panel |
| `BACKUP_DIR` | Backup folder (default `/backups` in the image; keep it on a volume) |
| `CORS_ORIGINS`, `METRICS_KEY`, `LOG_LEVEL`, `LOG_FORMAT` | Browser origins, `/metrics` key and logs |

**Access keys:** header `apikey: <key>` (or `Authorization: Bearer <key>`). The **global key** opens everything except MCP; a **connection key** opens only that connection; MCP uses its own **MCP key**, generated in the panel. Too many wrong keys block the IP for a while (`429`). Everything about keys, blocking, HTTPS and troubleshooting is in the **[security guide](docs/security.md)**.

## Main routes

| Route | What it does |
|---|---|
| `POST /instances` · `GET /instances` | Create and list connections |
| `GET /instances/{id}` · `DELETE /instances/{id}` | Details and deletion |
| `PUT /instances/{id}/settings` · `PUT /instances/{id}/proxy` | Webhook, events, RabbitMQ, options and proxy |
| `POST /instances/{id}/connect` · `GET /instances/{id}/qr.png` | Connect (QR or code) and show the QR |
| `POST /instances/{id}/disconnect` · `POST /instances/{id}/logout` | Stop or log out of the device |
| `POST /send/text` · `/send/media` · `/send/sticker` · `/send/location` · `/send/contact` · `/send/poll` · `/send/link` | Sending |
| `POST /send/button` · `/send/carousel` | Buttons, carousel and Pix |
| `POST /send/story` | Story (Status): text, photo, video or audio |
| `GET /instances/{id}/health` | Number health |
| `GET /instances/{id}/catalog` | WhatsApp Business catalog |
| `/server/alerts` · `/server/backups` | Alerts and backups |
| `POST /message/react` · `/edit` · `/delete` · `/markread` · `/presence` | Message actions |
| `POST /user/check` · `/user/avatar` · `GET /user/contacts` | Number exists, profile picture and contacts |
| `GET /instances/{id}/diagnostics` · `GET /logs` · `GET /metrics` | Diagnostics, logs and metrics |
| `DELETE /instance/history` | Cancel the chat history import |

The full reference, with cURL, JavaScript and Python examples, is in the panel (**Reference** tab), in [docs/api.md](docs/api.md) and in `openapi.json` (for Swagger, Postman or Insomnia). Events are described in [docs/events.md](docs/events.md).

## Project structure

```
inova-conecta-go/
├── cmd/inova-conecta-go/   # binary entry point
├── internal/
│   ├── session/            # connections: pairing, reconnection, events, import
│   ├── httpapi/            # native API (/instances, diagnostics, metrics)
│   ├── compat/             # sending and connection routes in the market format
│   ├── outbound/           # event delivery (webhook, RabbitMQ, outbox)
│   ├── instances/          # connection records in Postgres
│   ├── media/              # media, ffmpeg and downloads
│   ├── health/             # number health
│   ├── alerts/             # alerts by Telegram, e-mail and webhook
│   ├── backup/             # encrypted backups, restore and S3
│   ├── mcpsrv/             # MCP server
│   ├── panel/              # compiled, embedded web panel
│   └── ...                 # config, database, metrics, secret, logbuf
├── web/                    # panel (React + Vite + Tailwind)
├── deploy/                 # production Docker Compose
└── docs/                   # API, events, panel, production, how it works (pt-BR in docs/pt-BR)
```

How the service works inside (connection rules, statuses, LID + number, number health, alerts and backup): [docs/how-it-works.md](docs/how-it-works.md).

## Technologies

| Layer | Technology |
|---|---|
| Service | Go 1.27, [whatsmeow](https://github.com/tulir/whatsmeow), PostgreSQL, RabbitMQ |
| Panel | React, Vite, Tailwind CSS, Magic UI |
| Operations | Docker Compose, Prometheus (metrics), ffmpeg |

## Contributing

Contributions are welcome!

1. Open an *issue* describing the problem or idea.
2. *Fork* the repository and create a *branch* (`git checkout -b my-improvement`).
3. Run the tests: `go vet ./... && go test ./...` and, for the panel, `cd web && npm ci && npm run build`.
4. Every new route or event goes into [docs/api.md](docs/api.md) (and its pt-BR version), the panel **Reference** and `openapi.json` (`web/scripts/gen-openapi.mjs`).
5. Open a *pull request* explaining what changed and how you tested it.

Full guide: **[CONTRIBUTING.md](CONTRIBUTING.md)**. GitHub runs the tests on every push and pull request.

All contributions are made under the project's GPL-3.0 license.

## Security

- Found a security issue? **Do not open a public issue.** Write to **[suporte@inovaweb.com.br](mailto:suporte@inovaweb.com.br)** with the subject "Security", or use the private form on GitHub. How it works: **[SECURITY.md](SECURITY.md)**.
- No secrets in the repository: `.env` is ignored, and `.env.example` is the template.
- Logs never record message content.
- Connection keys are stored in the database as a hash and as an encrypted copy (AES-256-GCM).
- Internal address protection (SSRF): when turned on in the panel (**Security** tab), URLs sent through the API (media, link preview, webhook) never reach the internal network, except the networks you allow. It comes **off** in a new installation so everything works on the first run; **turn it on in production**.
- MCP has its own key, separate from the global key, which can be revoked without restarting.
- Too many wrong keys block the IP for a while (configurable in the panel, **Security** tab, with an unblock button).
- The global key needs at least 32 characters; unexpected errors never expose internal details; the panel is served with security headers.
- **Privacy:** the first panel visit asks for an **optional** email for project news (with **Skip**). An anonymous heartbeat goes out every hour to the project license server with only a random installation code, the version and, once, that email; no IP field, numbers or messages. There is no setting to turn it off; if it fails, the service keeps working and tries again on the next one. Details and the receiver format in [docs/api.md](docs/api.md#welcome-screen-contact-email-and-heartbeat).
- For HTTPS, put a reverse proxy in front: see [production.md](docs/production.md#https-with-a-reverse-proxy).
- Full guide, with a production checklist and troubleshooting: **[docs/security.md](docs/security.md)**. What changed in each version: [CHANGELOG.md](CHANGELOG.md).

## Community

- 💬 **[Official Telegram group](https://t.me/+0hiBzSmp4Q04M2U5)**: questions, news and conversation.
- 🌐 **[conectago.inovaweb.com.br](https://conectago.inovaweb.com.br)**: project website.
- 🐛 **[Issues](https://github.com/inovaweb-oficial/inova-conecta-go/issues)**: bugs and ideas.

[![Contributors](https://contrib.rocks/image?repo=inovaweb-oficial/inova-conecta-go)](https://github.com/inovaweb-oficial/inova-conecta-go/graphs/contributors)

[![Star history](https://api.star-history.com/svg?repos=inovaweb-oficial/inova-conecta-go&type=Date)](https://star-history.com/#inovaweb-oficial/inova-conecta-go&Date)

Like the project? Leave a ⭐ to help more people find it.

## Sponsor the project

Inova Conecta Go is free and open source, created and maintained by
**[Luiz Henrique (@ddgrique)](https://github.com/ddgrique)**. If it saves you time or money,
consider supporting its development: sponsorships pay for the hours spent on new features,
fixes, documentation and keeping up with changes in the messaging protocol.

<a href="https://github.com/sponsors/ddgrique"><img src="https://img.shields.io/badge/Sponsor%20on%20GitHub-%E2%9D%A4-db61a2?style=for-the-badge&logo=githubsponsors&logoColor=white" alt="Sponsor on GitHub"></a>

Monthly or one-time, any amount helps. Companies that rely on the project in production
are especially welcome to sponsor.

## Acknowledgements

- [Tulir Asokan](https://github.com/tulir) and the contributors of **whatsmeow** and **libsignal**, the foundation of it all.
- The open source community that maintains the libraries listed in [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).

## Trademark and credits

The **Inova Conecta Go** name, the **InovaWeb** name and the logos are **not** licensed. Under the additional terms of the GPL-3.0 (section 7), described in [NOTICE](NOTICE):

- the credit **"© 2027 InovaWeb · Desenvolvido por InovaWeb"** ("Developed by InovaWeb") shown in the panel footer and on the sign-in screen must stay **visible and legible** in any copy or modified version that has a user interface;
- modified versions must say they were modified, must not present themselves as the official Inova Conecta Go and, if distributed, must use **a different name and logo**.

## License

Distributed under the **GNU General Public License v3.0** (GPL-3.0-only), **with the additional terms of section 7** (credits and trademark). See [LICENSE](LICENSE), [NOTICE](NOTICE) and [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).

<div align="center">
<sub>Made with 💚 by the InovaWeb team.</sub>
</div>
