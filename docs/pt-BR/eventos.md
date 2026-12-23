# Eventos

**[English](../events.md)** · **Português (Brasil)**

O que o Inova Conecta Go publica em cada conexão, como entrega e o que vem em cada evento. A aba
**Referência** do painel mostra o mesmo resumo; os exemplos estão em
[api.md, seção 8](api.md#8-eventos-rabbitmq-e-webhook).

## 1. Transporte

### RabbitMQ

| Item | Valor |
|---|---|
| Nome da fila (padrão, `QUEUE_NAMING=descriptive`) | `<empresa>.<conexão>.<instanceId>.<evento>`, tudo em minúsculas, ex.: `acme.comercial.9ce35207-e415-4518-8783-4533f25568d8.message` |
| Nome da fila (`QUEUE_NAMING=classic`) | `<instanceId>.<evento>`, o formato da Evolution Go |
| Tipo da fila | `durable: true`, argumento `x-queue-type: quorum` (quem declarar a fila precisa usar os mesmos argumentos) |
| Publicação | exchange padrão (`""`), routing key = nome da fila, `deliveryMode: persistent`, `content-type: application/json` |
| Quem cria as filas | o serviço, ao publicar; as 10 principais (`message`, `receipt`, `connected`, `disconnected`, `loggedout`, `qrcode`...) são criadas quando a conexão conecta |

Empresa e conexão entram "limpas" no nome: minúsculas, sem acento, só `a-z 0-9 _ -` (espaço vira `-`), até 40
caracteres cada. O ponto é só separador.

**Conexão renomeada:** os próximos eventos vão para filas com o nome novo; a ID no nome da fila e o nome da empresa e
da conexão dentro de cada evento mantêm o rastro. As filas principais são criadas **antes** de o aviso
`InstanceUpdated` ir para o webhook. As antigas ficam, porque podem ter eventos ainda não lidos: termine de ler; elas
são apagadas junto com a conexão. **Um sistema que lê filas por nome fixo precisa ser ajustado depois de renomear**;
quem procura as filas pela ID da conexão continua funcionando.

### Webhook

- `POST` para a URL de webhook da conexão, corpo = **o mesmo envelope** do RabbitMQ.
- Todo evento publicado no RabbitMQ é publicado **antes** de o mesmo evento ir para o webhook.
- Destino fora do ar: o evento espera na fila de saída (Postgres) e é entregue depois, **na ordem** (descartado só
  depois de 7 dias no RabbitMQ e 24 h no webhook).

### Assinatura

Cada conexão escolhe o que receber (`events` em `PUT /instances/{id}/settings`, `subscribe` em
`POST /instance/connect` ou a seção **Eventos** do painel). Sem nada escolhido, o padrão é `MESSAGE`,
`READ_RECEIPT`, `CONNECTION`, `QRCODE` e `PICTURE`. `ALL` marca todos.

| Assinatura | Eventos publicados |
|---|---|
| `MESSAGE` | `Message` (todos os chats, inclusive grupos) e `ButtonClick` |
| `SEND_MESSAGE` | `SendMessage` |
| `READ_RECEIPT` | `Receipt` |
| `CONNECTION` | `Connected`, `PairSuccess`, `Disconnected`, `LoggedOut`, `ConnectFailure`, `TemporaryBan`, `OfflineSyncCompleted`, `KeepAliveTimeout`, `KeepAliveRestored` |
| `QRCODE` | `QRCode`, `QRTimeout`, `QRSuccess` |
| `PICTURE` | `Picture` |
| `CONTACT` | `Contact`, `PushName` |
| `PRESENCE` | `Presence` |
| `CHAT_PRESENCE` | `ChatPresence`, `Archive` |
| `CALL` | `CallOffer`, `CallOfferNotice`, `CallAccept`, `CallTerminate`, `CallRelayLatency` |
| `GROUP` | `GroupInfo`, `JoinedGroup`. Sem `MESSAGE`, `SEND_MESSAGE` ou `READ_RECEIPT`, `GROUP` libera os desses eventos que forem de grupo |
| `LABEL` | `LabelEdit`, `LabelAssociationChat`, `LabelAssociationMessage` |
| `NEWSLETTER` | `NewsletterJoin`, `NewsletterLeave` (e as mensagens e recibos de canais, como em `GROUP`) |
| `BUTTON_CLICK` | `ButtonClick` |
| `STORY` | `Story` (story postado ou apagado pelo celular) |
| `VIEW_ONCE` | `ViewOnce` (aviso de mensagem de visualização única, sem o conteúdo) |

`HISTORY_SYNC` e `USER_ABOUT` foram retirados: são aceitos e ignorados.

**Sempre pelo webhook, sem assinatura:** `InstanceUpdated` (configuração alterada), `HistoryImport`,
`HistoryMessages` e `HistoryContacts` (importação de conversas). Veja a [seção 4.10](#410-eventos-só-do-webhook).

## 2. Envelope (todo evento)

```json
{
  "event": "Message",
  "instanceId": "9ce35207-e415-4518-8783-4533f25568d8",
  "instanceName": "comercial",
  "tenant": "acme",
  "instanceToken": "<chave da conexão, em texto>",
  "state": "Read",
  "data": { }
}
```

| Campo | Significado |
|---|---|
| `event` | nome do evento, em PascalCase |
| `instanceId` | a ID da conexão (use para achar a conexão) |
| `instanceName` | nome da conexão **no momento do evento** |
| `tenant` | empresa da conexão |
| `instanceToken` | a chave da conexão, para quem recebe o webhook conferir quem mandou |
| `state` | só no `Receipt` |
| `data` | o conteúdo do evento (abaixo) |

## 3. Regra LID + número (`identity`)

A mesma pessoa pode aparecer por dois endereços: o **LID** (identificador interno) e o **número de telefone**. Todo
evento leva **os dois endereços** de cada pessoa envolvida, no objeto `identity` dentro de `data`:

```json
"identity": {
  "chat":   { "lid": "10000000000001@lid", "phone": "5511999998888@s.whatsapp.net" },
  "sender": { "lid": "10000000000001@lid", "phone": "" }
}
```

1. A ligação é procurada **antes** de publicar: primeiro no endereço alternativo que já veio no evento (`SenderAlt`,
   `RecipientAlt`, `JIDAlt`, `CallCreatorAlt`, `SenderPN`); depois na tabela do aparelho.
2. Achou: os dois preenchidos. Não achou: só o que veio, **o outro como `""`** (nunca ausente, nunca inventado).
3. Valores sem o sufixo de aparelho (`5511...@s.whatsapp.net`, nunca `5511...:51@s.whatsapp.net`).
4. Grupo, canal e status (`@g.us`, `@newsletter`, `status@broadcast`) não são pessoa: `{ "lid": "", "phone": "" }`.

Papéis por evento: `Message`/`SendMessage`/`Receipt`/`ChatPresence` → `chat`, `sender`; `Presence` → `from`;
`PushName`/`Picture`/`Contact` → `jid` (e `author` no `Picture`); chamadas → `from`, `creator`; `GroupInfo` →
`sender`, `join[]`, `leave[]`, `promote[]`, `demote[]`; `Connected`/`PairSuccess` → `me`.

## 4. Eventos

### 4.1 `Message`

`data` = o `events.Message` da whatsmeow em JSON (campos Go em PascalCase; a mensagem com os nomes JSON do protocolo,
ex.: `conversation`, `extendedTextMessage`, `contextInfo.stanzaID`, `protocolMessage.key.ID`). **Sem `RawMessage`** e
**sem `JPEGThumbnail`** em `imageMessage`, `videoMessage` e `documentMessage`, para o evento ficar leve.

- **Troca LID → número (compatibilidade):** se `Info.Sender` é `@lid` e `Info.SenderAlt` é `@s.whatsapp.net`, `Sender` =
  número, `SenderAlt` = LID e, se `Chat` também for `@lid`, `Chat` = número. O sufixo de aparelho sempre sai.
- **Não são publicadas:** mensagem vazia; `REVOKE` sem `key`; `protocolMessage` de troca de chaves ou sincronização;
  tipos de `protocolMessage` desconhecidos.
- **Decifradas antes de publicar:** edições (`secretEncryptedMessage` com `MESSAGE_EDIT` → publicada como
  `protocolMessage` tipo 14 com `editedMessage`).
- **Mensagem enviada pelo celular** (`IsFromMe`): a conversa é o destinatário
  (`RecipientAlt` → `DeviceSentMeta.DestinationJID` → `Chat`).

Principais campos de `data.Info`: `ID`, `Chat`, `Sender`, `SenderAlt`, `RecipientAlt`, `IsFromMe`, `IsGroup`,
`PushName`, `VerifiedName`, `Timestamp`, `MediaType`, `Type`, `Edit` (`"1"` = edição).

Campos extras em `data`: `groupData` (dados do grupo, só em mensagem de grupo), `quoted`
(`{ stanzaID, quotedMessage }`), `identity` (seção 3) e, só em voto de enquete, `pollVote`
(`{ pollMessageId, pollName, selectedOptions[], selectedHashes[], known }`; veja a seção 5).

Os arquivos de mídia **não** vão dentro do evento: `mediaKey` + `directPath`/`URL` bastam para baixar e decifrar.

### 4.2 `SendMessage`

Eco da mensagem enviada pela API. `data` = `{ Info, Message }`: `Chat` = destino, `Sender` = a própria conta,
`IsFromMe: true`, `IsGroup`, `ID`, `Timestamp`, `ServerID`, `Type`. Sem mídia em base64.

### 4.3 `Receipt`

`data` = `events.Receipt`: `Chat`, `Sender`, `IsFromMe`, `IsGroup`, `MessageIDs[]`, `Type`, `Timestamp`,
`MessageSender`. `state` no envelope: `Delivered` (tipo vazio), `Read` (`read`) ou `ReadSelf` (`read-self`, lida em outro
aparelho da mesma conta). Os outros tipos não são publicados.

### 4.4 Conexão

| Evento | `data` |
|---|---|
| `Connected` | `{ status: "open", jid, pushName }` (`jid` com o aparelho, ex.: `5511...:51@s.whatsapp.net`) |
| `PairSuccess` | `ID`, `LID`, `BusinessName`, `Platform` |
| `Disconnected` | `{}` (ou `{ reason: "api" }` quando parada pela API); a conexão volta sozinha |
| `LoggedOut` | `{ OnConnect, Reason }` (`Reason: "api"` quando a saída foi pedida pela API); precisa parear de novo |
| `ConnectFailure` | `{ Reason, Message }` |
| `TemporaryBan` | `{ Code, Expire }` |
| `OfflineSyncCompleted` | `{ Count }` |
| `KeepAliveTimeout` / `KeepAliveRestored` | `{ ErrorCount, LastSuccess }` / `{}` |

### 4.5 QR

| Evento | `data` |
|---|---|
| `QRCode` | `{ qrcode: "data:image/png;base64,...", code: "<texto do QR>", count, maxCount }` |
| `QRTimeout` | `{ count, reason }`: acabaram os QR codes sem leitura |
| `QRSuccess` | `{}`: o QR foi lido |

O serviço nunca gera QR sem parar (limite `QR_MAX_CODES`, no máximo 4).

### 4.6 Contatos

| Evento | `data` |
|---|---|
| `PushName` | `{ JID, JIDAlt, Message, OldPushName, NewPushName }` |
| `Picture` | `{ JID, Author, Timestamp, Remove, PictureID }` |
| `Contact` | `{ JID, Timestamp, Action, FromFullSync }` |

### 4.7 Presença

| Evento | `data` |
|---|---|
| `ChatPresence` | `Chat`, `Sender`, `IsFromMe`, `IsGroup` + `{ State: composing \| paused, Media: "" \| audio }` |
| `Presence` | `{ From, Unavailable, LastSeen }` |
| `Archive` | `{ JID, Timestamp, Action }` |

### 4.8 Grupos, chamadas, botões e outros

| Evento | `data` |
|---|---|
| `GroupInfo` | `JID`, `Notify`, `Sender`, `SenderPN`, `Timestamp`, `Name` (objeto `{ Name, NameSetAt, NameSetBy }`), `Topic`, `Join[]`, `Leave[]`, `Promote[]`, `Demote[]` |
| `JoinedGroup` | `{ Reason, Type, Sender, SenderPN, Notify, GroupInfo... }` |
| `CallOffer`, `CallOfferNotice`, `CallAccept`, `CallRelayLatency` | `From`, `Timestamp`, `CallCreator`, `CallCreatorAlt`, `CallID`, `GroupJID` + `identity: { from, creator }` |
| `CallTerminate` | os mesmos + `Reason` |
| `ButtonClick` | `{ buttonId, buttonText, type, paramsJSON, phone, jid, pushName, messageId, chat, fromMe }`, `type` ∈ `buttons_response`, `list_response`, `template_button_reply`, `native_flow_response` |
| `LabelEdit`, `LabelAssociationChat`, `LabelAssociationMessage`, `NewsletterJoin`, `NewsletterLeave` | o evento da whatsmeow, como veio |

### 4.9 Stories e visualização única

Os dois vêm **desligados**: assine `STORY` e `VIEW_ONCE` para receber.

| Evento | `data` |
|---|---|
| `Story` | igual ao `Message`, com `Chat` = `status@broadcast` e `IsFromMe: true`: um story que a própria conta postou pelo celular. Apagado pelo celular: `protocolMessage` tipo 0 (`REVOKE`) com `key.ID` = o story apagado. Chega mesmo com "Ignorar status" ligado, nunca traz os stories dos contatos e não repete os postados por `/send/story` |
| `ViewOnce` | `{ Info, identity, groupData? }`: chegou uma mensagem de visualização única. Sem conteúdo e sem dizer se é foto, vídeo ou áudio: ela só abre no celular |

As visualizações de um story chegam em `Receipt` com `Chat` = `status@broadcast` e `state: "Read"`; quem viu está em
`identity.sender`.

### 4.10 Eventos só do webhook

| Evento | `data` |
|---|---|
| `InstanceUpdated` | `{ source: inova \| evolution, changed[], name, tenant, settings, proxy, token? }`: a configuração da conexão mudou (painel, API ou MCP). Na troca da chave, vai assinado com a chave **antiga** e leva a nova em `token` |
| `HistoryImport` | `{ status: started \| done \| cancelled, from, to, groups, messages, chunks }` |
| `HistoryMessages` | `{ items[] }`: lotes de até 50 mensagens antigas, cada uma no formato do `data` do `Message` |
| `HistoryContacts` | `{ items: [{ phone, lid, name }] }`: lotes de até 500, no fim da importação |

## 5. Tipos de mensagem (dentro do `Message`)

| Tipo | Onde está o conteúdo |
|---|---|
| Texto | `conversation` ou `extendedTextMessage.text` (`contextInfo` traz a citação e o encaminhamento) |
| Texto com prévia de link | `extendedTextMessage` (`MediaType: url`) |
| Imagem | `imageMessage` (`caption`, `mimetype`, `URL`, `directPath`, `mediaKey`) |
| Vídeo / GIF | `videoMessage` (`gifPlayback`) |
| Vídeo redondo (PTV) | `ptvMessage` (mesmos campos do `videoMessage`) |
| Áudio / mensagem de voz | `audioMessage` (`ptt: true` = voz) |
| Documento | `documentMessage` (`fileName`, `caption`); documento com legenda já vem aberto |
| Figurinha | `stickerMessage` (`isAnimated`) |
| Localização / em tempo real | `locationMessage` / `liveLocationMessage` |
| Contato / contatos | `contactMessage.vcard` / `contactsArrayMessage.contacts[].vcard` |
| Reação | `reactionMessage` (`key.ID` = mensagem, `text` vazio = reação retirada) |
| Edição | `protocolMessage` tipo 14 + `editedMessage` |
| Apagada para todos | `protocolMessage` tipo 0 + `key.ID` |
| Mensagens temporárias ligadas/desligadas | `protocolMessage` tipo 3 + `ephemeralExpiration` |
| Enquete criada | `pollCreationMessage` / `V2` / `V3` (as opções ficam 30 dias para traduzir os votos) |
| Voto de enquete | `pollUpdateMessage` (cifrado, como veio) + `data.pollVote` decifrado: `selectedOptions` = textos escolhidos (vazio = voto retirado), `known: false` = enquete desconhecida, só `selectedHashes` |
| Resposta de botão, lista ou modelo | `buttonsResponseMessage`, `listResponseMessage`, `templateButtonReplyMessage`, `interactiveResponseMessage` |
| Modelo comercial | `templateMessage` |
| Resposta a um status | `contextInfo.remoteJID = status@broadcast`, mídia em `contextInfo.quotedMessage` |
| Encaminhada / citada | `contextInfo.isForwarded` / `contextInfo.stanzaID` |
| Visualização única | normalmente só chega o aviso: evento `ViewOnce`, sem conteúdo. Se o conteúdo vier, já aberto pela whatsmeow (`IsViewOnce`) |

Para qualquer mídia, `mediaKey` + (`directPath` ou `URL`) bastam para baixar.
