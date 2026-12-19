# Contrato de eventos (Fase 2)

**[English](../events.md)** · **Português (Brasil)**

Levantamento feito em 13/12/2026 lendo o **braço `evolution-go-service` do InovaWeb** (quem consome os eventos e repassa ao backend) e, só como referência de formato, a Evolution Go 0.7.3. Este documento é o **contrato da Fase 2**: o Inova Conecta Go publica os eventos neste formato, para o braço funcionar sem mudança.

Legenda das colunas "Braço":
- ✅ **trata**: lê os campos e repassa ao backend;
- 📝 **só registra**: grava no `metadata` da conexão (último evento) e não faz mais nada;
- ⛔ **descarta**: confirma e joga fora;
- ❌ **não trata**: a Evolution manda, o braço não lê. **Decidir depois.**

---

## 1. Transporte

### RabbitMQ (caminho principal)

| Item | Valor |
|---|---|
| Fila (Inova Conecta Go) | **`<empresa>.<conexão>.<instanceId>.<evento>`**, tudo em minúsculas, ex.: `empresa3.comercial.9ce35207-e415-4518-8783-4533f25568d8.message`. Dá para saber de quem é a fila só pelo nome. Ver "Nome das filas" abaixo |
| Fila (Evolution, hoje) | `<instanceId>.<evento>` (ex.: `9ce3...68d8.message`). Só a ID longa: não dá para saber de qual empresa ou conexão é |
| Tipo da fila | `durable: true`, argumento `x-queue-type: quorum`. **Tem que ser igual**: o braço declara a mesma fila com esses argumentos e o RabbitMQ recusa se diferir |
| Publicação | exchange padrão (`""`), routing key = nome da fila, `deliveryMode: persistent`, `content-type: application/json` |
| Quem cria a fila | o publicador cria ao publicar; o braço cria de antemão só as essenciais (`message`, `connected`, `disconnected`, `loggedout` + as dos eventos assinados) e descobre as outras passivamente |
| Ack no braço | confirma depois de repassar ao backend; backend fora → fila de espera `brain-hold`; erro 5xx repetido → `brain-dead` |

Nomes de fila que o braço conhece (`evolutionQueueNames.ts`): `message`, `sendmessage`, `receipt`, `connected`, `disconnected`, `loggedout`, `pairsuccess`, `connectfailure`, `temporaryban`, `qrcode`, `qrtimeout`, `presence`, `chatpresence`, `historysync`, `offlinesynccompleted`, `pushname`, `picture`, `contact`, `userabout`, `groupinfo`, `joinedgroup`, `labeledit`, `labelassociationchat`, `labelassociationmessage`, `newsletterjoin`, `newsletterleave`, `archive`, `calloffer`, `callaccept`, `callterminate`, `calloffernotice`, `callrelaylatency`, `buttonclick`, `keepalivetimeout`, `keepaliverestored`, `passkeyrequest`, `passkeyerror`, `passkeyconfirmation`.

#### Nome das filas (decisão do usuário, 13/12/2026)

- Formato: `<empresa>.<conexão>.<instanceId>.<evento>`.
  - `<empresa>` = identificador da empresa/tenant, informado ao criar a conexão (ex.: `empresa3`);
  - `<conexão>` = nome da conexão;
  - `<instanceId>` = a ID, que garante que o nome é único;
  - `<evento>` = os mesmos sufixos de hoje (`message`, `receipt`, `connected`...).
- Empresa e conexão entram "limpos" no nome: minúsculas, sem acento, só `a-z 0-9 _ -` (espaço vira `-`), até 40 caracteres cada. O ponto (`.`) é só separador.
- **Conexão renomeada:** as filas novas passam a usar o nome novo. O rastreio não se perde porque a ID continua no nome e **todo evento leva, no envelope, a empresa e o nome da conexão** (seção 2). As filas com o nome antigo só são apagadas depois de vazias.
- **Compatibilidade:** desde 14/12/2026 o braço (`evolution-go-service`) lê os **dois formatos** ao mesmo tempo (ainda sem deploy; ver `docs/EVENTOS.md` do InovaWeb). Ele não cria as filas com prefixo, só as descobre:
  - com a API de gerenciamento do RabbitMQ, acha qualquer fila da conexão pela ID e aprende o prefixo sozinho (descoberta a cada 5 min);
  - o **webhook** (`tenant` + `instanceName` no envelope) ensina o prefixo na hora, e o braço procura as filas na mesma hora. **Por isso a URL de webhook deve estar configurada na conexão**: sem webhook e sem a API de gerenciamento, o braço não tem como saber o prefixo;
  - a cada evento que chega pelo webhook, o braço confere se já lê a fila daquele evento e, se não, passa a ler na hora. Isso depende de duas garantias deste projeto: **publicar no RabbitMQ antes de mandar o webhook** do mesmo evento (`publish()` em `internal/session/publish.go`) e **criar as 10 filas principais ao conectar** (`declareMainQueues`). Não inverta essa ordem;
  - o braço manda `tenant` (nome da empresa) ao criar a conexão, e não cria mais as filas `<id>.<evento>` para conexões que já têm prefixo;
  - o prefixo calculado pelo braço é uma cópia do `slug()` deste projeto (`internal/session/publish.go`): **se mudar a regra do `slug()` aqui, mude lá também** (`inovaConectaQueuePrefix` em `evolutionQueueNames.ts`).
  - Desde 14/12/2026 o padrão é `QUEUE_NAMING=descriptive`. `QUEUE_NAMING=classic` continua valendo (formato antigo) para consumidores que só leem `<id>.<evento>`. **Em produção, o braço com a leitura dupla precisa ir ao ar antes** do Inova Conecta Go com `descriptive`.

