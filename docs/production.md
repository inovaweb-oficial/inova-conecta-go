# Inova Conecta Go in production

**English** · **[Português (Brasil)](pt-BR/producao.md)**

This guide runs the service on a VPS with Docker, shows how to monitor it, and how to
switch from Evolution Go to Inova Conecta Go.

> **Installing for the first time?** Start with the [step-by-step tutorial](docker.md).

## Contents

1. [What runs](#what-runs)
2. [Install](#install)
3. [HTTPS with a reverse proxy](#https-with-a-reverse-proxy)
4. [Firewall](#firewall)
5. [Update the version](#update-the-version)
6. [Backup and restore](#backup-and-restore)
7. [Metrics](#metrics)
8. [Logs](#logs)
9. [Memory and CPU](#memory-and-cpu)
10. [RabbitMQ settings](#rabbitmq-settings)
11. [Switching from Evolution Go](#switching-from-evolution-go)

---

## What runs

Files in the `deploy/` folder:

| File | Purpose |
|---|---|
| `docker-compose.yml` | The three services below, with health checks, memory limits and rotating logs |
| `.env.example` | Variables template. Copy it to `.env` and fill it in (`.env` never goes to git) |
| `rabbitmq.conf` | RabbitMQ limits: memory, disk, channels and connections. See [RabbitMQ settings](#rabbitmq-settings) |

| Service | Image | Port | Note |
|---|---|---|---|
| `inova-conecta` | built from the code (`Dockerfile`) | `8095` (API, panel and MCP) | Starts only after the database and RabbitMQ are healthy |
| `postgres` | `postgres:19.0-alpine3.25` | none published | Only the service talks to it, over the internal network |
| `rabbitmq` | `rabbitmq:4.4.1-management-alpine` | `5672` (queues) and `15672` (management) | Only on this machine by default. See [Firewall](#firewall) |

Every image has an **exact version**: updating is a decision, never a surprise on a restart.

## Install

Requirements: Docker 24+ with the `docker compose` plugin.

```bash
git clone <repository> /opt/inova-conecta-go-src
cd /opt/inova-conecta-go-src/deploy
cp .env.example .env
```

Fill in `.env`. Generate each key like this (a different one for each field):

```bash
openssl rand -hex 32
```

> [!IMPORTANT]
> Use `-hex`, not `-base64`. The PostgreSQL and RabbitMQ passwords go inside a connection
> address, and Base64 may produce a `/`, which breaks that address: the service does not start.
> If you choose your own passwords, use only letters and numbers.

| Field | Note |
|---|---|
| `GLOBAL_API_KEY` | Full access to the API. It is the key your system uses |
| `TOKEN_ENCRYPTION_KEY` | Encrypts each connection key in the database. **Do not change it after use** |
| `POSTGRES_PASSWORD`, `RABBITMQ_PASSWORD` | Internal passwords |
| `METRICS_KEY` | Optional: opens only `/metrics`, for Prometheus |
| `CONECTA_PORT` | API port on the server. If another API of this kind runs on the same machine, use another port |
| `DATA_DIR` | Where the database and RabbitMQ data live (default `/opt/inova-conecta-go`) |

Start:

```bash
docker compose up -d --build
docker compose ps          # all three must become "healthy"
curl http://localhost:8095/health
# {"database":"ok","status":"ok","version":"..."}
```

RabbitMQ's first start takes about 40 s; the service waits for it. The database tables are
created automatically. The panel is at `http://<server>:8095/painel/` (sign in with the URL
and the `GLOBAL_API_KEY`).

For HTTPS, put a proxy in front (nginx, Caddy, HAProxy) pointing to the service port. See
[HTTPS with a reverse proxy](#https-with-a-reverse-proxy).

## HTTPS with a reverse proxy

The service always serves plain HTTP on its own port (default `8095`), the same pattern as
Evolution Go. The Compose does not change. HTTPS is the job of a reverse proxy in front,
which holds the certificate and forwards to `127.0.0.1:8095`.

> [!WARNING]
> In production, port `8095` must **not** be reachable from the internet without HTTPS.
> The panel login and every API call send the key in a header: over plain HTTP anyone on
> the way can read it. Do one of the two:
>
> - **Proxy on the same machine:** set `CONECTA_BIND=127.0.0.1` in `deploy/.env` and run
>   `docker compose up -d` again. The port then answers only locally, to the proxy.
> - **Proxy on another machine:** allow `8095` in the firewall **only** for the proxy's IP
>   (see [Firewall](#firewall)).

Before starting: point the domain to the server (an **A** record in your DNS) and open
ports `80` and `443`. The examples use `api.example.com`; use your own domain.

### Option A: Caddy (automatic certificate)

Caddy gets and renews the Let's Encrypt certificate on its own. Complete `Caddyfile`:

```caddyfile
api.example.com {
    reverse_proxy 127.0.0.1:8095
}
```

Run it:

```bash
apt-get install -y caddy
# save the block above in /etc/caddy/Caddyfile
systemctl reload caddy
```

Caddy already passes the real-time channel (SSE), long requests and large uploads with no
extra setup.

### Option B: Nginx + Certbot

Complete server block, e.g. `/etc/nginx/sites-available/inova-conecta`:

```nginx
server {
    listen 80;
    server_name api.example.com;

    # media uploads up to 100 MB
    client_max_body_size 110m;

    location / {
        proxy_pass http://127.0.0.1:8095;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 300s;
        proxy_send_timeout 300s;
    }

    # real-time panel channel (Server-Sent Events)
    location /server/events {
        proxy_pass http://127.0.0.1:8095;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_buffering off;
        proxy_read_timeout 300s;
    }
}
```

Enable it and get the certificate (Certbot adds the `443` part and the renewal):

```bash
apt-get install -y nginx certbot python3-certbot-nginx
ln -s /etc/nginx/sites-available/inova-conecta /etc/nginx/sites-enabled/
nginx -t && systemctl reload nginx
certbot --nginx -d api.example.com
```

### Traefik

With Traefik, put labels on the service in a Compose override of your own (the official
Compose stays as is): a router with ``Host(`api.example.com`)``, `entrypoints=websecure`,
`tls.certresolver=<your resolver>` and `loadbalancer.server.port=8095`. SSE works with no
extra setup.

### After HTTPS

- Open the panel at `https://api.example.com/painel/` and sign in with that address.
- Point the consuming system (and the MCP client) to `https://api.example.com`.
- Panel hosted on **another domain**: allow it in `CORS_ORIGINS`.
- If the proxy is on another machine or network, set `TRUSTED_PROXIES` with its IP so the
  service sees the real client IP (see [docs/api.md, Configuration](api.md#2-configuration)).
  The failed-attempt limit uses that IP.

## Firewall

| Port | Who needs it | Recommendation |
|---|---|---|
| `8095` (or `CONECTA_PORT`) | the system that uses the API; you, for the panel | Allow only that system's IPs (or only through the HTTPS proxy) |
| `5672` (RabbitMQ) | whoever consumes the queues | If it is another machine: `RABBITMQ_BIND=0.0.0.0` and allow **only its IP** |
| `15672` (RabbitMQ management) | whoever lists/purges queues through the management API | Same care as `5672`. Never open to the internet |
| `5432` (Postgres) | nobody from outside | Not published |

UFW example, allowing RabbitMQ only for the server that consumes the events:

```bash
ufw allow from <consumer-IP> to any port 5672 proto tcp
ufw allow from <consumer-IP> to any port 15672 proto tcp
```

> Docker publishes ports outside the usual UFW rules. That is why the Compose default is
> `127.0.0.1`: only open it to `0.0.0.0` together with the firewall rule (or with your
> VPS provider's firewall).

## Update the version

```bash
cd /opt/inova-conecta-go-src
git fetch --tags
git checkout v<new version>
cd deploy
# in .env: VERSION=<new version>
docker compose up -d --build inova-conecta
```

Only the service is recreated; the database and RabbitMQ keep running. When stopping, the
service closes the API and shuts down the connections **without logging out of the
device** (takes 1 to 2 s). On start, all of them come back on their own, without QR.
Events that arrive in the meantime stay on the phone and are delivered when the
connection comes back.

To roll back: `VERSION=<previous version>` and the same command. Database changes are
always additive, so the previous version keeps working.

## Backup and restore

What matters is in Postgres: connections, session keys and the event outbox. **Losing the
database = pairing every number again.**

### In the panel (recommended)

The **Backup** tab makes a copy every day at 03:00 with the connections online, keeps 7 daily and 4 weekly, and can
also send them to an S3-compatible storage (AWS, RustFS, MinIO, R2). Prefer an S3 on **another** server: a copy on the
same VPS is lost with it.

- **Keep `TOKEN_ENCRYPTION_KEY` in a password vault.** The file is encrypted with it; without it the backup is useless.
- The files are in the `inova_conecta_backups` volume (`/backups` in the container). If your `docker-compose.yml` is
  older than 1.3.0, update it: without the volume, recreating the container deletes the backups (the tab warns you).
- **Restore:** Backup tab, **Restore** on an item or **Restore a file**. A safety copy of the current data is made first and
  the service restarts. The version must be the one that made the backup: restore, then update.

### Change servers without scanning the QRs again

1. Install Inova Conecta Go on the new server, **same version**, and open its panel.
2. On the old one, Backup tab, **Stop connections and download**. They stay stopped there, even after a restart.
3. On the new one, **Restore a file**, and enter the **old** server's `TOKEN_ENCRYPTION_KEY` when asked. The new server keeps its own keys.
4. The connections come back on the new server by themselves. Point the domain and the systems that use the API to it.
5. Turn the old one off. Changed your mind **before** step 3? **Resume** on the old one.

> Never open the same connections on both servers: WhatsApp drops the sessions and they may have to be paired again.

Behind Nginx, a large backup needs a bigger `client_max_body_size` (the example above uses 110 MB).

### From the command line

```bash
# backup (compressed, with the date in the name)
docker exec inova_conecta_postgres pg_dump -U conecta -d conecta -Fc > conecta-$(date +%F).dump

# restore (service stopped)
docker compose stop inova-conecta
docker exec -i inova_conecta_postgres pg_restore -U conecta -d conecta --clean --if-exists < conecta-YYYY-MM-DD.dump
docker compose start inova-conecta
```

Keep the backups off the VPS. The `TOKEN_ENCRYPTION_KEY` must be the same as the backup's
(without it, the connection keys are unreadable): keep it with them, in a password vault.

RabbitMQ needs no backup: what is in it was already delivered by the service, and what did
not reach RabbitMQ waits in the Postgres outbox.

## Metrics

`GET /metrics` answers in the Prometheus text format. It opens with the `GLOBAL_API_KEY`
or with the `METRICS_KEY` (which opens nothing else).

| Metric | Type | What it shows |
|---|---|---|
| `inova_conecta_info{version,go}` | gauge | Service and Go version |
| `inova_conecta_uptime_seconds` | gauge | Uptime |
| `inova_conecta_instances_total` | gauge | Registered connections |
| `inova_conecta_instances_online` | gauge | Connections online now |
| `inova_conecta_instances{status}` | gauge | Connections by stored status |
| `inova_conecta_rabbitmq_connected` | gauge | `1` = connected to RabbitMQ (checked every 30 s) |
| `inova_conecta_outbox_pending{target}` | gauge | Events waiting for the destination to come back |
| `inova_conecta_events_total{event}` | counter | Published events, by type |
| `inova_conecta_deliveries_total{target,result}` | counter | Deliveries to RabbitMQ/webhook (`ok`/`error`) |
| `inova_conecta_deliveries_dropped_total{target}` | counter | Events dropped for being too old |
| `inova_conecta_messages_sent_total{result}` | counter | Messages sent through the API |
| `inova_conecta_status_changes_total{status}` | counter | Status changes (`reconnecting` = drops, including the quick ones that come back within seconds) |
| `inova_conecta_queues_deleted_total` | counter | RabbitMQ queues deleted along with deleted connections |
| `inova_conecta_memory_heap_bytes`, `_memory_sys_bytes`, `_goroutines` | gauge | Go memory and work |
| `inova_conecta_queue_max_length` | gauge | Message limit per RabbitMQ queue (only with a limit set) |
| `inova_conecta_queues_at_limit` | gauge | Queues at the limit, dropping the oldest messages |
| `inova_conecta_panics_total{task}` | counter | Unexpected errors contained within a task (the connection stays online) |
| `inova_conecta_history_messages_total` | counter | Old messages sent by the chat history import |

Counters reset when the service restarts (Prometheus handles that on its own).

Prometheus scrape:

```yaml
scrape_configs:
  - job_name: inova-conecta
    scrape_interval: 30s
    authorization:
      credentials: <METRICS_KEY>
    static_configs:
      - targets: ["<server>:8095"]
```

Useful alerts:

| Alert | Rule |
|---|---|
| RabbitMQ down | `inova_conecta_rabbitmq_connected == 0` for 2 min |
| Stuck events | `sum(inova_conecta_outbox_pending) > 0` for 5 min |
| Connections dropping | `increase(inova_conecta_status_changes_total{status="reconnecting"}[15m]) > 10` |
| Sending failing | `increase(inova_conecta_messages_sent_total{result="error"}[10m]) > 20` |
| Service down | `up{job="inova-conecta"} == 0` for 1 min |
| Queue dropping | `inova_conecta_queues_at_limit > 0` for 5 min (consumer stopped or slow) |
| Unexpected error | `increase(inova_conecta_panics_total[15m]) > 0` |

Without Prometheus, the same diagnosis is in the panel (Home, Logs and each connection's
Diagnostics) and in `GET /server/status`.

## Logs

```bash
docker logs -f inova_conecta_go             # follow
docker logs --since 1h inova_conecta_go     # last hour
```

- **Light by default:** `LOG_LEVEL=info` records what changes (connection dropped/came
  back, delivery failed, settings changed). Messages never appear in the log.
- **No secrets:** keys, passwords and tokens are masked before writing.
- **`LOG_FORMAT=json`** to send logs to a collector (Loki, etc.).
- **Rotation:** each container keeps up to 6 files of 50 MB (`json-file`).
- **To investigate a problem:** `LOG_LEVEL=debug` for a short time. The connection library
  has its own level (`LIB_LOG_LEVEL`), very verbose in `debug`.
- **Harmless library notices are hidden** (a contact's empty about text, a contact who changed phones, a
  status/story that could not be opened). They only appear with `LOG_LEVEL=debug` and `LIB_LOG_LEVEL=debug`.
- **Message that arrived without content:** the service asks the sender and the account's phone for it again.
  The log then says whether it was recovered (`INFO`) or not after 2 minutes (`WARN`), with contact and time:
  in the second case, check the message on the phone.
- **Chat settings out of sync** (pin, archive, mute): the service downloads them again and, if they still do
  not match, asks the phone for a copy, at most once every 6 hours. Sending and receiving are not affected.
- The last 2,000 records also stay in memory: the panel's **Logs** tab and `GET /logs`
  (filter by connection, level and text).

## Memory and CPU

| Service | Default limit | In use (idle, no connections) |
|---|---|---|
| `inova-conecta` | 2 GB (`CONECTA_MEMORY`) | ~10 MB |
| `postgres` | 1 GB (`POSTGRES_MEMORY`) | ~50 MB |
| `rabbitmq` | 1 GB (`RABBITMQ_MEMORY`) | ~110 MB |

- Each online connection uses a few MB. Large media (up to `MEDIA_MAX_MB`) passes through
  memory while sending.
- `GOMEMLIMIT` (`CONECTA_GOMEMLIMIT`, default `1800MiB`) makes Go release memory before
  reaching the container limit. Keep it about 10% below `CONECTA_MEMORY`.
- RabbitMQ stops accepting messages when it uses 60% of its limit or has less than 2 GB of
  free disk (`rabbitmq.conf`). In that case, events wait in the service outbox, with no loss.

## RabbitMQ settings

> [!IMPORTANT]
> The `deploy/rabbitmq.conf` of the Compose already has these values. **If you use your own
> RabbitMQ, or a Compose without that file (like the Docker Hub example), apply them yourself.**
> Without them, everything works at first and breaks as the number of connections grows.

### Values

| Setting | Use | RabbitMQ 4.4 default | Why |
|---|---|---|---|
| `max_channels_per_connection` | `2048` | `256` | Consumers such as InovaWeb open **one channel per queue** on a single connection, and each connection has about 10 queues. With the default, the consumer stops opening queues at about **25 connections** and stops receiving events. |
| `max_connections` | `20000` | no limit | A ceiling against a client stuck in a reconnect loop, far above normal use. |
| `tcp_listen_options.backlog` | `4096` | `128` | Many consumers reconnecting at the same time (after a restart) are not refused. |
| `vm_memory_high_watermark.relative` | `0.6` | `0.6` | Stops accepting messages at 60% of the memory limit instead of crashing. Events wait in the service outbox, with no loss. |
| `total_memory_available_override_value` | same as `RABBITMQ_MEMORY` (`1GB`) | the whole machine | **RabbitMQ does not see the container memory limit.** Without this line, the 60% above is calculated over the whole server: Docker kills RabbitMQ at the container limit before the alarm can protect it. |
| `disk_free_limit.absolute` | `2GB` | `50MB` | Stops accepting messages before the disk fills up. |

Copy them from [`deploy/rabbitmq.conf`](../deploy/rabbitmq.conf).

### Memory limit

- **Always give the RabbitMQ container a memory limit** (`RABBITMQ_MEMORY`), so it cannot starve the database.
- **Tell RabbitMQ that limit** with `total_memory_available_override_value` in `rabbitmq.conf`, with
  the same value. RabbitMQ does not read the container limit: in a test with a 4 GB container on a
  16 GB server, the alarm was set at 10 GB, so it would never fire.
- `RABBITMQ_MEMORY` defaults to `1g`, enough for dozens of connections. With many connections, or
  a consumer that may stay offline for hours (messages pile up in the queues), use `4g` and
  `total_memory_available_override_value = 4GB`.
- Check: `docker exec inova_conecta_rabbitmq rabbitmqctl -q status | grep -i "high watermark"`
  must show 60% of your limit (`0.6 gb` for 1 GB, `2.4 gb` for 4 GB).

### One user per consumer

The Compose creates one user (`RABBITMQ_USER`), used by the service itself. **Do not share it.**
Create one user for each system that consumes the queues and another one for people:

```bash
for u in my-system me; do
  P=$(openssl rand -hex 32)
  docker exec inova_conecta_rabbitmq rabbitmqctl add_user "$u" "$P" >/dev/null
  docker exec inova_conecta_rabbitmq rabbitmqctl set_permissions -p / "$u" ".*" ".*" ".*" >/dev/null
  echo "$u: $P"     # keep it in a password vault
done
docker exec inova_conecta_rabbitmq rabbitmqctl set_user_tags my-system management
docker exec inova_conecta_rabbitmq rabbitmqctl set_user_tags me administrator
```

- Changing the password or the limits of a person's user then never takes down the service or the
  consumer.
- A new user **without permission** on the vhost `/` can sign in to the management page, but every
  connection is refused (`ACCESS_REFUSED`). The `set_permissions` line above avoids that.
- `management` lets the consumer use the management API (port `15672`) to list queues;
  `administrator` is only for people.
- Use `openssl rand -hex 32` for passwords: a `/` breaks the `amqp://` address.

### Check and apply

```bash
# values in effect (expected: 2048, 20000 and 4096)
docker exec inova_conecta_rabbitmq rabbitmqctl -q environment | grep -E "channel_max|connection_max|backlog"

# after editing rabbitmq.conf: restart only RabbitMQ (about 20 seconds)
docker compose restart rabbitmq
```

During the restart, the service keeps the events in its outbox and sends them when RabbitMQ is
back. Consumers must reconnect on their own (InovaWeb does).

### Symptoms

| What you see | Cause | Fix |
|---|---|---|
| The consumer stops receiving events after more connections are added; the log mentions `channel_max` | channel limit per connection | `max_channels_per_connection = 2048` and restart RabbitMQ |
| `ACCESS_REFUSED` or "login refused" | wrong password, or user without permission on the vhost `/` | `set_permissions` (above); check the password in the `amqp://` address |
| Connections in the `blocked` state; events wait in the outbox | memory or disk alarm | raise `RABBITMQ_MEMORY` or free disk space; make sure the consumer is reading |
| The service does not start, invalid address or port for RabbitMQ | a password with `/` or another symbol | generate it with `openssl rand -hex 32` |

## Switching from Evolution Go

Inova Conecta Go answers on the same routes and publishes the same events as Evolution Go.
For the consuming system, switching means changing **address, global key and RabbitMQ**.

**Queue names:** the default is `descriptive` (`<company>.<connection>.<id>.<event>`). If
the consumer only reads the Evolution Go format (`<id>.<event>`), use
`QUEUE_NAMING=classic`.

**Webhook on the internal network:** if the consuming system receives the webhook on the same
machine or a private network (e.g. `http://10.0.0.12:8090/...`), it works with the default settings (the internal
address protection comes off). In production, **turn the protection on** in the panel, **Security** tab >
**Internal addresses**, after allowing that IP or network there (takes effect without restarting;
`OUTBOUND_PROTECTION` and `OUTBOUND_ALLOW_NETWORKS` can give the initial values). With the protection on and
the IP not allowed, the webhook is blocked as an internal address and the events wait in the outbox. Also add the consuming system's IP to **IPs that are never blocked**, so a
wrong key during the switch does not block it. See the [security guide](security.md).

### Before you start

- **Sessions do not move from one service to the other.** Each number pairs again (QR or
  code) on Inova Conecta Go.
- **Both can stay linked to the same number.** Each one shows up as a device under "Linked
  devices" (the phone accepts up to 4). If Evolution Go is only **stopped** (not logged
  out of the device), you can go back to it without a new QR, as long as it is within a
  few days.
- **If the consuming system accepts only one server** (one address and one RabbitMQ for
  everything), all connections switch at once. To switch one by one, the consumer must
  accept one server per connection.

### Steps

1. **Run in parallel.** Inova Conecta Go on another port (or another VPS), with its own
   RabbitMQ. Evolution Go keeps serving.
2. **Test without customers.** A test installation of the consuming system pointed at
   Inova Conecta Go, with a test number: receive and send text, media, buttons;
   disconnect and reconnect; restart the container.
3. **Watch for 1 or 2 days** in the panel and on `/metrics`: drops, stuck events, sending
   errors.
4. **Switch window** (low-traffic hours, customers warned):
   1. in the consuming system, change address, global key and RabbitMQ to Inova Conecta Go's;
   2. create the connections and pair each number;
   3. check that messages arrive on each one;
   4. **stop** the Evolution Go container (`docker stop`), **without** disconnecting the numbers.
5. **Roll back if needed:** start Evolution Go and restore the old settings in the
   consuming system. Its sessions are still valid.
6. **After 1 to 2 weeks without problems:** remove Evolution Go from the phone ("Linked
   devices") and shut it down for good.
