# Web panel

**English** · **[Português (Brasil)](pt-BR/painel.md)**

Inova Conecta Go ships with its own web panel, embedded in the binary at `/painel/`
(React + Vite + Tailwind + Magic UI, source in `web/`). It works **on its own**: from the
panel you can create and pair connections, set webhooks, events and RabbitMQ, diagnose
problems and try every API route.

## Tabs

Top navigation: **Home**, **Connections**, **Server**, **Security**, **Alerts**, **Backup**, **Logs**, **Explore API** and
**Reference**, plus an **account menu** (server, light/dark/system theme, language, sign out).
Every screen has the credits footer: "Inova Conecta Go · © 2027 InovaWeb · Developed by
InovaWeb · License GPL-3.0" (in Portuguese: "Desenvolvido por InovaWeb · Licença GPL-3.0"; see
[NOTICE](../NOTICE)), followed by a **♥ Support the project** link to the GitHub Sponsors page.

## Server: MCP key

In the **Server** tab, the **MCP key** block generates the MCP's own key (shown only once), replaces it
(the old one stops immediately) or revokes it, without restarting. The global key does not work on MCP.
See the [security guide](security.md#5-mcp-key).

## Security

The **Security** tab controls the failed-attempt limit: how many wrong keys in 1 minute block an IP (0 turns it
off) and for how long (2 min, 10 min, 15 min, 1 hour or any value up to 7 days). It lists the IPs blocked now
(reason, since, until) with an **Unblock** button, the IPs that are never blocked, and your IP as the server sees
it, with a button to never block it. Details in [api.md](api.md#failed-attempt-limit).

The same tab controls the **internal address protection** (SSRF): a list of allowed internal IPs or networks
(e.g. the system that receives the webhook) and the switch to turn the protection on or off. It comes **off** in
a new installation (the block shows **off** with a yellow notice); turning it on is recommended in production.
Both take effect immediately. See [api.md](api.md#internal-address-protection-ssrf).

The panel is served with security headers (Content-Security-Policy, X-Frame-Options, X-Content-Type-Options,
Referrer-Policy), so it cannot be embedded in another site.

## Language

The panel is in **English** and **Brazilian Portuguese**. Pick it with the flag buttons on the
sign-in screen or in the account menu; the whole screen switches right away. The choice is kept
in the browser (on the first visit, the browser's language decides). The panel sends
`Accept-Language` to the API, so the diagnostics checklist and the error messages come in the
same language, and the Reference and the Explorer read the OpenAPI file of that language.

### Sign in
- **API URL** and **API Key** (`GLOBAL_API_KEY`) fields.
- The key stays only in that browser tab (`sessionStorage`) and goes in the `apikey`
  header of every call; closing the tab signs out.

### Home
- Totals: connections, connected, waiting for pairing, with problems.
- **Server** card: version, uptime, RabbitMQ, stuck events, ffmpeg, MCP and the RabbitMQ
  queue limit.
- A warning appears when a RabbitMQ queue reaches the limit (oldest messages are being dropped).

### Connections
- When the page opens, **no connection is selected**: the center shows "Select a
  connection"; details appear only after clicking one in the list.
- The list has **its own scroll** (tested with 400 connections), with search by name,
  number or company and filters All / Online / Stopped.
- The **pencil** next to the name renames the connection without disconnecting it (with RabbitMQ on, it
  warns that the queue names change too).
- Details of the selected connection, by section:
  - **Overview:** number, profile, company, webhook, RabbitMQ, creation date and the
    connection key (hidden, with show/copy and "generate new key");
  - **Number health:** green, yellow or red compared with the number's own normal, with the reasons, what to do and
    the last 30 days. The heart in the list shows the same color. Rules in [api.md](api.md#number-health);
  - **Diagnostics:** checklist with what to do, **Reconnect**, **Test webhook**, **Clear**
    (deletes the status history and logs of the connection), status history (last 15;
    the server keeps 7 days) and recent logs (last 40, in memory);
  - **Connect:** QR code on screen (up to 4, "QR x of 4") or a **pairing code**;
  - **Events:** webhook URL, RabbitMQ on/off, company, and the events to send, each card
    with an explanation of what it reports;
  - **Options:** always online, reject calls (and the message), mark as read, ignore
    groups, ignore status;
  - **Proxy:** HTTP, HTTPS or SOCKS5 per connection;
  - **Test:** send a test message;
  - **Danger zone:** disconnect, log out of the device, delete (with confirmation).
- **New** connection: name, company, optional key and proxy.

### Server
- **MCP:** turn `/mcp` on/off and read-only mode, instantly and saved in the database
  (`MCP_ENABLED`/`MCP_READONLY` only give the initial value). Shows the MCP address, a
  ready `claude mcp add` command and `.mcp.json`, and the list of tools.
- **RabbitMQ queue limit:** maximum messages per queue (e.g. 15000; empty or 0 = no
  limit). Past the limit, RabbitMQ drops only the oldest messages. Queues at the limit
  are listed with a warning. See [api.md, RabbitMQ queue limit](api.md#rabbitmq-queue-limit).
- **AI actions (MCP):** everything an AI did through MCP (90 days), with a filter.

### Alerts
- Telegram, e-mail (SMTP) and webhook, each with **Send test**. For Telegram, **Find chat** discovers the chat ID.
- Minutes offline before alerting, "back online" notice, failed backups, number health and which connections alert.
  See [api.md, Alerts](api.md#alerts).

### Backup
- Automatic copy every day, copy now, download, restore (stored item or file) and S3.
- **Stop connections and download**: move to another server without scanning the QRs again.
  See [production.md](production.md#backup-and-restore).

### Logs
- Server logs live (no secrets), filtered by connection, level, period and text.

### Explore API
- Request bar, route palette (`Ctrl+K`), body and response side by side, and history.
  Read from the generated OpenAPI (`web/scripts/gen-openapi.mjs`).

### Reference
- Three columns: index, explanation, and cURL / JavaScript / Python examples with the
  response. Includes the **Events (webhook and RabbitMQ)** section: envelope, `identity`,
  what comes in `data` for each event, and the events that always go over webhook
  (`InstanceUpdated`, `HistoryImport`, `HistoryMessages`, `HistoryContacts`).

## Real time and new versions

- The panel opens `GET /server/events` (SSE) and reloads Home, Connections and the open
  connection whenever something changes in a connection, whether from the panel, the API,
  MCP or the connection itself. Periodic polling (15 s) is only a fallback.
- `index.html` is served with `Cache-Control: no-store` and the hashed `assets/` files with
  `immutable`. The open panel compares its build with `panel` in `GET /health`; when it
  changes, a hidden tab reloads itself and a visible one shows "new version · update now".

See [api.md, section 11](api.md#11-web-panel).