O braço ainda tem uma lista de **grafias antigas** que só ele criava (`qrtimout`, `qr_code_timeout`, `send_message`...). O Inova Conecta Go **nunca** publica nelas.

### Webhook (caminho secundário)

- `POST` para a URL da conexão (no InovaWeb: `<braço>/evolution-go/webhook`), corpo = **o mesmo envelope** do RabbitMQ.
- O braço **valida `instanceId` + `instanceToken`**: o token tem que ser igual, em texto, à chave da conexão que ele guardou. Sem isso o evento é ignorado (`invalid_instance_token`).
- Pelo webhook o braço só usa eventos de conexão e QR (`connected`, `pair_success`, `disconnected`, `logged_out`, `qrcode`, `qrtimeout`). **Mensagem pelo webhook é ignorada de propósito** (vem pelo RabbitMQ).
- Origem do QR e da conexão no braço é configurável (`qrCodeSource` = `webhook` ou `rabbitmq`). Quando é `webhook`, os mesmos eventos vindos do RabbitMQ viram só 📝.

### Assinatura (`subscribe`)

Lista por conexão, enviada no `connect`. O braço manda por padrão `MESSAGE`, `CONNECTION`, `QRCODE`, `READ_RECEIPT` e **sempre** `PICTURE`.

| Assinatura | Eventos publicados |
|---|---|
| `MESSAGE` | `Message` (todos os chats, inclusive grupo) e `ButtonClick` |
| `SEND_MESSAGE` | `SendMessage` |
| `READ_RECEIPT` | `Receipt` |
| `CONNECTION` | `Connected`, `PairSuccess`, `TemporaryBan`, `LoggedOut`, `ConnectFailure`, `Disconnected` |
| `QRCODE` | `QRCode`, `QRTimeout`, `QRSuccess` |
| `PICTURE` | `Picture` |
| `CONTACT` | `Contact`, `PushName` |
| `PRESENCE` | `Presence` |
| `CHAT_PRESENCE` | `ChatPresence`, `Archive` |
| `CALL` | `CallOffer`, `CallAccept`, `CallTerminate`, `CallOfferNotice`, `CallRelayLatency` |
| `GROUP` | `GroupInfo`, `JoinedGroup`. Sem `MESSAGE`/`SEND_MESSAGE`/`READ_RECEIPT`, `GROUP` libera só os desses eventos que forem de grupo |
| `LABEL` | `LabelEdit`, `LabelAssociationChat`, `LabelAssociationMessage` |
| `NEWSLETTER` | `NewsletterJoin`, `NewsletterLeave` (e mensagens/recibos de canal, como em `GROUP`) |
| `BUTTON_CLICK` | `ButtonClick` |

---

## 2. Envelope (todo evento)

```json
{
  "event": "Message",
  "instanceId": "9ce35207-e415-4518-8783-4533f25568d8",
  "instanceName": "teste-pareamento",
  "tenant": "empresa3",
  "instanceToken": "<chave da conexão, em texto>",
  "state": "Read",
  "data": { }
}
```

| Campo | Uso no braço |
|---|---|
| `event` | nome em PascalCase; o braço converte para `snake_case` (`PairSuccess` → `pair_success`) e cruza com o sufixo da fila |
| `instanceId` | **chave de tudo**: o braço acha a conexão por ele (`findEvolutionInstanceByEvolutionId`). Sem conexão conhecida, o evento é confirmado e descartado |
| `instanceName` | nome da conexão **no momento do evento** (rastreio mesmo depois de renomear). No braço, só informativo |
| `tenant` | empresa/tenant da conexão (novo, Inova Conecta Go). No braço, ainda não lido |
| `instanceToken` | **obrigatório no webhook** (validação). No RabbitMQ não é conferido |
| `state` | só no `Receipt` |
| `data` | o conteúdo do evento (abaixo) |

O braço procura vários campos de forma "frouxa" (`getPayloadValue`: qualquer profundidade, sem diferenciar maiúsculas). **Não usar** nos dados nomes como `status`, `state`, `connected`, `connection`, `connectionStatus`, `instanceStatus`, `connectionState`, `isConnected` fora do lugar onde eles fazem sentido, para não confundir a leitura do status da conexão.

---

## 3. Regra LID + número (exigência do InovaWeb)

Todo evento leva **sempre os dois endereços** de cada pessoa envolvida, num objeto `identity` dentro de `data`:

```json
"identity": {
  "chat":   { "lid": "10000000000001@lid", "phone": "554599998888@s.whatsapp.net" },
  "sender": { "lid": "10000000000001@lid", "phone": "" }
}
```

1. Procurar a ligação **antes** de publicar: primeiro o endereço alternativo que já veio no evento (`SenderAlt`, `RecipientAlt`, `JIDAlt`, `CallCreatorAlt`, `SenderPN`); depois a tabela do aparelho (`Store.LIDs.GetPNForLID` / `GetLIDForPN`).
2. Achou: os dois preenchidos. Não achou: só o que veio, **o outro como `""`** (nunca ausente, nunca inventado).
3. Valores sem o sufixo de aparelho (`5545...@s.whatsapp.net`, nunca `5545...:51@s.whatsapp.net`).
4. Grupo, canal e status (`@g.us`, `@newsletter`, `status@broadcast`) não são pessoa: `{ "lid": "", "phone": "" }`.

**Os campos antigos (`Info.Sender`, `Info.SenderAlt`, `Info.RecipientAlt`, `Info.Chat`) ficam exatamente como hoje** (com a troca descrita em 4.1), para o braço continuar se comportando igual. O `identity` é **acréscimo**. O braço passa a aproveitar o `identity` só quando for alterado para isso (decisão sua).

