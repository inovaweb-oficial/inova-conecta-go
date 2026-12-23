# Tutorial: Inova Conecta Go on Docker

**English** · **[Português (Brasil)](pt-BR/docker.md)**

A step-by-step guide for anyone who **has never set up Inova Conecta Go**. At the end you
will have, on a VPS, the service, the database and RabbitMQ running, the panel open in
the browser and the first connection paired, ready to be used by your system (customer
service, CRM, chatbot) through the API, webhook or RabbitMQ.

Time: about 20 minutes (the first image build takes 3 to 8 minutes).

> For day-to-day production work (firewall in detail, metrics, memory), see also
> [production.md](production.md). Routes and events: [api.md](api.md).

## Contents

1. [What will run](#1-what-will-run)
2. [What you need](#2-what-you-need)
3. [Install Docker on the VPS](#3-install-docker-on-the-vps)
4. [Download the code](#4-download-the-code)
5. [Create the configuration file (.env)](#5-create-the-configuration-file-env)
6. [Start](#6-start)
7. [Check that everything is fine](#7-check-that-everything-is-fine)
8. [Open the panel and create the first connection](#8-open-the-panel-and-create-the-first-connection)
9. [HTTPS with a domain (recommended)](#9-https-with-a-domain-recommended)
10. [Firewall](#10-firewall)
11. [Day-to-day commands](#11-day-to-day-commands)
12. [Update to a new version](#12-update-to-a-new-version)
13. [Backup](#13-backup)
14. [Common problems](#14-common-problems)
15. [Without Compose: only the service container](#15-without-compose-only-the-service-container)

---

## 1. What will run

The `deploy/docker-compose.yml` file starts **three containers** that talk over an
internal network (`inova_conecta_net`):

| Container | What it is | Port |
|---|---|---|
| `inova_conecta_go` | the service: API, panel (`/painel/`) and MCP (`/mcp`) | `8095` (open) |
| `inova_conecta_postgres` | database: connections and **session keys** | none (internal network only) |
| `inova_conecta_rabbitmq` | event queues (messages, receipts, status) for your system to consume | `5672` and `15672`, only on the machine itself by default |

The data lives in `/opt/inova-conecta-go` on the VPS (`postgres/` and `rabbitmq/`), so
**deleting or recreating the containers loses nothing**. All three come back on their
own if the VPS restarts (`restart: unless-stopped`).

## 2. What you need

- A **Linux VPS** (Ubuntu 22.04/24.04 or Debian 12) with `root` or `sudo` access.
  Minimum: **2 vCPU, 4 GB RAM and 20 GB disk** (up to about 50 connections).
- Optional but recommended: a **domain** (e.g. `conecta.yourcompany.com`) pointing to
  the VPS IP, to use HTTPS.

## 3. Install Docker on the VPS

Log in to the VPS (`ssh root@VPS-IP`) and run:

```bash
curl -fsSL https://get.docker.com | sh
docker --version          # should show the version (24 or newer)
docker compose version    # should show the "compose" plugin
```

If the VPS already has Docker, skip this step.

## 4. Download the code

```bash
apt-get install -y git             # Ubuntu/Debian
git clone https://github.com/inovaweb-oficial/inova-conecta-go.git /opt/inova-conecta-go-src
cd /opt/inova-conecta-go-src
git checkout v1.3.0                # the version you want to install
```

## 5. Create the configuration file (.env)

Compose reads the passwords and options from a `.env` file in the `deploy/` folder. It
**never goes to Git**; there is a template, `.env.example`.

```bash
cd /opt/inova-conecta-go-src/deploy
cp .env.example .env
```

Generate **a different key for each field** (run the command once per field and copy it):

```bash
openssl rand -hex 32
```

> [!IMPORTANT]
> Use `-hex`, not `-base64`. The PostgreSQL and RabbitMQ passwords go inside a connection
> address, and Base64 may produce a `/`, which breaks that address: the service does not start.
> If you choose your own passwords, use only letters and numbers.

Open the file (`nano .env`) and fill in **at least**:

| Field | What it is | Example |
|---|---|---|
| `GLOBAL_API_KEY` | master key for the API and the panel (the one your system uses to call the API). **At least 32 characters**: the command above gives 64 | (generated) |
| `TOKEN_ENCRYPTION_KEY` | encrypts each connection key in the database. **Never change it after use** and keep it in a password vault | (generated) |
| `POSTGRES_PASSWORD` | internal database password | (generated) |
| `RABBITMQ_PASSWORD` | internal RabbitMQ password | (generated) |
| `VERSION` | installed version (becomes the image name) | `1.3.0` |

The other fields already have good values. The ones most often changed:

| Field | Default | When to change |
|---|---|---|
| `CONECTA_PORT` | `8095` | if the port is used by another program |
| `RABBITMQ_BIND` | `127.0.0.1` | `0.0.0.0` if the system that consumes the queues is on **another** machine (see step 10) |
| `DEVICE_NAME` | `Inova Conecta` | name shown on the phone under "Linked devices" |
| `QUEUE_MAX_LENGTH` | `0` | message limit per queue (can be changed later in the panel) |
| `CONECTA_MEMORY` | `2g` | service memory limit (keep `CONECTA_GOMEMLIMIT` ~10% below it) |

Save (`Ctrl+O`, `Enter`, `Ctrl+X` in nano) and protect the file:

```bash
chmod 600 .env
```

## 6. Start

Still in the `deploy/` folder:

```bash
docker compose up -d --build
```

- `--build` builds the Inova Conecta Go image from the code (panel + service). The
  first time takes a few minutes; afterwards, only what changed.
- `-d` keeps it running in the background.
- The service only starts after the database and RabbitMQ are ready. RabbitMQ takes
  about **40 seconds** on the first start.

## 7. Check that everything is fine

```bash
docker compose ps
```

All three must show as **`healthy`** (if one is `starting`, wait a minute and run it
again). Then:

```bash
curl http://localhost:8095/health
# {"database":"ok","panel":"index-....js","status":"ok","version":"1.3.0"}
```

To see what the service is doing:

```bash
docker compose logs -f inova-conecta      # Ctrl+C to exit
```

The database tables are created automatically on the first start.

## 8. Open the panel and create the first connection

1. In the browser: `http://VPS-IP:8095/painel/` (or your domain, after step 9).
2. **API URL:** the same address without `/painel/` (e.g. `http://VPS-IP:8095`).
   **API Key:** the `GLOBAL_API_KEY` from `.env`.
3. **Connections** tab > **New**: give it a name (e.g. `sales`). To receive events,
   fill in the webhook URL and/or turn on RabbitMQ. If the webhook is on this same machine or a
   private network, it works as is (the internal address protection comes off). Before going to
   production, turn the protection on in the **Security** tab, allowing the webhook's IP first (see the
   [security guide](security.md#4-internal-address-protection-ssrf)).
4. Click the connection > **Connect** > scan the **QR code** with the phone
   (WhatsApp > Linked devices > Link a device). You can also use the **pairing code**
   by entering the number.
5. Done: the status becomes **Connected**. The panel updates on its own.

To test sending, use the connection's **Test** tab or the API:

```bash
curl -X POST http://VPS-IP:8095/send/text \
  -H "apikey: <connection-key>" -H "Content-Type: application/json" \
  -d '{"number":"5511999999999","text":"Hello!"}'
```

(The connection key is under **Overview** > Connection key.)

## 9. HTTPS with a domain (recommended)

Without HTTPS, the global key travels in the clear. The simplest way is **Caddy**, which
gets and renews the certificate on its own.

1. Point the domain to the VPS IP (an **A** record in your DNS) and wait for it to propagate.
2. Install and configure:

```bash
apt-get install -y caddy
cat > /etc/caddy/Caddyfile <<'EOF'
conecta.yourcompany.com {
    reverse_proxy 127.0.0.1:8095
}
EOF
systemctl reload caddy
```

3. In `.env`, close port `8095` to the outside (`CONECTA_BIND=127.0.0.1`) and run
   `docker compose up -d` again. Everything now goes through `https://conecta.yourcompany.com`.

The real-time panel uses an open channel (SSE): Caddy passes it through with no extra
setup. With **nginx**, turn off buffering for that path (`proxy_buffering off;`).

> **Do not leave `8095` open to the internet without HTTPS.** Ready-to-use Caddy and
> Nginx + Certbot examples, and what to change after: [HTTPS with a reverse
> proxy](production.md#https-with-a-reverse-proxy).

## 10. Firewall

| Port | Who may access it |
|---|---|
| `22` (SSH) | you |
| `80` and `443` | everyone (if you use Caddy from step 9) |
| `8095` | only if you do **not** use HTTPS; preferably, only the IP of the system that uses the API |
| `5672` and `15672` (RabbitMQ) | **only the IP of whoever consumes the queues**, and only if it is on another machine |

UFW example (the system that consumes the queues is on another machine, IP `203.0.113.10`):

```bash
ufw allow 22/tcp
ufw allow 80/tcp && ufw allow 443/tcp
ufw allow from 203.0.113.10 to any port 5672 proto tcp
ufw allow from 203.0.113.10 to any port 15672 proto tcp
ufw enable
```

> Docker opens published ports **outside** of UFW. That is why RabbitMQ is bound only to
> `127.0.0.1` by default: change `RABBITMQ_BIND=0.0.0.0` **together** with the rules
> above (or use your VPS provider's firewall). More in [production.md](production.md#firewall).

## 11. Day-to-day commands

Always in the `/opt/inova-conecta-go-src/deploy` folder:

| To… | Command |
|---|---|
| see if everything is up | `docker compose ps` |
| see the service logs | `docker compose logs -f --tail 200 inova-conecta` |
| restart only the service (connections come back on their own, no QR) | `docker compose restart inova-conecta` |
| stop everything (nothing is lost) | `docker compose stop` |
| start again | `docker compose start` |
| see CPU and memory use | `docker stats --no-stream` |

The panel also shows all of this: **Home** (summary), **Logs** (live), **Server**
(queue limit, AI actions) and each connection's **Diagnostics**.

## 12. Update to a new version

```bash
cd /opt/inova-conecta-go-src
git fetch --tags
git checkout v1.3.0              # the new version
cd deploy
nano .env                         # VERSION=1.3.0
docker compose up -d --build inova-conecta
```

Only the service is recreated; the database and RabbitMQ keep running. Connections come
back on their own, **without QR**, and an open panel updates itself to the new version.
To roll back, do the same with the previous version.

### From 1.1.0 to 1.3.0

- **Using this repository:** the commands above also bring the new `docker-compose.yml` (with the backups volume) and
  `rabbitmq.conf`. For RabbitMQ to read its new settings, also run `docker compose restart rabbitmq` (about 20 seconds).
- **Using your own Compose with the Docker Hub image:** besides the tag, add the backups volume. Without it, recreating the
  container deletes the backups:

  ```yaml
  services:
    inova-conecta:
      image: inovaweb/inova-conecta-go:1.3.0
      volumes:
        - backups:/backups
  volumes:
    backups:
  ```

- Nothing is required in `.env`. A leftover `HEARTBEAT_URL` line can be deleted.
- The new `Story` and `ViewOnce` events are off: turn them on in the connection's **Events** section if your system uses them.

## 13. Backup

What matters is in the database: connections and **session keys**. **Losing the database
= pairing every number again.**

The **Backup** tab of the panel already makes one every day at 03:00. To also keep it off the VPS, turn S3 on
there or download it. By command:

```bash
# backup (run it every day, e.g. with cron, and copy it off the VPS)
docker exec inova_conecta_postgres pg_dump -U conecta -d conecta -Fc > conecta-$(date +%F).dump
```

Keep the `TOKEN_ENCRYPTION_KEY` with it, in a password vault: without it the backup is
useless. Restore and details: [production.md, Backup](production.md#backup-and-restore).

## 14. Common problems

| Symptom | What to do |
|---|---|
| `defina GLOBAL_API_KEY no .env` on start | the field is missing in `.env` (step 5) |
| `port is already allocated` | the port is in use: change `CONECTA_PORT` (or `RABBITMQ_AMQP_PORT`) in `.env` |
| your system stops receiving events after more connections are added | RabbitMQ channel limit: see [RabbitMQ settings](production.md#rabbitmq-settings) (the Compose already has the right values) |
| RabbitMQ stays `starting` for more than 2 minutes | `docker compose logs rabbitmq`; it is usually low memory on the VPS |
| `/health` answers `503` | the database did not answer: `docker compose logs postgres` |
| the panel opens but does not sign in | check the **API URL** (without `/painel/`) and the `GLOBAL_API_KEY` |
| the QR expires without being scanned | there are 4 QR codes (about 2 minutes); ask to **Connect** again |
| the connection keeps dropping and coming back | the connection's **Diagnostics** tab shows the reason and what to do |
| your system does not receive the events | the connection's **Diagnostics** tab: "webhook responding" and "RabbitMQ"; and the **Test webhook** button. "Internal address blocked": allow the webhook's IP in the **Security** tab > **Internal addresses** |
| the service does not start: `GLOBAL_API_KEY ... pelo menos 32 caracteres` | generate a longer key (`openssl rand -hex 32`), change it in `.env` and in your system |
| the service keeps restarting and the log shows an invalid address or port for the database or RabbitMQ | a password has a `/` or another symbol. Generate new ones with `openssl rand -hex 32` and change them [as shown below](#changing-a-password-that-has-symbols) |
| the API answers `429` (too many attempts) | the IP got the key wrong several times: fix the key and unblock it in the **Security** tab |
| wrong `TOKEN_ENCRYPTION_KEY` | put the old key back; with another key, the connections must be created again |

An AI (Claude or another) can also diagnose through **MCP**: turn it on in the panel's
**Server** tab, generate the **MCP key** there (the global key does not work on MCP) and follow
the instructions.

Everything about keys, IP blocking, internal addresses and HTTPS, with troubleshooting, is in the
[security guide](security.md).

### Changing a password that has symbols

The database and RabbitMQ keep the password from the first start, so changing only the `.env` is
not enough. Put the new passwords in `.env` and run, in the `deploy/` folder (nothing is lost):

```bash
docker exec inova_conecta_postgres psql -U conecta -d conecta -c "ALTER USER conecta PASSWORD 'NEW_POSTGRES_PASSWORD'"
docker exec inova_conecta_rabbitmq rabbitmqctl change_password conecta 'NEW_RABBITMQ_PASSWORD'
docker compose up -d
```

Do not change `TOKEN_ENCRYPTION_KEY`: it may have symbols, it does not go inside an address.

## 15. Without Compose: only the service container

If you already have Postgres (and, optionally, RabbitMQ) elsewhere, you can run only the
service:

```bash
cd /opt/inova-conecta-go-src
docker build --build-arg VERSION=1.3.0 -t inova-conecta-go:1.3.0 .

docker run -d --name inova_conecta_go --restart unless-stopped -p 8095:8095 \
  -e DATABASE_URL="postgres://user:password@db-host:5432/conecta?sslmode=disable" \
  -e GLOBAL_API_KEY="<generated key>" \
  -e TOKEN_ENCRYPTION_KEY="<generated key>" \
  -e AMQP_URL="amqp://user:password@rabbit-host:5672/" \
  inova-conecta-go:1.3.0
```

Without `AMQP_URL`, events go only over webhook. The full list of variables is in
[api.md, section 2](api.md#2-configuration).
