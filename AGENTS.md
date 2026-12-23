# AGENTS.md

Instructions for AI assistants (Claude, ChatGPT, Codex, Cursor, Copilot and others) that install,
operate or change Inova Conecta Go. People can read it too: it is the short version of the docs.

Inova Conecta Go is a messaging API written in Go on top of whatsmeow, with an embedded web panel,
an MCP server, and event delivery by webhook and RabbitMQ. License: GPL-3.0-only with the extra
terms in [NOTICE](NOTICE).

## Where things are

| Topic | Document |
|---|---|
| First installation, step by step | [docs/docker.md](docs/docker.md) |
| Production: HTTPS, firewall, backup, metrics, memory, **RabbitMQ settings** | [docs/production.md](docs/production.md) |
| Routes, configuration variables | [docs/api.md](docs/api.md) |
| Events and queue names | [docs/events.md](docs/events.md) |
| Keys, IP blocking, internal address protection (SSRF) | [docs/security.md](docs/security.md) |
| How it works inside | [docs/how-it-works.md](docs/how-it-works.md) |
| Code contributions | [CONTRIBUTING.md](CONTRIBUTING.md) |

Every document has a Brazilian Portuguese version in `docs/pt-BR/`. Answer the user in their language.

## Installing and operating: rules

1. **Use the Compose in `deploy/`** (`docker-compose.yml`, `.env.example`, `rabbitmq.conf`). Images have
   exact versions; never change them to `latest`.
2. **Generate every password and key with `openssl rand -hex 32`. Never use Base64.** The PostgreSQL
   and RabbitMQ passwords go inside `postgres://` and `amqp://` addresses, and a `/` breaks them: the
   service does not start.
3. **`TOKEN_ENCRYPTION_KEY` never changes after the first start.** With another key, the saved
   connection keys become unreadable. Tell the user to keep it in a password vault: a database backup
   is useless without it.
4. **`GLOBAL_API_KEY` needs at least 32 characters.** Never write keys or passwords in files that go
   to git, in docs or in chat logs.
5. **Keep a daily backup outside the server.** The panel's **Backup** tab makes one every day: turn on S3 there or
   copy it out, and keep `/backups` on a volume (the Compose in `deploy/` does). The database holds the sessions:
   losing it means pairing every number again with a QR code.
6. **Put HTTPS in front** (Caddy, Nginx or Traefik) and set `TRUSTED_PROXIES` to the proxy IP, so the
   failed-attempt limit sees each client's real IP.

## RabbitMQ: required settings

Full explanation: [docs/production.md, RabbitMQ settings](docs/production.md#rabbitmq-settings).

- **Always use the values of [`deploy/rabbitmq.conf`](deploy/rabbitmq.conf)**, also on a RabbitMQ the user
  already has:

  ```ini
  vm_memory_high_watermark.relative = 0.6
  total_memory_available_override_value = 1GB   # equal to the container memory limit
  disk_free_limit.absolute = 2GB
  max_channels_per_connection = 2048
  max_connections = 20000
  tcp_listen_options.backlog = 4096
  ```

- **`max_channels_per_connection = 2048`:** RabbitMQ 4.4 defaults to 256. Consumers that open one channel
  per queue (InovaWeb does) stop receiving events at about 25 connections.
- **`total_memory_available_override_value` must equal the container memory limit** (`RABBITMQ_MEMORY`).
  RabbitMQ does not read the container limit; without this line the memory alarm is calculated over the
  whole server and never fires before Docker kills the container. Check with
  `rabbitmqctl -q status | grep -i "high watermark"`: it must show 60% of the limit.
- **Never run RabbitMQ without a memory limit.**
- **One RabbitMQ user per consumer**, plus one for people. Never share the service user
  (`RABBITMQ_USER`). Every new user needs `set_permissions -p / <user> ".*" ".*" ".*"`; without it, logins
  are refused with `ACCESS_REFUSED`.
- After editing `rabbitmq.conf`: `docker compose restart rabbitmq`. Events wait in the service outbox,
  nothing is lost.

## Connected systems

- A system that calls the API with wrong keys (for example, keys from another API after a migration)
  gets its **IP blocked after 10 failures** (HTTP `429`). If that system is trusted, add its IP in the
  panel, **Security** tab, under IPs that are never blocked.
- Webhook and RabbitMQ work together or separately; each destination is independent.
- **A WhatsApp session must never run in two places at the same time.** Stop it in one place before
  starting it in the other.
- Inova Conecta Go answers the same routes as Evolution Go. Switching: see
  [docs/production.md, Switching from Evolution Go](docs/production.md#switching-from-evolution-go).

## Changing the code

- Go 1.27 (`go vet ./... && go test ./...`) and the panel in `web/` (`npm ci && npm run build`).
- Every new route or event goes into `docs/api.md` and its pt-BR version, the panel **Reference** and
  `openapi.json` (`web/scripts/gen-openapi.mjs`). Details in [CONTRIBUTING.md](CONTRIBUTING.md).
- Keep the credit "© 2027 InovaWeb · Desenvolvido por InovaWeb" visible in the panel and do not present
  a modified version as the official one ([NOTICE](NOTICE)).
- Commits, changelog and release notes in English.