Papéis por evento: `Message`/`SendMessage`/`Receipt`/`ChatPresence` → `chat`, `sender`; `Presence` → `from`; `PushName`/`Picture`/`Contact` → `jid` (e `author` no `Picture`); chamadas → `from`, `creator`; `GroupInfo` → `sender`, `join[]`, `leave[]`, `promote[]`, `demote[]`; `Connected`/`PairSuccess` → `me`.

---

## 4. Eventos

### 4.1 `Message` (fila `message`) — ✅ trata

`data` = o evento `events.Message` da whatsmeow em JSON (campos Go em PascalCase; mensagem protobuf com os nomes JSON do proto, ex.: `conversation`, `extendedTextMessage`, `contextInfo.stanzaID`, `protocolMessage.key.ID`, `URL`, `JPEGThumbnail`). **Sem `RawMessage`** e **sem `JPEGThumbnail`** em `imageMessage`, `videoMessage` e `documentMessage` (peso).

**Troca LID → número (compatibilidade):** se `Info.Sender` é `@lid` e `Info.SenderAlt` é `@s.whatsapp.net`, publicar `Sender` = número, `SenderAlt` = LID e, se `Chat` também for `@lid`, `Chat` = número. Em todos os casos, tirar o sufixo de aparelho de `Sender` e `SenderAlt`.

**Mensagens que não são publicadas:** mensagem vazia; `protocolMessage` de `REVOKE` sem `key`; `protocolMessage` de troca de chaves/sincronização (`APP_STATE_SYNC_KEY_SHARE` etc.); tipos de `protocolMessage` desconhecidos.

Campos de `data.Info` que o braço lê:

| Campo | Para quê |
|---|---|
| `ID` | id da mensagem (sem ele, descarta); nome de arquivo padrão |
| `Chat` | conversa (grupo: o grupo) |
| `Sender`, `SenderAlt` | remetente e endereço alternativo |
| `RecipientAlt`, `DeviceSentMeta.DestinationJID` | conversa de mensagem **enviada pelo celular** (`IsFromMe`): ordem de preferência `RecipientAlt` → `DestinationJID` → `Chat` |
| `IsFromMe`, `IsGroup` | direção e grupo |
| `PushName`, `VerifiedName` | nome do contato (se vazio, usa o próprio JID) |
| `Timestamp` | data/hora |
| `MediaType`, `Type` | tipo (ver tabela 5) |
| `Edit` | `"1"` = edição |
| `MsgBotInfo.EditTargetID`, `MsgMetaInfo.TargetID` | id da mensagem editada (alternativas) |

Campos extras em `data` (fora do evento da whatsmeow):

| Campo | Braço | O que é |
|---|---|---|
| `groupData` (`types.GroupInfo` do grupo) | ✅ usa `Name` como nome do grupo | só em mensagem de grupo; buscar com `GetGroupInfo` (com cache, para não ir ao servidor a cada mensagem) |
| `quoted` = `{ stanzaID, quotedMessage }` | ✅ fallback do id citado e da mídia de resposta a status | o braço lê primeiro o `contextInfo` da própria mensagem |
| `isQuoted` | ❌ | sinal booleano |
| `pollVote` = `{ pollMessageId, pollName, selectedOptions[], selectedHashes[], known }` | ✅ desde 18/12: o braço repassa e o InovaWeb mostra na própria enquete | só em voto de enquete: voto decifrado e traduzido (opções guardadas 30 dias em `ic_polls`) |
| `referral` | ❌ | origem de anúncio "clique para conversar" (campanha, anúncio, link). **Útil para relatório de anúncios** |
| `Message.base64` | ✅ usa se vier | arquivo inteiro em base64 (Evolution só manda com `WEBHOOK_FILES`). O braço **baixa e descriptografa sozinho** com `mediaKey` + `directPath`; não é preciso mandar |
| `Message.mediaUrl` + `Message.mimetype` | ✅ usa se vier | link do arquivo no S3/MinIO (Evolution com MinIO). Não necessário |

