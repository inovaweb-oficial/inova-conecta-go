# Events

**English** · **[Português (Brasil)](pt-BR/eventos.md)**

What Inova Conecta Go publishes for each connection, how it is delivered, and what comes in
each event. The panel's **Reference** tab shows the same summary; examples are in
[api.md, section 8](api.md#8-events-rabbitmq-and-webhook).

## 1. Transport

### RabbitMQ

| Item | Value |
|---|---|
| Queue name (default, `QUEUE_NAMING=descriptive`) | `<company>.<connection>.<instanceId>.<event>`, all lowercase, e.g. `acme.sales.9ce35207-e415-4518-8783-4533f25568d8.message` |
| Queue name (`QUEUE_NAMING=classic`) | `<instanceId>.<event>`, the format used by Evolution Go |
| Queue type | `durable: true`, argument `x-queue-type: quorum` (a consumer that declares the queue must use the same arguments) |
| Publishing | default exchange (`""`), routing key = queue name, `deliveryMode: persistent`, `content-type: application/json` |
| Who creates the queues | the service, when publishing; the 10 main queues (`message`, `receipt`, `connected`, `disconnected`, `loggedout`, `qrcode`, ...) are declared when the connection connects |

Company and connection go into the name "clean": lowercase, no accents, only
`a-z 0-9 _ -` (spaces become `-`), up to 40 characters each. The dot is only a separator.
When a connection (or its company) is renamed, the next events go to queues with the new name; the ID in
the name and the company/connection name inside every event keep it traceable. The main queues are created
**before** the `InstanceUpdated` notice goes to the webhook. The old queues stay, because they may hold events
not read yet: finish reading them, and they are deleted together with the connection. **A system that reads
queues by a fixed name must be updated after a rename**; one that finds them by the connection ID keeps working.

### Webhook

- `POST` to the connection's webhook URL, body = **the same envelope** as RabbitMQ.
- Every event published to RabbitMQ is published **before** the same event goes to the webhook.
- If the destination is down, the event waits in the outbox (Postgres) and is delivered
  later **in order** (dropped only after 7 days for RabbitMQ and 24 h for webhooks).

### Subscription

Each connection chooses what to receive (`events` in `PUT /instances/{id}/settings`,
`subscribe` in `POST /instance/connect`, or the **Events** section in the panel). With
nothing chosen, the default is `MESSAGE`, `READ_RECEIPT`, `CONNECTION`, `QRCODE`,
`PICTURE`. `ALL` selects everything.

| Subscription | Events published |
|---|---|
| `MESSAGE` | `Message` (every chat, including groups) and `ButtonClick` |
| `SEND_MESSAGE` | `SendMessage` |
| `READ_RECEIPT` | `Receipt` |
| `CONNECTION` | `Connected`, `PairSuccess`, `Disconnected`, `LoggedOut`, `ConnectFailure`, `TemporaryBan`, `OfflineSyncCompleted`, `KeepAliveTimeout`, `KeepAliveRestored` |
| `QRCODE` | `QRCode`, `QRTimeout`, `QRSuccess` |
| `PICTURE` | `Picture` |
| `CONTACT` | `Contact`, `PushName` |
| `PRESENCE` | `Presence` |
| `CHAT_PRESENCE` | `ChatPresence`, `Archive` |
| `CALL` | `CallOffer`, `CallOfferNotice`, `CallAccept`, `CallTerminate`, `CallRelayLatency` |
| `GROUP` | `GroupInfo`, `JoinedGroup`. Without `MESSAGE`, `SEND_MESSAGE` or `READ_RECEIPT`, `GROUP` allows those events when they come from a group |
| `LABEL` | `LabelEdit`, `LabelAssociationChat`, `LabelAssociationMessage` |
| `NEWSLETTER` | `NewsletterJoin`, `NewsletterLeave` (and messages and receipts from channels, as in `GROUP`) |
| `BUTTON_CLICK` | `ButtonClick` |
| `STORY` | `Story` (a story posted or deleted from the phone) |
| `VIEW_ONCE` | `ViewOnce` (notice of a view-once message, without the content) |

`HISTORY_SYNC` and `USER_ABOUT` were removed: they are accepted and ignored.

**Always over webhook, no subscription needed:** `InstanceUpdated` (configuration changed),
`HistoryImport`, `HistoryMessages` and `HistoryContacts` (chat history import). See
[section 4.10](#410-webhook-only-events).

## 2. Envelope (every event)

```json
{
  "event": "Message",
  "instanceId": "9ce35207-e415-4518-8783-4533f25568d8",
  "instanceName": "sales",
  "tenant": "acme",
  "instanceToken": "<connection key, in clear text>",
  "state": "Read",
  "data": { }
}
```

| Field | Meaning |
|---|---|
| `event` | event name in PascalCase |
| `instanceId` | the connection ID (use it to find the connection) |
| `instanceName` | connection name **at the time of the event** |
| `tenant` | company of the connection |
| `instanceToken` | the connection key, so a webhook receiver can validate the sender |
| `state` | only in `Receipt` |
| `data` | the event content (below) |

## 3. LID + number rule (`identity`)

The same person can appear under two addresses: the **LID** (internal identifier) and the
**phone number**. Every event carries **both addresses** of every person involved in an
`identity` object inside `data`:

```json
"identity": {
  "chat":   { "lid": "10000000000001@lid", "phone": "5511999998888@s.whatsapp.net" },
  "sender": { "lid": "10000000000001@lid", "phone": "" }
}
```

1. The link is looked up **before** publishing: first the alternate address already in the
   event (`SenderAlt`, `RecipientAlt`, `JIDAlt`, `CallCreatorAlt`, `SenderPN`); then the
   device's link table.
2. Found: both filled in. Not found: only what came, **the other as `""`** (never missing,
   never made up).
3. Values without the device suffix (`5511...@s.whatsapp.net`, never `5511...:51@s.whatsapp.net`).
4. Groups, channels and status (`@g.us`, `@newsletter`, `status@broadcast`) are not people:
   `{ "lid": "", "phone": "" }`.

Roles per event: `Message`/`SendMessage`/`Receipt`/`ChatPresence` → `chat`, `sender`;
`Presence` → `from`; `PushName`/`Picture`/`Contact` → `jid` (and `author` in `Picture`);
calls → `from`, `creator`; `GroupInfo` → `sender`, `join[]`, `leave[]`, `promote[]`,
`demote[]`; `Connected`/`PairSuccess` → `me`.

## 4. Events

### 4.1 `Message`

`data` = the whatsmeow `events.Message` as JSON (Go fields in PascalCase; the protobuf
message with the proto JSON names, e.g. `conversation`, `extendedTextMessage`,
`contextInfo.stanzaID`, `protocolMessage.key.ID`). **No `RawMessage`** and **no
`JPEGThumbnail`** in `imageMessage`, `videoMessage` and `documentMessage` (size).

- **LID → number swap (compatibility):** if `Info.Sender` is `@lid` and `Info.SenderAlt` is
  `@s.whatsapp.net`, `Sender` = number, `SenderAlt` = LID and, if `Chat` is also `@lid`,
  `Chat` = number. Device suffixes are always removed.
- **Not published:** empty messages; `REVOKE` without `key`; key exchange / sync
  `protocolMessage`s; unknown `protocolMessage` types.
- **Decrypted before publishing:** edits (`secretEncryptedMessage` with `MESSAGE_EDIT` →
  published as `protocolMessage` type 14 with `editedMessage`).
- **Message sent from the phone** (`IsFromMe`): the chat is the recipient
  (`RecipientAlt` → `DeviceSentMeta.DestinationJID` → `Chat`).

Main `data.Info` fields: `ID`, `Chat`, `Sender`, `SenderAlt`, `RecipientAlt`, `IsFromMe`,
`IsGroup`, `PushName`, `VerifiedName`, `Timestamp`, `MediaType`, `Type`, `Edit` (`"1"` = edit).

Extra fields in `data`: `groupData` (group info, only in group messages), `quoted`
(`{ stanzaID, quotedMessage }`), `identity` (section 3) and, only in poll votes, `pollVote`
(`{ pollMessageId, pollName, selectedOptions[], selectedHashes[], known }`; see the table below).

Media files are **not** embedded: `mediaKey` + `directPath`/`URL` are enough to download and
decrypt them.

### 4.2 `SendMessage`

Echo of a message sent through the API. `data` = `{ Info, Message }`: `Chat` = destination,
`Sender` = the account itself, `IsFromMe: true`, `IsGroup`, `ID`, `Timestamp`, `ServerID`,
`Type`. No base64 media.

### 4.3 `Receipt`

`data` = `events.Receipt`: `Chat`, `Sender`, `IsFromMe`, `IsGroup`, `MessageIDs[]`, `Type`,
`Timestamp`, `MessageSender`. `state` in the envelope: `Delivered` (empty type), `Read`
(`read`), `ReadSelf` (`read-self`, read on another device of the same account). Other
types are not published.

### 4.4 Connection

| Event | `data` |
|---|---|
| `Connected` | `{ status: "open", jid, pushName }` (`jid` with the device, e.g. `5511...:51@s.whatsapp.net`) |
| `PairSuccess` | `ID`, `LID`, `BusinessName`, `Platform` |
| `Disconnected` | `{}` (or `{ reason: "api" }` when stopped through the API); the connection comes back on its own |
| `LoggedOut` | `{ OnConnect, Reason }` (`Reason: "api"` when the logout was requested through the API); must pair again |
| `ConnectFailure` | `{ Reason, Message }` |
| `TemporaryBan` | `{ Code, Expire }` |
| `OfflineSyncCompleted` | `{ Count }` |
| `KeepAliveTimeout` / `KeepAliveRestored` | `{ ErrorCount, LastSuccess }` / `{}` |

### 4.5 QR

| Event | `data` |
|---|---|
| `QRCode` | `{ qrcode: "data:image/png;base64,...", code: "<QR text>", count, maxCount }` |
| `QRTimeout` | `{ count, reason }`: the QR codes ran out without a scan |
| `QRSuccess` | `{}`: the QR was scanned |

The service never generates QR codes endlessly (limit `QR_MAX_CODES`, at most 4).

### 4.6 Contacts

| Event | `data` |
|---|---|
| `PushName` | `{ JID, JIDAlt, Message, OldPushName, NewPushName }` |
| `Picture` | `{ JID, Author, Timestamp, Remove, PictureID }` |
| `Contact` | `{ JID, Timestamp, Action, FromFullSync }` |

### 4.7 Presence

| Event | `data` |
|---|---|
| `ChatPresence` | `Chat`, `Sender`, `IsFromMe`, `IsGroup` + `{ State: composing \| paused, Media: "" \| audio }` |
| `Presence` | `{ From, Unavailable, LastSeen }` |
| `Archive` | `{ JID, Timestamp, Action }` |

### 4.8 Groups, calls, buttons and others

| Event | `data` |
|---|---|
| `GroupInfo` | `JID`, `Notify`, `Sender`, `SenderPN`, `Timestamp`, `Name` (object `{ Name, NameSetAt, NameSetBy }`), `Topic`, `Join[]`, `Leave[]`, `Promote[]`, `Demote[]` |
| `JoinedGroup` | `{ Reason, Type, Sender, SenderPN, Notify, GroupInfo... }` |
| `CallOffer`, `CallOfferNotice`, `CallAccept`, `CallRelayLatency` | `From`, `Timestamp`, `CallCreator`, `CallCreatorAlt`, `CallID`, `GroupJID` + `identity: { from, creator }` |
| `CallTerminate` | same + `Reason` |
| `ButtonClick` | `{ buttonId, buttonText, type, paramsJSON, phone, jid, pushName, messageId, chat, fromMe }`, `type` ∈ `buttons_response`, `list_response`, `template_button_reply`, `native_flow_response` |
| `LabelEdit`, `LabelAssociationChat`, `LabelAssociationMessage`, `NewsletterJoin`, `NewsletterLeave` | the raw whatsmeow event |

### 4.9 Stories and view-once

Both are **off** by default: subscribe to `STORY` and `VIEW_ONCE` to receive them.

| Event | `data` |
|---|---|
| `Story` | same as `Message`, with `Chat` = `status@broadcast` and `IsFromMe: true`: a story the account itself posted from the phone. Deleted from the phone: `protocolMessage` type 0 (`REVOKE`) with `key.ID` = the deleted story. It arrives even with "Ignore status" on, never brings your contacts' stories and does not repeat those posted through `/send/story` |
| `ViewOnce` | `{ Info, identity, groupData? }`: a view-once message arrived. No content, and no way to know if it is a photo, video or audio: it only opens on the phone |

The views of a story arrive in `Receipt` with `Chat` = `status@broadcast` and `state: "Read"`; the viewer is in `identity.sender`.

### 4.10 Webhook-only events

| Event | `data` |
|---|---|
| `InstanceUpdated` | `{ source: inova \| evolution, changed[], name, tenant, settings, proxy, token? }`: the connection settings changed (panel, API or MCP). On a key change it is signed with the **old** key and carries the new one in `token` |
| `HistoryImport` | `{ status: started \| done \| cancelled, from, to, groups, messages, chunks }` |
| `HistoryMessages` | `{ items[] }`: batches of up to 50 old messages, each in the same format as the `Message` `data` |
| `HistoryContacts` | `{ items: [{ phone, lid, name }] }`: batches of up to 500, at the end of the import |

## 5. Message types (inside `Message`)

| Type | Where the content is |
|---|---|
| Text | `conversation` or `extendedTextMessage.text` (`contextInfo` has the quote/forward) |
| Text with link preview | `extendedTextMessage` (`MediaType: url`) |
| Image | `imageMessage` (`caption`, `mimetype`, `URL`, `directPath`, `mediaKey`) |
| Video / GIF | `videoMessage` (`gifPlayback`) |
| Round video (PTV) | `ptvMessage` (same fields as `videoMessage`) |
| Audio / voice note | `audioMessage` (`ptt: true` = voice) |
| Document | `documentMessage` (`fileName`, `caption`); a document with caption is already unwrapped |
| Sticker | `stickerMessage` (`isAnimated`) |
| Location / live location | `locationMessage` / `liveLocationMessage` |
| Contact / contacts | `contactMessage.vcard` / `contactsArrayMessage.contacts[].vcard` |
| Reaction | `reactionMessage` (`key.ID` = target, empty `text` = reaction removed) |
| Edit | `protocolMessage` type 14 + `editedMessage` |
| Deleted for everyone | `protocolMessage` type 0 + `key.ID` |
| Disappearing messages on/off | `protocolMessage` type 3 + `ephemeralExpiration` |
| Poll created | `pollCreationMessage` / `V2` / `V3` (options kept 30 days to translate votes) |
| Poll vote | `pollUpdateMessage` (encrypted, kept as it came) + `data.pollVote` decrypted: `selectedOptions` = texts chosen (empty = vote removed), `known: false` = poll unknown, only `selectedHashes` |
| Button / list / template replies | `buttonsResponseMessage`, `listResponseMessage`, `templateButtonReplyMessage`, `interactiveResponseMessage` |
| Business template | `templateMessage` |
| Reply to a status | `contextInfo.remoteJID = status@broadcast`, media in `contextInfo.quotedMessage` |
| Forwarded / quoted | `contextInfo.isForwarded` / `contextInfo.stanzaID` |
| View once | normally only the notice arrives: `ViewOnce` event, without content. If the content comes, unwrapped by whatsmeow (`IsViewOnce`) |

For any media, `mediaKey` + (`directPath` or `URL`) are enough to download it.
