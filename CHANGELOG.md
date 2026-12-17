# Changelog

All notable changes to Inova Conecta Go. Details and how-tos in the
[security guide](docs/security.md) and in [docs/api.md](docs/api.md).

## Unreleased

### Added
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
- Docs: security guide, reverse proxy with HTTPS (Caddy, Nginx, Traefik), panel screenshots.

### Changed
- **`GLOBAL_API_KEY` must have at least 32 characters** (was 16). The service does not start otherwise.
- **MCP no longer accepts the global key**: use the MCP key or a connection key.
- **Unexpected `500` errors answer a generic message** (`erro interno` / `internal error`); the detail
  stays in the server log. Exception: **message send failures** on the Evolution-format API (`/send/*`,
  reaction, delete, edit) keep returning the real error text, as Evolution Go does.
- The panel is served with security headers (CSP, `X-Frame-Options`, `X-Content-Type-Options`,
  `Referrer-Policy`).

### Upgrading
1. Make sure `GLOBAL_API_KEY` has 32+ characters (`openssl rand -hex 32`).
2. In production, turn on the internal address protection in **Security** > **Internal addresses**; if your
   webhook receiver is on the internal network, allow its IP there first.
3. If an AI uses MCP with the global key, generate the MCP key in **Server** and switch to it.
4. Behind a reverse proxy, set `TRUSTED_PROXIES`.

## 1.0.0

First release.