Descriptografias que o Inova Conecta Go **tem que fazer antes de publicar** (a whatsmeow oferece):
- **Edição** (`secretEncryptedMessage` com `MESSAGE_EDIT`): `DecryptSecretEncryptedMessage` → publicar como `protocolMessage` tipo 14 com `editedMessage` (é o formato que o braço lê; na Evolution isso só funciona com o patch #128).
- **Reação criptografada** (`encReactionMessage`): `DecryptReaction` → publicar como `reactionMessage`. ❌ hoje (a Evolution não decifra).
- **Voto de enquete** (`pollUpdateMessage`): `DecryptPollVote`. ✅ desde 18/12: o `pollUpdateMessage` sai como veio e o voto decifrado vai em `data.pollVote` (a Evolution decifra só para o banco dela e não manda o voto).

### 4.2 `SendMessage` (fila `sendmessage`) — 📝 (só marca atividade)

Eco do envio feito pela API. `data` = `{ Info, Message }`, com `Info` montado: `Chat` = destino, `Sender` = o próprio número, `IsFromMe: true`, `IsGroup`, `ID`, `Timestamp`, `ServerID`, `Type`. O braço **pula** ecos grandes com mídia em base64 (não mandar base64 aqui).

### 4.3 `Receipt` (fila `receipt`) — ✅ trata

`data` = `events.Receipt`: `Chat`, `Sender`, `IsFromMe`, `IsGroup`, `MessageIDs[]`, `Type`, `Timestamp`, `MessageSender`.
`state` no envelope: `Delivered` (tipo vazio), `Read` (`read`), `ReadSelf` (`read-self`). **Outros tipos não são publicados.**

| `state` | ack no InovaWeb |
|---|---|
| `Delivered` | 2 (entregue) |
| `Read` | 3 (lida) |
| `ReadSelf` | 1 (o braço não reconhece). ❌ Lida em outro aparelho da própria conta |
| `Played` | 3, mas a Evolution **nunca manda** (áudio/vídeo reproduzido). ❌ |

Recibo de `status@broadcast` o braço ignora.

### 4.4 Conexão — ✅ trata (quando `qrCodeSource = rabbitmq`; senão 📝 e o webhook trata)

| Evento / fila | `data` | Braço |
|---|---|---|
| `Connected` / `connected` | `{ status: "open", jid, pushName }`. `jid` com aparelho (`5545...:51@s.whatsapp.net`) | ✅ status CONNECTED, número = dígitos do `jid` (lê `jid`, `JID` ou `ID`). **A Evolution só manda se a conta tiver nome (`PushName`); o Inova Conecta Go manda sempre** |
| `PairSuccess` / `pairsuccess` | `events.PairSuccess`: `ID`, `LID`, `BusinessName`, `Platform` | ✅ igual a `Connected` |
| `Disconnected` / `disconnected` | `{}` | ✅ status DISCONNECTED |
| `LoggedOut` / `loggedout` | `{ OnConnect, Reason }` | ✅ status DISCONNECTED |
| `ConnectFailure` / `connectfailure` | `{ Reason, Message }` | 📝 |
| `TemporaryBan` / `temporaryban` | `{ Code, Expire }` | 📝 ❌ **sem aviso ao usuário** |
| `OfflineSyncCompleted` / `offlinesynccompleted` | `{ Count }` | 📝 |
| `KeepAliveTimeout` / `KeepAliveRestored` | `{ ErrorCount, LastSuccess }` / `{}` | 📝 (a Evolution 0.7.3 nunca emite) |

### 4.5 QR — ✅ trata (quando `qrCodeSource` aponta para o mesmo caminho)

| Evento / fila | `data` | Braço |
|---|---|---|
| `QRCode` / `qrcode` | `{ qrcode: "data:image/png;base64,...", code: "<texto do QR>", count, maxCount }` | ✅ grava QR, `retries = count`. Usa `code` (se vazio, `qrcode`) |
| `QRTimeout` / `qrtimeout` | `{ count, reason }` | ✅ status TIMEOUT, limpa o QR |
| `QRSuccess` | | ❌ (não há fila para ele) |

O braço já **agrupa** os eventos de QR por conexão (só o mais recente é gravado). Mesmo assim, o Inova Conecta Go nunca gera QR sem fim (limite `QR_MAX_CODES`).

### 4.6 Contatos

| Evento / fila | `data` | Braço |
|---|---|---|
| `PushName` / `pushname` | `{ JID, JIDAlt, Message: MessageInfo, OldPushName, NewPushName }` | ✅ ignora se `Message.IsFromMe`; liga LID↔número no Redis (15 min) e atualiza o nome do contato se o atual for "genérico" (número/JID) |
| `Picture` / `picture` | `{ JID, Author, Timestamp, Remove, PictureID }` | ✅ avisa o backend (ignora grupo) para baixar a foto nova |
| `Contact` / `contact` | `{ JID, Timestamp, Action, FromFullSync }` | 📝 ❌ |
| `UserAbout` / `userabout` | **Retirado no Inova Conecta Go** (15/12/2026): ninguém usava; a assinatura `USER_ABOUT` é aceita e ignorada. | — |

### 4.7 Presença

| Evento / fila | `data` | Braço |
|---|---|---|
| `ChatPresence` / `chatpresence` | `MessageSource` + `{ State: composing/paused, Media: ""/audio }` | 📝 (último "digitando"). ❌ **não mostra "digitando" no chat** |
| `Presence` / `presence` | `{ From, Unavailable, LastSeen }` | 📝 ❌ online/visto por último |
| `Archive` / `archive` | `{ JID, Timestamp, Action }` | 📝 ❌ |

### 4.8 Grupos

| Evento / fila | `data` | Braço |
|---|---|---|
| `GroupInfo` / `groupinfo` | `events.GroupInfo`: `JID`, `Notify`, `Sender`, `SenderPN`, `Timestamp`, `Name`, `Topic`, `Join[]`, `Leave[]`, `Promote[]`, `Demote[]`... | ✅ cria o contato do grupo se não existir; atualiza o nome se mudou (`Name.Name`... **atenção:** o braço lê `data.Name` como texto, mas na whatsmeow `Name` é objeto `{ Name, NameSetAt, NameSetBy }`; a troca de nome pode não estar funcionando hoje) |
| `JoinedGroup` / `joinedgroup` | `{ Reason, Type, CreateKey, Sender, SenderPN, Notify, GroupInfo... }` | 📝 ❌ (entrou num grupo) |

### 4.9 Histórico

| Evento / fila | `data` | Braço |
|---|---|---|
| `HistorySync` / `historysync` | **Retirado no Inova Conecta Go** (15/12/2026): o pacote bruto não sai mais e a assinatura `HISTORY_SYNC` é ignorada. A importação de conversas usa `HistoryImport` e `HistoryMessages`, só pelo webhook (ver `api.md`). | — |

#### Importação de conversas e configuração (sempre pelo webhook, sem assinatura)

| Evento | `data` | Braço |
|---|---|---|
| `HistoryImport` | `{ status: started \| done \| cancelled, from, to, groups, messages, chunks }` | ✅ início/fim/cancelamento da importação (`EvolutionHistoryImportService`) |
| `HistoryMessages` | `{ items[] }` (mesmo formato do `data` do `Message`), lotes de até 50 | ✅ guarda no Redis e grava uma a uma como importadas |
| `HistoryContacts` | `{ items: [{ phone, lid, name }] }`, lotes de até 500 | ✅ no fim da gravação: completa número (só LID) e nome (sem nome) dos contatos |
| `InstanceUpdated` | `{ source: inova \| evolution, changed[], name, tenant, settings, proxy, token? }` | ✅ atualiza a cópia da conexão no InovaWeb (eventos, opções, webhook, chave); ignora `source: evolution` |

Detalhes e exemplos: [api.md, seção 8](api.md#8-eventos-rabbitmq-e-webhook).

### 4.10 Chamadas

| Evento / fila | `data` | Braço |
|---|---|---|
| `CallOffer` | `BasicCallMeta` (`From`, `Timestamp`, `CallCreator`, `CallCreatorAlt`, `CallID`, `GroupJID`) + `CallRemoteMeta` + `Data` | 📝 ❌ **sem aviso de chamada no chat, sem recusar automaticamente** |
| `CallAccept`, `CallOfferNotice`, `CallRelayLatency` | idem | 📝 ❌ |
| `CallTerminate` | idem + `Reason` | ⛔ (descarta) |

### 4.11 Botões

| Evento / fila | `data` | Braço |
|---|---|---|
| `ButtonClick` / `buttonclick` | `{ buttonId, buttonText, type, paramsJSON, phone, jid, pushName, messageId, chat, fromMe }`, `type` ∈ `buttons_response`, `list_response`, `template_button_reply`, `native_flow_response` | 📝 (o texto do botão chega pelo próprio `Message`, ver tabela 5) |

### 4.12 Outros — ❌ não trata (só 📝)

`LabelEdit`, `LabelAssociationChat`, `LabelAssociationMessage` (etiquetas do WhatsApp Business), `NewsletterJoin`, `NewsletterLeave` (canais), `PasskeyRequest`, `PasskeyError`, `PasskeyConfirmation` (pareamento por passkey). Não fazem parte do padrão; o Inova Conecta Go publica quando assinados, no mesmo formato (evento cru da whatsmeow).

---

## 5. Tipos de mensagem (dentro de `Message`)

O braço decide o tipo assim (`getMediaType`), na ordem:

1. `protocolMessage` tipo 3 com `ephemeralExpiration` → `ephemeralSetting` (mensagem de sistema: temporárias ligadas/desligadas);
2. `protocolMessage` tipo 0 com `key.ID` → `messageRevoked` (apagada);
3. mídia no título de template → tipo da mídia;
4. template com botões de resposta rápida → `buttonsMessage`;
5. `Info.MediaType` ou `Info.Type` (se não for `text`) normalizado: contém `sticker` ou mime `webp` → `sticker`; `image`/`photo` → `image`; `video` → `video`; `audio`/`ptt`/`voice` → `audio`; `document`/`application`/`file` → `document`; `location` → `locationMessage`; `contact`/`vcard` → `contactMessage`; `poll` → `poll`; `reaction` → `reaction`; `text`/`conversation`/`chat` → `chat`; **qualquer outro valor passa cru** (ex.: `url`, `list_response`, `ptv`);
6. pela chave presente em `Message` (image, video, audio, document, sticker, location/liveLocation, contact/contactsArray, pollCreation V1/V2/V3);
7. tem base64 → tipo pelo mime; senão `chat`.

| Tipo | Onde está o conteúdo | Campos lidos pelo braço | Braço |
|---|---|---|---|
| **Texto** | `conversation` ou `extendedTextMessage.text` | texto; `extendedTextMessage.contextInfo` (citação, encaminhada) | ✅ |
| **Texto com prévia de link** | `extendedTextMessage` (`MediaType: url`) | igual ao texto | ✅ texto; tipo pode sair cru como `url` |
| **Imagem** | `imageMessage` | `caption`, `mimetype`, `URL`, `directPath`, `mediaKey`, `fileName` (não tem; usa o id), `contextInfo` | ✅ braço baixa e descriptografa |
| **Vídeo** / **GIF** | `videoMessage` (`gifPlayback`) | idem imagem | ✅ GIF vira vídeo |
| **Vídeo redondo** (PTV) | `ptvMessage` | mesmos do `videoMessage` | ✅ desde 18/12: o braço lê como vídeo e marca `isPtv` (o chat mostra redondo) |
| **Áudio / áudio de voz** | `audioMessage` (`ptt: true` = voz) | `mimetype`, `URL`, `directPath`, `mediaKey` | ✅ (não diferencia voz de arquivo de áudio) |
| **Documento** | `documentMessage` | `caption`, `fileName`, `mimetype`, `URL`, `directPath`, `mediaKey` | ✅ |
| **Documento com legenda** | `documentWithCaptionMessage.message.documentMessage` | — | ✅ desde que publicado já desembrulhado (a whatsmeow desembrulha) |
| **Figurinha** | `stickerMessage` (animada: `isAnimated`) | `mimetype` (webp), `URL`, `directPath`, `mediaKey` | ✅ |
| **Localização** | `locationMessage` | `degreesLatitude`, `degreesLongitude`, `name`, `JPEGThumbnail` | ✅ vira link do Google Maps (+ miniatura) |
| **Localização em tempo real** | `liveLocationMessage` | idem | ✅ prefixo "Localizacao em tempo real" |
| **Contato** | `contactMessage.vcard` | `vcard` | ✅ |
| **Vários contatos** | `contactsArrayMessage.contacts[].vcard` | `vcard` de cada | ✅ juntos |
| **Reação** | `reactionMessage` | `key.ID` (alvo), `text` (vazio = tirou a reação) | ✅ |
| **Reação criptografada** | `encReactionMessage` | — | ❌ (precisa `DecryptReaction`) |
| **Edição** | `protocolMessage` tipo 14 + `editedMessage` (texto, ou legenda de imagem/vídeo/documento); ou `Info.Edit = "1"` | `protocolMessage.key.ID` ou `secretEncryptedMessage.targetMessageKey.ID` (alvo); texto novo | ✅ (formato decifrado) |
| **Apagada para todos** | `protocolMessage` tipo 0 + `key.ID` | `key.ID` (alvo) | ✅ `messageRevoked` |
| **Temporárias ligadas/desligadas** | `protocolMessage` tipo 3 + `ephemeralExpiration` | segundos | ✅ mensagem de sistema |
| **Enquete criada** | `pollCreationMessage` / `V2` / `V3` | `name`, `options[].optionName` | ✅ vira texto "Enquete: ... - opção" |
| **Voto em enquete** | `pollUpdateMessage` (criptografado) + `data.pollVote` decifrado | `selectedOptions[]`, `known` | ✅ desde 18/12: o braço lê `pollVote` e o InovaWeb atualiza a enquete (contagem e quem votou) |
| **Resposta de botão** | `buttonsResponseMessage` | `selectedDisplayText` | ✅ |
| **Resposta de lista** | `listResponseMessage` | `title` | ✅ |
| **Resposta de botão de template** | `templateButtonReplyMessage` | `selectedDisplayText`, `selectedID` | ✅ |
| **Resposta de botão "native flow"** (botões novos) | `interactiveResponseMessage.nativeFlowResponseMessage` (`paramsJSON`) | — | ❌ chega sem texto |
| **Template de empresa / marketing** | `templateMessage` (`hydratedTemplate`/`hydratedFourRowTemplate`) | título, conteúdo, rodapé, botões de resposta rápida, mídia do título (`mediaKey`, `JPEGThumbnail` de reserva) | ✅ texto com `[BUTTON]` e opções numeradas |
| **Mensagem com botões / lista** (recebida de empresa) | `buttonsMessage`, `listMessage`, `interactiveMessage` | — | ❌ |
| **Álbum** (marcador de várias fotos) | `albumMessage` / `MediaType: collection` | — | ⛔ de propósito (as fotos chegam uma a uma) |
| **Resposta a status** | `contextInfo.remoteJID = status@broadcast` ou `entryPointConversionSource = status`, mídia em `contextInfo.quotedMessage` | mídia citada (`URL`, `directPath`, `mediaKey`, `JPEGThumbnail`) | ✅ mostra a mídia do status |
| **Encaminhada** | `contextInfo.isForwarded` / `forwardingScore` | | ✅ selo "Encaminhada" |
| **Citação** | `contextInfo.stanzaID` (ou `data.quoted.stanzaID`) | id citado | ✅ |
| **Visualização única** | desembrulhada pela whatsmeow (`IsViewOnce`) | igual à mídia | ✅ como mídia comum |
| **Convite de grupo** | `groupInviteMessage` | — | ❌ |
| **Evento (agenda)** | `eventMessage` | — | ❌ |
| **Pedido / produto** | `orderMessage`, `productMessage` | — | ❌ |
| **Menção de status / fixar / manter** | `statusMentionMessage`, `pinInChatMessage`, `keepInChatMessage` | — | ❌ |
| **Mídia anexada a resposta** | `associatedChildMessage` | — | ❌ (a Evolution baixa; o braço não lê) |

Comuns a todo tipo de mídia: `mediaKey` + (`directPath` ou `URL`) bastam para o braço baixar; `base64` e `mediaUrl` são opcionais.

---

## 6. Decisões pendentes (para você)

1. ~~Chave da conexão em texto no webhook~~ **Decidido (14/12):** guardada criptografada (AES-256-GCM, `TOKEN_ENCRYPTION_KEY`) junto com o hash.
2. **Itens ❌ que valem a pena** (minha ordem de valor): voto de enquete; "digitando..." no chat; resposta de botão "native flow"; aviso de chamada (e recusar automático); `referral` de anúncio; vídeo redondo (PTV); aviso de bloqueio temporário; `ReadSelf`/`Played` nos recibos; convite de grupo; reação criptografada.
3. **Bug provável no braço:** `GroupInfo` lê `data.Name` como texto; na whatsmeow é objeto (`Name.Name`). O Inova Conecta Go publica igual à whatsmeow (o braço é que deveria ler `Name.Name`).
4. **Usar o `identity` (LID + número) no braço** em vez das trocas atuais.
5. ~~Filas com nome descritivo~~ **Decidido (14/12):** o braço passou a ler os dois formatos (ainda sem deploy) e o padrão do Inova Conecta Go virou `QUEUE_NAMING=descriptive` (pedido do usuário). `classic` continua disponível.

---

## 7. Como o Inova Conecta Go implementa (Fase 2)

- Código: `internal/session/events.go` (cada evento), `internal/session/publish.go` (envelope, assinatura, LID + número, nome das filas), `internal/outbound/` (RabbitMQ, webhook, fila de saída).
- **Filas:** `QUEUE_NAMING=descriptive` (padrão: `<empresa>.<conexão>.<id>.<evento>`). `classic` (`<id>.<evento>`, igual à Evolution Go) para consumidores que só leem o formato antigo.
- **Diferenças propositais em relação à Evolution Go** (todas compatíveis com o braço):
  - `Connected` sai sempre (a Evolution só manda se a conta tiver nome);
  - na troca LID → número, mensagem **enviada pela própria conta** não tem o `Chat` trocado (na Evolution ele virava o número da própria conta);
  - `KeepAliveTimeout`/`KeepAliveRestored`/`OfflineSyncCompleted` saem com a assinatura `CONNECTION`;
  - edição criptografada é sempre decifrada (na Evolution, só com o patch #128).
- **Mensagens só de "manutenção"** (distribuição de chave do grupo, sincronização de figurinha, resposta criptografada de evento, sem conteúdo) não são publicadas, igual à Evolution. A distribuição de chave chega como mensagem separada com o mesmo ID da mensagem de verdade.
- **Ainda iguais à Evolution (decidir depois, itens ❌):** voto de enquete e reação criptografada saem como vieram; `referral` não é montado à parte (está dentro do `contextInfo` da mensagem); `Played` não sai nos recibos.
- `groupData` vem de um cache de 5 minutos por grupo (zerado quando chega `GroupInfo`, `JoinedGroup` ou `Picture` do grupo).

## 8. Rotas da API que o braço chama (Fase 3)

`/instance/create`, `/instance/connect/`, `/instance/qr/`, `/instance/status`, `/instance/all`, `/instance/info/{id}`, `/instance/reconnect`, `/instance/forcereconnect/{id}`, `/instance/disconnect`, `/instance/logout`, `/instance/delete/{id}`, `/instance/{id}/advanced-settings`, `/send/text`, `/send/media`, `/send/sticker`, `/send/location`, `/send/contact`, `/send/poll`, `/send/list`, `/send/button`, `/send/carousel`, `/send/link`, `/message/react`, `/message/edit`, `/message/delete`, `/message/markread`, `/message/presence`, `/message/status`, `/user/check`, `/user/avatar`, `/user/contacts`, `/user/profileName`, `/user/profilePicture`.

O `create` recebe a chave da conexão **escolhida pelo braço** (`token`); o `connect` recebe `subscribe`, `webhookUrl`, `rabbitmqEnable`, `phone` (código de pareamento) e `immediate`.

### Situação (Fase 3 completa, 14/12/2026)

Implementadas em `internal/compat/` (formato da Evolution Go: `apikey` no cabeçalho; sucesso `{"message":"success","data":...}`; erro `{"error":"..."}`):

| Rota | Chave | Situação |
|---|---|---|
| `POST /instance/create` | global | ✅ testada (nome com acento e repetido aceitos; a chave vem do braço) |
| `GET /instance/all`, `GET /instance/info/{id}` | global | ✅ testadas (trazem `token`, `jid`, `connected`, `events`) |
| `DELETE /instance/delete/{id}` | global | ✅ testada (a chave da apagada deixa de valer) |
| `POST /instance/forcereconnect/{id}` `{number}` | global ou da conexão | feita (sem número salvo, procura a sessão guardada do número, com ou sem o 9º dígito) |
| `POST /instance/connect/` | da conexão | ✅ testada (grava webhook, eventos e RabbitMQ; com a conexão aberta não derruba; campo ausente no corpo mantém o valor salvo) |
| `GET /instance/status`, `GET`/`PUT /instance/{id}/advanced-settings` | da conexão | ✅ testadas |
| `GET /instance/qr/`, `POST /instance/disconnect`, `POST /instance/reconnect`, `DELETE /instance/logout` | da conexão | feitas |
| `POST /send/text` | da conexão | ✅ testada (número com o 9º dígito; devolve `Info.ID`) |
| `POST /message/react`, `/presence`, `/markread`, `/delete`, `/edit`, `/status` | da conexão | ✅ testadas (cada envio gera o `SendMessage` de volta; recibos atualizam o `/status`) |
| `POST /user/check`, `/avatar`, `GET /user/contacts` | da conexão | ✅ testadas |
| `POST /user/profileName`, `/profilePicture` | da conexão | feitas; não testadas sem autorização (mudam o perfil real) |
| `POST /send/media` JSON (`url` com endereço, data URI ou base64 puro) e multipart (`file`) | da conexão | ✅ testadas: foto, áudio→voz, vídeo, vídeo redondo (`ptv`), documento com e sem legenda, citação no multipart |
| `POST /send/sticker`, `/send/location`, `/send/contact`, `/send/poll`, `/send/link` | da conexão | ✅ testadas (figurinha de PNG e animada de GIF; enquete; link com prévia) |
| `POST /send/button` (resposta, link, copiar, ligar, Pix), `/send/carousel` | da conexão | ✅ entregues, aparecem no iPhone e os toques chegam ao braço com o texto certo. Formato **diferente** da Evolution, ver abaixo |
| `POST /send/list` | da conexão | ❌ **fora do projeto** (decisão de 14/12/2026): responde 501 com erro claro. Nenhum formato de lista aparece no iPhone (ver abaixo) |

Decisões e diferenças em relação à Evolution Go:
- **Nome da conexão pode repetir** (várias empresas com uma "Comercial"): quem identifica é a ID e a chave, que é única.
- **Número do destinatário:** igual à Evolution, pergunta ao servidor se o número tem conta (primeiro como veio, depois com a regra do país) e usa o número que ele devolve. **Diferença:** o resultado fica 30 min em memória (5 min quando não tem conta), em vez de perguntar a cada envio (`CHECK_USER_EXISTS=false` desliga a checagem).
- **México:** a Evolution tira 2 dígitos depois do 52 (`jid[4:]`); aqui tira só o "1" de celular. Brasil (9º dígito, DDD ≥ 31) e Argentina iguais.
- **Status da mensagem** (`/message/status`): só das mensagens enviadas pela API, atualizado pelos recibos, guardado 30 dias (`ic_message_status`).
- **Mensagem de chamada recusada** (`msgRejectCall`): enviada quando `rejectCall` está ligado.
- **`/user/check` com LID:** quando o servidor responde só com o LID, `JID` e `RemoteJID` vêm com o LID, como na Evolution. **Diferença:** aqui o `LID` vem preenchido e há o campo extra `PhoneNumber` (o número, pelo mapa LID↔número da whatsmeow), que o backend já lê; na Evolution o `LID` vem `null` e o número fica sem confirmação.
- **Mídia (Fase 3b):** `url` aceita endereço http(s), data URI **ou base64 puro** (o `EvolutionWbotAdapter` do braço manda assim; a Evolution só baixava URL). Limite `MEDIA_MAX_MB` (padrão 100). No multipart, `quoted` (JSON, como o braço manda) e `formatJid` são lidos; a Evolution só lia `quoted.messageId`.
- **Foto:** JPEG e PNG vão como vieram; WebP e GIF viram JPEG (a Evolution mandava o WebP com o rótulo de JPEG). Vai com largura, altura e miniatura.
- **Áudio:** sempre mensagem de voz (PTT) em ogg/opus mono 48 kHz, convertido pelo ffmpeg, com duração (lida do próprio ogg) e a forma de onda de 64 barras (a Evolution não mandava a forma de onda). Sem ffmpeg, só aceita o que já vier em ogg/opus.
- **Vídeo:** só contêiner MP4/MOV (caixa `ftyp`), como a Evolution; com ffmpeg vai com duração, tamanho e miniatura do 1º quadro.
- **Documento:** tipo pelo informado, depois pela extensão, depois pelo conteúdo; com legenda vai embrulhado em `documentWithCaptionMessage` (como o celular). **Sem** miniatura da 1ª página do PDF (a Evolution usa o `pdftoppm`).
- **Figurinha:** WebP vai como veio; outros formatos viram WebP 512x512 com borda transparente pelo ffmpeg; **GIF vira figurinha animada** (até 6 s). A Evolution aceitava só URL e só estática.
- **Contato:** vCard com nome, empresa e `waid` (botão "Conversar"); caracteres especiais escapados.
- **Enquete:** 2 a 12 opções diferentes; `maxAnswer` 1 = uma resposta, 0 = várias. Votos: ver a decisão pendente da seção 6.
- **Link:** título, descrição e imagem do corpo; o que faltar é lido da página (Open Graph). Página fora do ar → sai sem prévia (a Evolution dava erro e trocava o que veio no corpo pelo da página). Se `url` não estiver no texto, é acrescentada.
- **Evento `SendMessage`:** sai desembrulhado e sem miniaturas, igual às recebidas. Observação: o braço **ignora** esse evento (só marca a conexão como ativa); a mensagem enviada entra no ticket pela resposta da rota (`Info.ID` + o texto que o próprio braço monta).
- **Botões, lista e carrossel (Fase 3c) — formato medido no servidor em 14/12/2026:** o que a Evolution Go manda hoje é recusado ou some. Medições com o número de teste:
  - botões antigos (`ButtonsMessage`, marca `<biz><buttons/>`): erro **405**; com a marca da Evolution junto: **479**;
  - fluxo nativo sem `v="9"` em `<native_flow name="mixed">`: erro **473**;
  - lista antiga (`ListMessage`, embrulhada ou não): erro **405** com a marca `<biz><list type="single_select">` que a whatsmeow põe; com o tipo `PRODUCT_LIST` (marca `product_list`) o servidor aceita e entrega, mas **não aparece no iPhone**;
  - lista nova (fluxo nativo `single_select`): entregue, mas **não aparece no iPhone** (só Android, conforme zapo #355);
  - por isso a **lista ficou fora** do projeto; a rota responde 501 (o braço ainda a chama no menu dos fluxos: sugestão para o futuro é trocar por até 3 botões ou menu numerado em texto);
  - com a marca `<bot biz_bot="1"/>` (que a Evolution põe em conversa individual): o servidor **aceita mas não entrega** (nenhum recibo);
  - **o que funciona:** `InteractiveMessage` de fluxo nativo sem embrulho, segredo de 32 bytes, marca `<biz><interactive type="native_flow" v="1"><native_flow v="9" name="mixed"/></interactive></biz>` e **sem** `<bot>`. Botão de resposta = `quick_reply`; ação = `cta_url`/`cta_copy`/`cta_call`; carrossel = cards com fluxo nativo; Pix = `payment_info` com `native_flow name="payment_info"`.
  - Referências: whatsmeow PR #1235 (aberto) e wa-js PR #3715 (aceito), com as mesmas medições.
  - Na whatsmeow atual a marca `<biz><buttons/>`/`<biz><list/>` é posta sozinha sempre que há `ButtonsMessage`/`ListMessage` (até embrulhada): por isso esses formatos não podem mais ser usados.
  - Corpo de entrada igual ao da Evolution (mesmos campos e regras: até 3 de resposta, sem misturar resposta com ação, Pix sozinho, sem Pix no carrossel). Título vai em negrito antes do texto (o fluxo nativo não tem campo de título).
- **Resposta do cliente ao botão/lista:** volta como `interactiveResponseMessage`, que o braço não lê. A mensagem publicada leva junto o equivalente antigo: `buttonsResponseMessage` (+ o texto escolhido em `conversation`, porque em JSON o texto do botão sai aninhado em `Response.SelectedDisplayText` e o braço procura `selectedDisplayText`) ou `listResponseMessage` (`title`, `singleSelectReply.selectedRowID`). Simulado no normalizador do braço: corpo certo ("Sim", "Básico"). O `type` segue o `Info.MediaType` do celular (pode passar cru, ex.: `native_flow_response`, como já passava `list_response` com a Evolution).
- **Achado sobre a Evolution:** a resposta de botão antigo também chegava ao braço **sem texto** com a Evolution (mesmo JSON aninhado).
- **Toques reais (iPhone, 14/12):** botão de resposta (`quick_reply`) volta como `buttonsResponseMessage` (formato antigo), não como `interactiveResponseMessage`; o texto escolhido é copiado para `conversation` e o braço lê ("Sim", "Opção 1", com a citação certa). Botão do carrossel volta como `templateButtonReplyMessage` e o braço já lia ("Quero o 1"). Voto de enquete chega criptografado (corpo vazio, decisão pendente). Lista: fora do projeto.
- **`/instance/connect` sem corpo:** na Evolution o corpo substitui tudo; aqui campo ausente mantém o valor salvo (o braço sempre manda os três, então para ele não muda nada).
