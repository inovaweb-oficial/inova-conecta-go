# How Inova Conecta Go works

**English** · **[Português (Brasil)](pt-BR/funcionamento.md)**

Behavior inside: architecture, connection rules, statuses, keys, the LID + number rule and
the project phases. The route and event reference is in [api.md](api.md); running it in
production, in [production.md](production.md).

## Overview

```
Your system ──HTTP──► Inova Conecta Go ──► whatsmeow ──► messaging servers
                           │
                        Postgres (connection records + session keys)
```

- **Session manager** (`internal/session`): one session per connection; pairing by QR or
  code; reconnection by whatsmeow itself (growing backoff and a forced reconnect after
  3 minutes without keepalive).
- **Records** (`internal/instances`): table `ic_instances`. The encryption keys live in the
  `whatsmeow_*` tables, created by the library in the same database.
- **API** (`internal/httpapi`): REST with a global key and per-connection keys.

### Behavior rules

1. **Start with no clicks:** on startup, it reads the paired, active connections from
   Postgres and reconnects all of them, one by one (`RESTORE_DELAY_MS` between them). The
   API already answers meanwhile.
2. **QR never loops:** startup does **not** generate a QR for an unpaired connection. When
   pairing, **at most 4** QR codes are generated (`QR_MAX_CODES`, 1 to 4). If nobody scans
   up to the last one, the connection **stops** (status `qr_expired`) and only comes back
   with a new connect request, which starts again from QR 1.
3. **Logged out from the phone** (`logged_out`): the keys are deleted and the connection
   does not come back on its own.
4. **Another connection with the same session** (`replaced`): this one stops and does not
   fight the other.
5. **Stopping the service** (SIGTERM) closes the connections without changing anything: on
   the next start they come back.
6. **Events are not lost:** the server only gets the "received" for a message after the
   event has been published (`SynchronousAck`). If RabbitMQ or the webhook is down, the
   event goes to the outbox in Postgres (`ic_outbox`) and is delivered when the destination
   comes back, **in the same order**, destination by destination (it is dropped only after
   7 days for RabbitMQ and 24 h for webhooks).
7. **How the device presents itself:** when pairing, as a Chrome browser, with the name
   `DEVICE_NAME` (what shows under "Linked devices") and the library's web client version.
   At login it sends the whatsmeow default, unchanged.
8. **`500 / biz vname fetch error` at login:** a failure **inside the messaging server**
   while fetching the business name of a Business account (it arrives 15 to 30 s after
   login). The library treats it as temporary and retries with growing backoff; nothing to
   do on our side.

### Statuses

| Status | Meaning |
|---|---|
| `created` | created, never connected |
| `connecting` | opening the connection |
| `qr` | waiting for the QR or code to be read |
| `connected` | connected and ready |
| `reconnecting` | dropped; the library is trying to come back |
| `disconnected` | stopped (API request or failure) |
| `logged_out` | logged out of the device; must pair again |
| `qr_expired` | QR limit reached without a scan; session closed |
| `banned` | temporary account block |
| `replaced` | another connection opened with the same session |

**Full API documentation** (installation, configuration, every route, events and limits):
[api.md](api.md). **Production** (Docker Compose, firewall, backup, metrics, logs):
[production.md](production.md).

## Access keys

Header `apikey: <key>` (or `Authorization: Bearer <key>`).

- **Global key** (`GLOBAL_API_KEY`, set in Docker Compose, at least 32 characters): full access,
  including creating, listing and deleting connections. It does not work on MCP.
- **MCP key**: generated in the panel (**Server** tab), only for `/mcp`; stored as a hash, revocable
  without restarting.
- **Connection key**: given when creating the connection or generated. The database keeps
  its **sha256 hash** (to check it) and an **encrypted copy** with AES-256-GCM
  (`TOKEN_ENCRYPTION_KEY`), because the webhook sends the key in clear text in the
  `instanceToken` field, as other APIs of this kind do. It only works for that
  connection's `/instances/{id}/...` routes.

## Phases

| Phase | Status | Delivered |
|---|---|---|
| 0. Proof of concept | done | connect by QR, receive and send text |
| 1. Session manager | done | many connections, session in Postgres, QR and code, reconnection, reconnect everything on start, QR limit, global key and per-connection key |
| 2. Outgoing events | done | messages, receipts and connection status published to RabbitMQ and webhook without losing messages. **Full contract in [events.md](events.md)**. LID + number rule (below). Descriptive queue names `<company>.<connection>.<id>.<event>`, with company and connection name inside every event |
| 3. Sending API | done | `/instance`, `/send/*` (including buttons and carousel), `/message`, `/user` routes in the market format: media, sticker, location, contact, reaction, edit, delete, mark as read, presence, number check, profile picture |
| 4. Web panel | done | at `/painel/`, embedded in the binary: connections, QR/code, settings, events, proxy, logs, diagnostics, API Explorer and Reference; MCP server at `/mcp` for AI. The service does not store or show chat history: it only relays messages over webhook and RabbitMQ, and the consuming system keeps the conversations. Screens in [panel.md](panel.md) |
| 5. Operations | done | production Docker Compose (service + Postgres + RabbitMQ), `/health`, Prometheus `/metrics`, JSON logs ([production.md](production.md)) |
| 6. Maintenance | ongoing | routine to update whatsmeow (bump the version, test, publish) |

### LID + number rule in every event

The same person can appear under two addresses: the **LID** (internal identifier, e.g.
`10000000000001@lid`) and the **phone number** (e.g. `5511999999999@s.whatsapp.net`). Every
event sent to the consuming system **always carries both fields** for every person
involved (chat, sender, recipient, group participant):

1. Before sending, look up the link in whatsmeow:
   - first the alternate address already in the message (`MessageInfo.SenderAlt` / `RecipientAlt`);
   - then the device's link table (`Store.LIDs.GetPNForLID` / `GetLIDForPN`).
2. Found: fill in both fields.
3. Not found: send only what came (only the LID or only the number), with the **other field
   empty** (`""`), never missing and never made up.

The receiving system stores whatever arrives: both, only the number or only the LID.

## Security

- No secrets in the repository: `.env` is ignored; use `.env.example` as the template.
- Logs never record message content.
- SQL queries always use parameters.
- **Failed-attempt limit** (`internal/authguard`): wrong keys counted per IP; over the limit the IP gets `429` for a while. Rules and the never-block list in the database (`ic_settings`), blocks in memory. Behind a proxy, `TRUSTED_PROXIES` gives the real client IP.
- **Internal addresses** (`internal/netguard`): every outgoing fetch built from API data (media, link preview, profile picture, webhook) checks the resolved IP on each connection; on/off and allowed networks in the panel.
- **Errors and headers:** unexpected `500` answers a generic message (detail in the log); the panel is served with CSP, `X-Frame-Options`, `X-Content-Type-Options` and `Referrer-Policy`.

Full guide: [security.md](security.md).
