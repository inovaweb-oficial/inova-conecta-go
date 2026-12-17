# Security guide

**English** · **[Português (Brasil)](pt-BR/seguranca.md)**

Everything that protects an Inova Conecta Go installation, how to set it up and how to fix
the usual problems on your own. The routes are detailed in [api.md](api.md); the installation
in [docker.md](docker.md) and [production.md](production.md).

## Contents

1. [Checklist for production](#1-checklist-for-production)
2. [Keys](#2-keys)
3. [Failed-attempt limit (IP blocking)](#3-failed-attempt-limit-ip-blocking)
4. [Internal address protection (SSRF)](#4-internal-address-protection-ssrf)
5. [MCP key](#5-mcp-key)
6. [HTTPS and the real client IP](#6-https-and-the-real-client-ip)
7. [Error messages and panel headers](#7-error-messages-and-panel-headers)
8. [Troubleshooting](#8-troubleshooting)
9. [What changed in this version](#9-what-changed-in-this-version)

---

## 1. Checklist for production

| | What to do | Where |
|---|---|---|
| 1 | `GLOBAL_API_KEY` with **at least 32 characters** (`openssl rand -hex 32`) | `.env` |
| 2 | **HTTPS** in front of the service; port `8095` not open to the internet | [production.md](production.md#https-with-a-reverse-proxy) |
| 3 | Behind a proxy: `TRUSTED_PROXIES` with the proxy's IP | `.env` |
| 4 | Turn on the **internal address protection**, allowing first the webhook's IP if it is on the internal network | panel, **Security** tab |
| 5 | Your system's server in **IPs that are never blocked** | panel, **Security** tab |
| 6 | MCP only if you use it, with the **MCP key** (never the global key) | panel, **Server** tab |

---

## 2. Keys

| Key | Where it comes from | What it opens |
|---|---|---|
| **Global** (`GLOBAL_API_KEY`) | `.env`, minimum **32 characters** | the whole API and the panel. **Not** MCP. |
| **Connection** | created with the connection (panel or API) | only that connection, in the API and in MCP |
| **MCP** | generated in the panel, **Server** tab | MCP with full access; revocable without restarting |
| **Metrics** (`METRICS_KEY`, optional) | `.env` | only `GET /metrics` |

- Keys go in the `apikey` header (or `Authorization: Bearer <key>`).
- The service **does not start** with a global key shorter than 32 characters; the log says so and
  shows how to generate one.
- Connection keys are stored as a hash plus an encrypted copy; the MCP key only as a hash (it is shown
  once, when generated).
- To replace the global key: change it in `.env`, restart the service and update every system that uses
  it. To replace a connection key: panel, connection > **Overview** > **Generate new key**.

---

## 3. Failed-attempt limit (IP blocking)

Every **wrong key** counts against the IP that sent it, on every route that takes a key: native API,
Evolution-format API, MCP and `/metrics`. Requests **without** a key do not count.

When an IP reaches the limit within **1 minute**, it is **blocked** for a while: every call from it
answers **`429`** with the `Retry-After` header (seconds left), **even with the right key**.

| Setting | Default | Range |
|---|---|---|
| Wrong keys in 1 minute that block | **10** | 0 to 1000 (**0 turns blocking off**) |
| Block time | **15 minutes** | 1 minute to 7 days |
| IPs that are never blocked | none | IPs or networks (CIDR) |

### The Security tab

Panel > **Security**:

- **IPs blocked now:** IP, reason (how many wrong keys and on which route), since when and until when,
  and the **Unblock** button. Unblocking takes effect immediately.
- **Blocking rule:** number of attempts and block time (buttons 2 min, 10 min, 15 min, 1 hour, or type
  any value). **Save rules** applies it immediately, without restarting.
- **IPs that are never blocked:** one per line. Put the server of the system that uses the API here, so a
  wrong key on its side never takes it down. Adding a blocked IP to this list releases it right away.
- **Your IP, as seen by the server**, with the **Never block this IP** button.

Good to know:

- Blocks are kept in memory: **restarting the service clears them all**. The rules and the never-block
  list are saved in the database.
- A blocked IP still opens the panel and `/health`, but its API calls get `429`. If **your own browser**
  is blocked, unblock it from another IP (another network, phone) or wait for the time to pass.
- Through the API: `GET /server/security`, `PUT /server/security` (`maxFailures`, `blockSeconds`,
  `allowIPs`) and `DELETE /server/security/blocked/{ip}`, all with the global key.

---

## 4. Internal address protection (SSRF)

Some features make **the server** fetch an address that comes from the API: media by URL (`/send/media`,
stickers, button and carousel images), link preview, profile picture and the **webhook** (including
**Test webhook** and the diagnostics check). Without protection, anyone with a key could point them at the
internal network (e.g. `http://169.254.169.254`, the cloud metadata, or `http://127.0.0.1:15672`, the
RabbitMQ management) and receive the content back as a message.

**The protection comes OFF in a new installation**, so everything works on the first run, including a
webhook on the same machine or a private network. **In production, turn it on.** When on, these addresses
are blocked: loopback (`127.0.0.0/8`, `::1`), private networks (`10/8`, `172.16/12`, `192.168/16`,
`fc00::/7`), link-local (`169.254/16`, `fe80::/10`), CGNAT (`100.64/10`), multicast, reserved and
documentation ranges, and NAT64. The check runs on the IP already resolved by DNS, before each connection,
including **every redirect**.

### Turning it on (recommended in production)

1. Panel > **Security** > **Internal addresses (SSRF)**. While off, the block shows **off** with a yellow
   notice.
2. **First** list what must stay reachable on the internal network, e.g. the system that receives your
   webhook: in **Allowed internal IPs or networks**, one per line, an IP (`10.0.0.12`) or a network
   (`172.18.0.0/16`). Allow only what is needed. Click **Save allowed networks**.
3. Click **Turn protection on**. The block shows **protected**. It takes effect **immediately, without
   restarting**; connections already open to an address that is no longer allowed are closed.
4. On each connection with a webhook, **Diagnostics** > **Test webhook** to confirm it still arrives.

To start already protected (e.g. automated installs), set `OUTBOUND_PROTECTION=true` and, if needed,
`OUTBOUND_ALLOW_NETWORKS` in `.env`. Both are only **initial values**: once saved in the panel, the
database wins. An invalid `OUTBOUND_ALLOW_NETWORKS` stops the service at startup with a message saying
which item is wrong.

### Turning it off

The same block has **Turn protection off** (asks for confirmation; the log records a warning). While off,
the service calls **any** address.

Through the API: `PUT /server/security` with `outboundEnabled` (true/false) and `outboundAllow` (list).

---

## 5. MCP key

MCP (`/mcp`) lets an AI operate the service. It has **its own key**, separate from the global key:

1. Panel > **Server** > turn **Enable MCP** on.
2. In **MCP key**, click **Generate MCP key**. The key (`icmcp_...`) is shown **only once**: copy it then.
3. Configure the AI client with it (the panel shows the ready command for Claude Code).

- **The global key does not work on MCP** (`401` with a message saying to use the MCP key). This keeps
  the key that controls everything out of AI conversations.
- A **connection key** also works on MCP, limited to that connection.
- **Leaked?** **Generate new key** (the old one stops immediately) or **Revoke**. Neither restarts the
  service nor affects the API.
- Destructive actions still ask for a confirmation code in the conversation, and everything is logged in
  **AI actions (MCP)** for 90 days (caller shown as `chave do MCP` / MCP key).

---

## 6. HTTPS and the real client IP

The service speaks plain HTTP on port `8095`, like Evolution Go. **In production, put a reverse proxy
with HTTPS in front** and do not leave `8095` open to the internet: the panel login and every API call
send the key in a header, readable without HTTPS. Ready examples for Caddy, Nginx and Traefik in
[production.md](production.md#https-with-a-reverse-proxy).

With a proxy in front, every request arrives with the **proxy's IP**. Set `TRUSTED_PROXIES` with the
proxy's IP (or network) so the service reads the client's real IP from `X-Forwarded-For` / `X-Real-IP`.
Without it, one block in the failed-attempt limit would hit **everyone**. Those headers are only trusted
when the connection comes from a listed proxy, so a client cannot fake its IP.

---

## 7. Error messages and panel headers

- **Generic internal errors:** an unexpected failure answers `500` with `erro interno` (native API, or
  `internal error` with `Accept-Language: en`) or `internal error` (Evolution-format API). The detail
  (database, library) goes **only to the server log**: see **Logs** in the panel. Expected messages stay
  as they were (e.g. `no active session found`, validation errors `400`). **Exception:** when a message
  fails to **send** on the Evolution-format API (`/send/*`, reaction, delete, edit), the `500` keeps the
  **real error text** from the messaging library (e.g. `server returned error 479`), as Evolution Go does,
  so whoever integrates can see why the message did not go out.
- **Panel security headers:** the panel is served with `Content-Security-Policy`, `X-Frame-Options: DENY`,
  `X-Content-Type-Options: nosniff` and `Referrer-Policy: no-referrer`. It cannot be embedded in another
  site (protection against clickjacking).

---

## 8. Troubleshooting

| Symptom | Cause | What to do |
|---|---|---|
| The service does not start: `GLOBAL_API_KEY ... pelo menos 32 caracteres` | global key shorter than 32 characters | generate one with `openssl rand -hex 32`, put it in `.env`, update the systems that use it, restart |
| The service does not start: `OUTBOUND_ALLOW_NETWORKS` or `TRUSTED_PROXIES` invalid | a typo in the list | fix the item the message points to (IP or CIDR, comma-separated) |
| API answers `429 too many attempts with an invalid key` | the IP sent too many wrong keys | fix the key on that system; unblock it in **Security**; add it to **IPs that are never blocked** |
| My own browser got `429` | your IP was blocked | unblock from another IP, wait for the time, or restart the service |
| Everyone got blocked at once | proxy in front without `TRUSTED_PROXIES` | set `TRUSTED_PROXIES` with the proxy's IP and restart; unblock the proxy's IP |
| Webhook stopped receiving events after turning the protection on; diagnostics show **Internal address blocked** | the webhook is on the internal network | add its IP in **Security** > **Internal addresses** (or turn the protection off) |
| Sending media by URL fails with `internal address blocked` | protection on and the URL points to the internal network | use a public URL, send the file directly (multipart/base64), or allow that network |
| MCP answers `401 a chave global não vale no MCP` | the AI client uses the global key | generate the MCP key in **Server** and use it |
| MCP stopped working after a key change | the MCP key was regenerated or revoked | update the AI client with the new key |
| API answers `500 internal error` | unexpected internal failure | see **Logs** in the panel (or `docker compose logs`) for the detail |
| Sending a message answers `500` with a library error (e.g. `server returned error 479`) | the messaging server refused the message | the text says why; check the number, the connection (**Diagnostics**) and the message content |

---

## 9. What changed in this version

| Before | Now |
|---|---|
| Any number of wrong keys | **IP blocked** after 10 wrong keys in 1 minute, for 15 minutes (configurable) |
| No security screen | **Security** tab: blocked IPs, unblock, rules, never-block list, internal address protection |
| Server fetched any URL (media, preview, webhook) | **Internal address protection** you can turn on in the panel (off by default; recommended in production), with allowed networks |
| — | protection and allowed networks are set in the panel; `OUTBOUND_PROTECTION` and `OUTBOUND_ALLOW_NETWORKS` are only initial values |
| MCP accepted the global key | MCP uses **its own key**; the global key is refused there |
| `GLOBAL_API_KEY` with 16+ characters | **32+ characters** (the service does not start otherwise) |
| `500` showed the internal error text | `500` shows a **generic message**; the detail stays in the log (message send failures still show the real error) |
| Panel without security headers | **CSP, X-Frame-Options, nosniff, Referrer-Policy** |
| Real client IP not considered | **`TRUSTED_PROXIES`** reads it from the proxy headers |
| HTTPS not documented | **reverse proxy guide** (Caddy, Nginx, Traefik) |

Nothing was removed from the API: every route and event keeps working. The breaking points when
updating are: the **global key length** (32+), **MCP clients** that used the global key (generate the
MCP key). The internal address protection comes off, so nothing changes for webhooks until you turn it
on; when you do, allow the internal webhooks first.
