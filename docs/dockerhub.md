[![Inova Conecta Go](https://raw.githubusercontent.com/inovaweb-oficial/inova-conecta-go/main/docs/assets/banner.png)](https://github.com/inovaweb-oficial/inova-conecta-go)

[![Version](https://img.shields.io/docker/v/inovaweb/inova-conecta-go?sort=semver&style=for-the-badge&label=version&color=10b981)](https://hub.docker.com/r/inovaweb/inova-conecta-go/tags)
[![Pulls](https://img.shields.io/docker/pulls/inovaweb/inova-conecta-go?style=for-the-badge&logo=docker&logoColor=white&color=2496ED)](https://hub.docker.com/r/inovaweb/inova-conecta-go)
[![Image size](https://img.shields.io/docker/image-size/inovaweb/inova-conecta-go/latest?style=for-the-badge&logo=docker&logoColor=white&color=2496ED)](https://hub.docker.com/r/inovaweb/inova-conecta-go/tags)
[![CI](https://img.shields.io/github/actions/workflow/status/inovaweb-oficial/inova-conecta-go/ci.yml?branch=main&style=for-the-badge&label=CI)](https://github.com/inovaweb-oficial/inova-conecta-go/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-GPL--3.0-0f766e?style=for-the-badge)](https://github.com/inovaweb-oficial/inova-conecta-go/blob/main/LICENSE)
[![Telegram](https://img.shields.io/badge/Telegram-official%20group-26A5E4?style=for-the-badge&logo=telegram&logoColor=white)](https://t.me/+0hiBzSmp4Q04M2U5)

🇧🇷 **Português:** há um resumo no fim desta página e um [tutorial completo no GitHub](https://github.com/inovaweb-oficial/inova-conecta-go/blob/main/docs/pt-BR/docker.md).

# Quick reference

- **Maintained by:** [InovaWeb](https://github.com/inovaweb-oficial)
- **Source code:** [github.com/inovaweb-oficial/inova-conecta-go](https://github.com/inovaweb-oficial/inova-conecta-go)
- **Where to get help:** [Telegram group](https://t.me/+0hiBzSmp4Q04M2U5) or [GitHub Issues](https://github.com/inovaweb-oficial/inova-conecta-go/issues)
- **Documentation:** [Docker tutorial](https://github.com/inovaweb-oficial/inova-conecta-go/blob/main/docs/docker.md) · [API](https://github.com/inovaweb-oficial/inova-conecta-go/blob/main/docs/api.md) · [Events](https://github.com/inovaweb-oficial/inova-conecta-go/blob/main/docs/events.md) · [Security](https://github.com/inovaweb-oficial/inova-conecta-go/blob/main/docs/security.md)
- **Architectures:** `linux/amd64`, `linux/arm64`

# Supported tags

| Tag | Use |
|---|---|
| `1.3.1` | Fixed version, **recommended in production** |
| `latest` | Most recent release |

What changed in each version: [CHANGELOG](https://github.com/inovaweb-oficial/inova-conecta-go/blob/main/CHANGELOG.md).

# What is Inova Conecta Go?

A free and open source API that connects **multi-device messaging accounts** to any system: customer service, CRM, chatbots and automations. Each connection works as a linked device: pair it with a QR code or a pairing code, and it comes back on its own when the service restarts.

It is written in **Go** on top of [whatsmeow](https://github.com/tulir/whatsmeow).

| | |
|---|---|
| 🔌 **Connections** | QR code or pairing code, automatic reconnection, per-connection proxy |
| 💬 **Sending** | Text, media, voice notes, stickers, polls, location, contact, buttons, carousel, Pix and stories |
| 📬 **Events** | Webhook and RabbitMQ, together or separately. If the destination is down, events wait in the database and arrive later, in order |
| 🖥️ **Web panel** | Built in, in English and Brazilian Portuguese, with logs, diagnostics and an API explorer |
| 🤖 **MCP server** | Let your AI operate and diagnose the service, with its own key |
| 🔒 **Security** | IP blocking after wrong keys, encrypted connection keys, internal address protection (SSRF) |
| 💚 **Number health** | Green, yellow or red per connection, compared with what is normal for that number |
| 🔔 **Alerts** | Telegram, e-mail or webhook when a connection drops, logs out or is banned, and when a backup fails |
| 💾 **Backup** | Automatic encrypted copy every day, S3 upload, restore and server move without new QR codes |
| 📈 **Operations** | `/health`, Prometheus metrics and JSON logs |

# Screenshots

**Home**

![Home](https://raw.githubusercontent.com/inovaweb-oficial/inova-conecta-go/main/docs/assets/screenshots/home.png)

**Connections**

![Connections](https://raw.githubusercontent.com/inovaweb-oficial/inova-conecta-go/main/docs/assets/screenshots/connections.png)

*Demo data.*

# How to use this image

## With Docker Compose (recommended)

**1.** Create a folder and generate the keys:

```bash
mkdir inova-conecta && cd inova-conecta

for k in POSTGRES_PASSWORD RABBITMQ_PASSWORD GLOBAL_API_KEY TOKEN_ENCRYPTION_KEY; do
  echo "$k=$(openssl rand -hex 32)"
done > .env
chmod 600 .env
```

Run it only once: a new `TOKEN_ENCRYPTION_KEY` makes the saved connection keys unreadable. Keep a copy in a password vault.

**2.** Download the recommended RabbitMQ settings ([why](https://github.com/inovaweb-oficial/inova-conecta-go/blob/main/docs/production.md#rabbitmq-settings)):

```bash
curl -fsSLO https://raw.githubusercontent.com/inovaweb-oficial/inova-conecta-go/main/deploy/rabbitmq.conf
```

**3.** Create the `docker-compose.yml`:

```yaml
services:
  postgres:
    image: postgres:19.0-alpine3.25
    restart: unless-stopped
    environment:
      POSTGRES_USER: conecta
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD}
      POSTGRES_DB: conecta
    volumes:
      - postgres_data:/var/lib/postgresql
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U conecta -d conecta"]
      interval: 10s
      timeout: 5s
      retries: 5
      start_period: 60s

  rabbitmq:
    image: rabbitmq:4.4.1-management-alpine
    hostname: rabbitmq
    restart: unless-stopped
    environment:
      RABBITMQ_DEFAULT_USER: conecta
      RABBITMQ_DEFAULT_PASS: ${RABBITMQ_PASSWORD}
    volumes:
      - rabbitmq_data:/var/lib/rabbitmq
      - ./rabbitmq.conf:/etc/rabbitmq/rabbitmq.conf:ro
    # Keep equal to total_memory_available_override_value in rabbitmq.conf (1GB)
    mem_limit: 1g
    healthcheck:
      test: ["CMD", "rabbitmq-diagnostics", "-q", "ping"]
      interval: 15s
      timeout: 20s
      retries: 5
      start_period: 90s

  inova-conecta:
    image: inovaweb/inova-conecta-go:1.3.1
    restart: unless-stopped
    stop_grace_period: 30s
    depends_on:
      postgres:
        condition: service_healthy
      rabbitmq:
        condition: service_healthy
    ports:
      - "8095:8095"
    environment:
      DATABASE_URL: postgres://conecta:${POSTGRES_PASSWORD}@postgres:5432/conecta?sslmode=disable
      AMQP_URL: amqp://conecta:${RABBITMQ_PASSWORD}@rabbitmq:5672/
      GLOBAL_API_KEY: ${GLOBAL_API_KEY}
      TOKEN_ENCRYPTION_KEY: ${TOKEN_ENCRYPTION_KEY}
      TZ: America/Sao_Paulo
    volumes:
      # Automatic backups (panel, Backup tab)
      - backups:/backups

volumes:
  postgres_data:
  rabbitmq_data:
  backups:
```

**4.** Start it and check:

```bash
docker compose up -d
curl http://localhost:8095/health
```

**5.** Open `http://localhost:8095/painel/`, sign in with your `GLOBAL_API_KEY` and create the first connection.

## With your own PostgreSQL

RabbitMQ is optional: without `AMQP_URL`, events go only over webhook. Put the two keys in an `.env` file first, so you do not lose them:

```bash
docker run -d --name inova-conecta-go --restart unless-stopped -p 8095:8095 \
  --env-file .env -v inova_conecta_backups:/backups \
  -e DATABASE_URL="postgres://user:password@your-postgres:5432/conecta?sslmode=disable" \
  inovaweb/inova-conecta-go:1.3.1
```

## Send your first message

```bash
curl -X POST http://localhost:8095/send/text \
  -H "apikey: <connection-key>" -H "Content-Type: application/json" \
  -d '{"number":"5511999999999","text":"Hello!"}'
```

# Environment variables

| Variable | Required | What it is for |
|---|---|---|
| `DATABASE_URL` | Yes | PostgreSQL address (connections and session keys) |
| `GLOBAL_API_KEY` | Yes | Full access to the API and the panel, at least 32 characters |
| `TOKEN_ENCRYPTION_KEY` | Yes | Encrypts each connection key. **Never change it after use** |
| `AMQP_URL` | No | RabbitMQ address |
| `PORT` | No | API port (default `8095`) |
| `DEVICE_NAME` | No | Name shown under "Linked devices" |
| `QUEUE_MAX_LENGTH` | No | Message limit per RabbitMQ queue (`0` = no limit) |
| `TRUSTED_PROXIES` | No | IP of the reverse proxy, so the service sees the real client IP |
| `MCP_ENABLED` | No | Turns on the MCP server (default `false`) |

Full list: [API documentation, section 2](https://github.com/inovaweb-oficial/inova-conecta-go/blob/main/docs/api.md#2-configuration).

Use `openssl rand -hex 32` for passwords, not Base64: a `/` in the password breaks the database and RabbitMQ addresses.

# Going to production

- Put **HTTPS** in front with a reverse proxy ([examples for Caddy, Nginx and Traefik](https://github.com/inovaweb-oficial/inova-conecta-go/blob/main/docs/production.md#https-with-a-reverse-proxy)).
- The **Backup** tab makes a copy every day. Turn on S3 there, or download it, to keep one **off the server**: without the database, every number must be paired again. Keep `TOKEN_ENCRYPTION_KEY` in a password vault.
- Set up the **Alerts** tab to know when a connection drops.
- Use a fixed tag instead of `latest`.
- Turn on the internal address protection in the panel, **Security** tab.

**To update:** change the tag in the `docker-compose.yml` and run `docker compose pull && docker compose up -d`. Connections come back on their own, without a new QR code.

**Coming from 1.1.0:** also add the `backups` volume shown above; without it, recreating the container deletes the backups.

# About the image

- Small: Alpine base, about 65 MB compressed, with **ffmpeg** included for voice notes, stickers and video previews.
- Runs as a **non-root** user (uid 10001).
- All data lives in PostgreSQL. Only the automatic backups go to `/backups`: keep it on a volume.
- Has a built-in health check.
- **Privacy:** an anonymous hourly heartbeat sends only a random installation code, the version and, once, the contact email if you choose to provide it. No numbers or messages. There is no setting to turn it off; if it fails, the service keeps working.

# 🇧🇷 Em português

O **Inova Conecta Go** é uma API gratuita e de código aberto para ligar contas de mensageria multiaparelho ao seu sistema de atendimento, CRM, chatbot ou automação. Tem painel web em português, webhook, RabbitMQ e servidor MCP para IA.

Para instalar, siga os passos de **With Docker Compose** acima: os comandos são os mesmos.

- [Tutorial de instalação passo a passo](https://github.com/inovaweb-oficial/inova-conecta-go/blob/main/docs/pt-BR/docker.md)
- [Documentação da API](https://github.com/inovaweb-oficial/inova-conecta-go/blob/main/docs/pt-BR/api.md)
- [Guia de segurança](https://github.com/inovaweb-oficial/inova-conecta-go/blob/main/docs/pt-BR/seguranca.md)
- [Grupo oficial no Telegram](https://t.me/+0hiBzSmp4Q04M2U5)

# License

[GPL-3.0](https://github.com/inovaweb-oficial/inova-conecta-go/blob/main/LICENSE) with the [additional terms of section 7](https://github.com/inovaweb-oficial/inova-conecta-go/blob/main/NOTICE) (credits and trademark). The image also contains third-party software under its own licenses.

Independent project, not affiliated with Meta Platforms, Inc. or any messaging service.

⭐ Like the project? [Leave a star on GitHub](https://github.com/inovaweb-oficial/inova-conecta-go).
