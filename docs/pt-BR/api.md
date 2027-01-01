# Inova Conecta Go — Documentação da API

**[English](../api.md)** · **Português (Brasil)**

> Versão **1.3.2** · licença **GPL-3.0-only** com termos adicionais (veja `LICENSE`, `NOTICE` e `THIRD_PARTY_LICENSES.md`).
> O mesmo conteúdo aparece no painel: aba **Referência** (rotas e eventos) e **Explorar API** (testar as rotas).

O Inova Conecta Go é um serviço em Go que mantém conexões de contas do WhatsApp
(pareadas como "aparelho conectado") e expõe uma API HTTP para:

- criar, conectar (QR code ou código de pareamento), desligar e apagar conexões;
- enviar mensagens (texto, mídia, figurinha, localização, contato, enquete, link,
  botões e carrossel);
- postar stories e ler o catálogo do WhatsApp Business;
- agir sobre mensagens (reagir, editar, apagar, marcar como lida, "digitando...");
- consultar números, fotos de perfil e contatos;
- receber os eventos (mensagens recebidas, recibos, status da conexão, QR code...)
  por **RabbitMQ** e/ou **webhook**;
- acompanhar a saúde de cada número, receber alertas e fazer backups.

Existem **duas APIs** no mesmo servidor:

| API | Para quem | Formato |
|---|---|---|
| [API própria](#5-api-própria-instances) (`/instances/...`) | quem integra do zero | REST simples, erros em português |
| [API compatível](#6-api-compatível-formato-evolution-go) (`/instance`, `/send`, `/message`, `/user`) | quem já usa clientes no formato da Evolution Go | mesmos caminhos, corpos e respostas da Evolution Go |

E um **[painel web](#11-painel-web)** em `/painel/` para fazer tudo pelo navegador.

> O projeto não tem ligação com a Meta nem com o WhatsApp. Use somente com números
> que você tem autorização para operar e respeite os termos de uso do WhatsApp.

---

## Sumário

1. [Instalação](#1-instalação)
2. [Configuração](#2-configuração)
3. [Autenticação](#3-autenticação)
4. [Ciclo de vida de uma conexão](#4-ciclo-de-vida-de-uma-conexão)
5. [API própria (`/instances`)](#5-api-própria-instances)
6. [API compatível (formato Evolution Go)](#6-api-compatível-formato-evolution-go)
7. [Números e destinatários](#7-números-e-destinatários)
8. [Eventos (RabbitMQ e webhook)](#8-eventos-rabbitmq-e-webhook)
9. [Erros](#9-erros)
10. [Limites e comportamentos](#10-limites-e-comportamentos)
11. [Painel web](#11-painel-web)
12. [MCP (IA operando o servidor)](#12-mcp-ia-operando-o-servidor)

---

## 1. Instalação

### Requisitos

| Item | Obrigatório | Para quê |
|---|---|---|
| PostgreSQL 13+ | sim | conexões, chaves da sessão, fila de saída dos eventos |
| RabbitMQ 3.8+ | não | entrega dos eventos em filas (sem ele, só webhook) |
| ffmpeg | não (a imagem Docker já traz) | áudio como mensagem de voz, figurinha a partir de PNG/JPG/GIF, prévia de vídeo |

### Docker

Para produção, use o **Docker Compose** da pasta `deploy/` (serviço + PostgreSQL +
RabbitMQ, com limites de memória, verificação de saúde e logs rotativos). Guia
completo em [docs/producao.md](producao.md):

```bash
cd deploy
cp .env.example .env      # preencha as chaves (nunca suba o .env para o git)
docker compose up -d --build
```

Só o serviço, apontando para um banco e um RabbitMQ que já existem:

```bash
docker build --build-arg VERSION=1.3.2 -t inova-conecta-go:1.3.2 .

docker run -d --name inova-conecta-go -p 8095:8095 \
  -e DATABASE_URL="postgres://usuario:senha@db:5432/conecta?sslmode=disable" \
  -e GLOBAL_API_KEY="<chave-global-longa-e-aleatória>" \
  -e TOKEN_ENCRYPTION_KEY="<outra-chave-longa-e-aleatória>" \
  -e AMQP_URL="amqp://usuario:senha@rabbit:5672/" \
  inova-conecta-go:1.3.2
```

As tabelas são criadas sozinhas na primeira subida.

### Sem Docker

```bash
cp .env.example .env      # preencha as variáveis
go run ./cmd/inova-conecta-go
```

### Conferir se subiu

```bash
curl http://localhost:8095/health
# {"database":"ok","status":"ok","version":"1.3.2"}   (503 se o banco não responder)
```

---

## 2. Configuração

Tudo por variáveis de ambiente (ou arquivo `.env` na pasta onde o serviço roda).

| Variável | Padrão | Descrição |
|---|---|---|
| `PORT` | `8095` | Porta da API. |
| `DATABASE_URL` | — (obrigatória) | Endereço do PostgreSQL. |
| `GLOBAL_API_KEY` | — (obrigatória, mín. 32) | Chave global: acesso total. Gere com `openssl rand -hex 32`. |
| `TOKEN_ENCRYPTION_KEY` | — (obrigatória, mín. 16) | Criptografa a chave de cada conexão no banco. **Não troque depois**: as chaves guardadas deixam de abrir. |
| `AMQP_URL` | vazio | RabbitMQ para os eventos. Vazio = só webhook. |
| `QUEUE_MAX_LENGTH` | `0` | Limite **inicial** de mensagens por fila do RabbitMQ (0 = sem limite). Depois de trocado pelo painel, vale o gravado no banco. Ver [Limite das filas do RabbitMQ](#limite-das-filas-do-rabbitmq). |
| `RABBITMQ_MANAGEMENT_URL` | vazio | API de administração do RabbitMQ, usada para gravar a política do limite (ex.: `http://usuario:senha@rabbit:15672`). Vazia = mesmo host e usuário do `AMQP_URL`, porta 15672. |
| `QUEUE_NAMING` | `descriptive` | Nome das filas: `descriptive` = `<empresa>.<conexão>.<id>.<evento>` (fácil de achar no painel do RabbitMQ); `classic` = `<id>.<evento>`, igual à Evolution Go, para consumidores que só leem esse formato. |
| `QR_MAX_CODES` | `4` | QR codes sem leitura antes de parar a conexão (de 1 a 4; acima de 4 vale 4). |
| `RESTORE_DELAY_MS` | `300` | Intervalo entre uma conexão e outra ao reconectar tudo na subida. |
| `DEVICE_NAME` | `Inova Conecta` | Nome mostrado no celular em "Aparelhos conectados". |
| `CHECK_USER_EXISTS` | `true` | Antes de enviar, confere se o número tem conta e usa o número que o servidor devolve (resolve o 9º dígito no Brasil). O resultado fica 30 min em memória. |
| `MEDIA_MAX_MB` | `100` | Tamanho máximo de uma mídia recebida para envio. |
| `FFMPEG_PATH` | `ffmpeg` | Executável do ffmpeg (nome no PATH ou caminho completo). |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error`. |
| `LOG_FORMAT` | `text` | `text` (leitura humana) ou `json` (uma linha JSON por registro, para coletores de log como o Loki). |
| `LIB_LOG_LEVEL` | `warn` | Nível de log da biblioteca de conexão (muito verbosa em `debug`). |
| `BACKUP_DIR` | `backups` (`/backups` na imagem) | Pasta dos [backups](#backups). No Docker, monte um volume nela (o Compose do projeto já monta). |
| `PANEL_ENABLED` | `true` | Painel web em `/painel/`. `false` desliga. |
| `MCP_ENABLED` | `false` | Valor **inicial** do servidor [MCP](#12-mcp-ia-operando-o-servidor) em `/mcp`. Depois quem manda é o painel (aba Servidor), gravado no banco. |
| `MCP_READONLY` | `false` | Valor inicial do modo só leitura do MCP (ver, diagnosticar, logs). Também muda pelo painel. |
| `CORS_ORIGINS` | vazio | Origens que podem chamar a API pelo navegador, separadas por vírgula (ex.: painel hospedado em outro domínio). Vazio = só o próprio servidor; `*` = qualquer uma. |
| `METRICS_KEY` | vazio | Chave só para `GET /metrics` (Prometheus/Grafana), sem acesso ao resto da API. Vazia = só a chave global abre. Mínimo de 16 caracteres. |
| `TRUSTED_PROXIES` | vazio | Proxies reversos na frente do serviço (HAProxy, Nginx, Caddy), em IP ou CIDR, separados por vírgula. Só para conexões vindas deles o IP real do cliente é lido de `X-Forwarded-For` / `X-Real-IP`, para o [limite de tentativas](#limite-de-tentativas) bloquear o IP certo. Vazio = o IP da conexão. |
| `OUTBOUND_PROTECTION` | `false` | Estado **inicial** da [proteção de endereços internos](#proteção-de-endereços-internos-ssrf) (SSRF). Desligada por padrão; ligue no painel (aba **Segurança**), recomendado em produção. Depois de salvo no painel, vale o do banco. |
| `OUTBOUND_ALLOW_NETWORKS` | vazio | Redes internas que o serviço pode chamar quando a proteção está ligada, em CIDR ou IP, separadas por vírgula (ex.: `10.0.0.12` ou `172.18.0.0/16`). Só o valor inicial: depois se troca pelo painel (aba **Segurança**). Veja [Proteção de endereços internos](#proteção-de-endereços-internos-ssrf). |

---

## 3. Autenticação

> Chaves, bloqueio de IP, proteção de endereços internos, HTTPS e problemas comuns, passo a passo:
> **[guia de segurança](seguranca.md)**.

Toda rota (menos `/health`; `/metrics` aceita também a `METRICS_KEY`) exige uma chave no cabeçalho **`apikey`**.

| Chave | O que é | Acesso |
|---|---|---|
| **Global** (`GLOBAL_API_KEY`) | definida na instalação | tudo: criar, listar e apagar conexões, e operar qualquer uma |
| **Da conexão** (`token`) | uma por conexão, escolhida na criação ou gerada pelo serviço | só a própria conexão |

- Na API própria a chave também pode ir como `Authorization: Bearer <chave>`.
- Na API compatível, a chave da conexão **é** quem diz qual conexão usar (rotas como
  `/send/text` não têm o ID no caminho).
- A chave de cada conexão é guardada criptografada (e com hash para a conferência).
  Pode ser consultada depois por quem tem a chave global ou a própria chave.

### Idioma das respostas

A API própria responde em português por padrão. Mande `Accept-Language: en` (ou `en-US`)
para receber o **checklist do diagnóstico**, os **motivos de status** do histórico e as
**mensagens de erro** em inglês. Sem o cabeçalho, ou com `pt-BR`, nada muda. O painel web
manda o cabeçalho com o idioma escolhido nele. A API compatível (formato Evolution Go)
responde sempre em inglês, como a Evolution Go.

```bash
curl -H "apikey: $GLOBAL_API_KEY" -H "Accept-Language: en" http://localhost:8095/instances/nao-existe
# {"error":"connection not found"}
```

```bash
curl -H "apikey: $GLOBAL_API_KEY" http://localhost:8095/instances
```

---

## 4. Ciclo de vida de uma conexão

### Status

| Status | Significado |
|---|---|
| `created` | criada, nunca conectou |
| `connecting` | abrindo a conexão |
| `qr` | esperando a leitura do QR code ou do código de pareamento |
| `connected` | conectada e pronta para enviar e receber |
| `reconnecting` | caiu; o serviço está tentando voltar sozinho |
| `disconnected` | parada (pedido da API ou serviço desligado) |
| `logged_out` | o aparelho foi desconectado pelo celular; é preciso parear de novo |
| `qr_expired` | passou de `QR_MAX_CODES` QR codes sem leitura; o pareamento foi encerrado |
| `banned` | bloqueio temporário da conta |
| `replaced` | outra conexão abriu com a mesma sessão; esta parou |

### Regras

1. **Subida sem clique:** ao iniciar, o serviço reconecta sozinho todas as conexões
   pareadas e ativas. Ele nunca gera QR code na subida.
2. **QR nunca em loop:** no máximo **4** QR codes por tentativa (`QR_MAX_CODES`). Depois do
   último sem leitura, a conexão **para** (`qr_expired`) e só volta com um novo pedido de
   conexão, que começa do QR 1 de novo.
3. **Saiu pelo celular** (`logged_out`): as chaves da sessão são apagadas e a conexão
   não volta sozinha.
4. **Queda de rede:** a conexão tenta voltar sozinha, com espera crescente.
5. **Eventos não se perdem:** o servidor do WhatsApp só recebe a confirmação de uma
   mensagem depois que o evento foi publicado (ou guardado na fila de saída).

### Fluxo típico

1. Criar a conexão (`POST /instances` ou `POST /instance/create`).
2. Conectar (`POST /instances/{id}/connect` ou `POST /instance/connect`).
3. Ler o QR code (`GET /instances/{id}/qr.png`) com o celular em
   **Aparelhos conectados > Conectar um aparelho**, ou digitar o código de
   pareamento (quando a conexão foi pedida com `phone`).
4. Acompanhar o evento `Connected` (ou o status `connected`).

---

## 5. API própria (`/instances`)

Respostas em JSON. Erros: `{"error": "mensagem"}` (veja [Erros](#9-erros)).

### Objeto conexão

```json
{
  "id": "9ce35207-e415-4518-8783-4533f25568d8",
  "name": "comercial",
  "tenant": "Minha Empresa",
  "jid": "5511999998888:51@s.whatsapp.net",
  "status": "connected",
  "statusReason": "",
  "autoConnect": true,
  "qrCount": 0,
  "settings": {
    "webhookUrl": "https://meu-sistema.exemplo/webhook",
    "events": ["MESSAGE", "CONNECTION", "QRCODE", "READ_RECEIPT", "PICTURE"],
    "rabbitmq": true,
    "alwaysOnline": false,
    "rejectCall": false,
    "readMessages": false,
    "ignoreGroups": false,
    "ignoreStatus": false,
    "msgRejectCall": ""
  },
  "proxy": { "protocol": "socks5", "host": "proxy.exemplo.com", "port": "1080", "username": "ana", "hasPassword": true },
  "createdAt": "2026-12-14T09:00:00-03:00",
  "updatedAt": "2026-12-14T09:05:00-03:00",
  "connected": true,
  "loggedIn": true,
  "profileName": "Nome do perfil"
}
```

- `proxy` só aparece quando a conexão tem proxy; a senha nunca é devolvida (`hasPassword` diz se há uma guardada).
- `profileName` é o nome do perfil da conta, quando conectada.

### Configurações (`settings`)

| Campo | Tipo | Descrição |
|---|---|---|
| `tenant` | texto (até 64) | Nome da empresa dona da conexão. Vai em todo evento e no nome da fila `descriptive`. |
| `webhookUrl` | URL http(s) | Para onde os eventos são enviados por POST. Vazio = sem webhook. |
| `events` | lista | Eventos assinados ([lista](#assinaturas)). Vazio = padrão `MESSAGE, CONNECTION, QRCODE, READ_RECEIPT, PICTURE`. |
| `rabbitmq` | bool | Publica os eventos no RabbitMQ (exige `AMQP_URL`). |
| `alwaysOnline` | bool | `true`: fica "online" o tempo todo. `false` (recomendado): avisa "offline" ao conectar e só fica online durante o "digitando"; volta a offline 10 s depois. Conta online direto faz o celular do dono parar de receber notificações. Com `false`, a conexão também fica online por alguns segundos a cada 20 h, para o WhatsApp não desligar o aparelho vinculado por falta de uso. |
| `rejectCall` | bool | Recusa chamadas de voz/vídeo automaticamente. |
| `readMessages` | bool | Marca como lidas as mensagens recebidas. |
| `ignoreGroups` | bool | Não publica eventos de grupos. |
| `ignoreStatus` | bool | Não publica eventos de status (stories). As visualizações dos stories postados pela própria conexão (`Receipt` com `state: "Read"`) e o evento `Story` continuam saindo. |
| `msgRejectCall` | texto | Mensagem enviada a quem ligou quando `rejectCall` recusa a chamada. |

### Rotas

| Método e caminho | Chave | Descrição |
|---|---|---|
| `GET /health` | nenhuma | Saúde, versão e banco: `200` com `{"status":"ok","database":"ok","version":"1.3.2","panel":"index-AbC123.js"}`; `503` se o banco não responder em 2 s (usado pelo healthcheck do Docker). `panel` é o arquivo principal do painel embutido: o painel aberto compara com o seu e se atualiza quando muda. |
| `GET /metrics` | global ou `METRICS_KEY` | Números do servidor no formato do Prometheus. Ver [docs/producao.md](producao.md#métricas). |
| `POST /instances` | global | Cria uma conexão. |
| `GET /instances` | global | Lista as conexões. |
| `GET /instances/{id}` | global ou da conexão | Dados de uma conexão. |
| `DELETE /instances/{id}` | global | Apaga a conexão: sai do aparelho, apaga as chaves, os eventos dela parados na fila de saída e as **filas dela no RabbitMQ** (com o que estiver nelas). Se o RabbitMQ estiver fora, as filas são apagadas depois, sozinhas (de hora em hora). |
| `PUT /instances/{id}/name` | global ou da conexão | Renomeia a conexão: `{"name": "comercial"}` (1 a 64 letras, números, ponto, hífen ou sublinhado). Ela continua no ar, com a mesma ID, chave e sessão. O webhook recebe `InstanceUpdated` com `changed: ["name"]`. Veja os [nomes das filas](eventos.md) se o seu sistema lê o RabbitMQ. |
| `GET /instances/{id}/catalog?limit=&after=` | global ou da conexão | Lê o catálogo da conta conectada (WhatsApp Business), só leitura. Até 50 produtos por página: `{"products": [{"id", "retailerId", "name", "description", "price", "currency", "url", "hidden", "status", "images": [{"url", "thumbnail"}]}], "next"}`. `price` vem na moeda (`89.9`), `0` = sem preço. Para a próxima página, mande `next` em `after`; sem `next` = acabou. Os endereços das fotos são **temporários**: baixe na hora. `409` = não conectada, `422` = o WhatsApp não liberou o catálogo, `504` = sem resposta a tempo |
| `PUT /instances/{id}/settings` | global ou da conexão | Troca empresa, webhook, eventos, RabbitMQ e opções. Vale na hora. O corpo substitui todas as configurações. |
| `PUT /instances/{id}/proxy` | global ou da conexão | Grava, troca ou remove o proxy. Vale a partir da próxima conexão. |
| `GET /instances/{id}/token` | global ou da conexão | Mostra a chave da conexão. |
| `POST /instances/{id}/token` | global | Gera uma chave nova (a antiga deixa de valer). |
| `POST /instances/{id}/connect` | global ou da conexão | Conecta (QR ou código de pareamento). |
| `GET /instances/{id}/qr` | global ou da conexão | QR code atual em texto. |
| `GET /instances/{id}/qr.png` | global ou da conexão | QR code atual em imagem PNG. |
| `POST /instances/{id}/disconnect` | global ou da conexão | Desliga sem apagar a sessão (não volta sozinha na subida). |
| `POST /instances/{id}/logout` | global ou da conexão | Sai do aparelho e apaga as chaves (precisa parear de novo). |
| `POST /instances/{id}/send/text` | global ou da conexão | Envia um texto. |

#### `POST /instances` — criar

Corpo: `name` (obrigatório; 1 a 64 letras, números, `.`, `-` ou `_`), `token`
(opcional; 16 a 128 caracteres sem espaço; vazio = gerado), `proxy` (opcional,
[formato abaixo](#put-instancesidproxy--proxy)) e as [configurações](#configurações-settings).

```bash
curl -X POST http://localhost:8095/instances \
  -H "apikey: $GLOBAL_API_KEY" -H "Content-Type: application/json" \
  -d '{"name":"comercial","tenant":"Minha Empresa","webhookUrl":"https://meu-sistema.exemplo/webhook","rabbitmq":true}'
```

Resposta `201`: `{"instance": {...}, "token": "<chave-da-conexão>"}`.
Erros: `400` (nome, token, URL ou evento inválido), `409` (chave já usada).

#### `PUT /instances/{id}/proxy` — proxy

```json
{ "protocol": "socks5", "host": "proxy.exemplo.com", "port": "1080", "username": "ana", "password": "senha" }
```

- `protocol`: `http` (padrão), `https` ou `socks5`; `port` de 1 a 65535; usuário e senha opcionais.
- `password` vazio com o mesmo `username` **mantém** a senha guardada.
- `host` vazio **remove** o proxy.
- A senha fica criptografada no banco (como a chave da conexão).
- O proxy vale para a conexão e para o envio/recebimento de mídias, a partir da próxima conexão.

Resposta `200`: o [objeto conexão](#objeto-conexão). Erro `400` com o motivo (protocolo, host ou porta inválidos).

#### `POST /instances/{id}/connect` — conectar

Corpo opcional: `{"phone": "5511999998888"}` para parear por **código** em vez de QR.

Resposta `200`: `{"instance": {...}, "pairingCode": "ABCD-EFGH"}` (`pairingCode` só
quando `phone` foi enviado). Sem `phone`, leia o QR em `/qr` ou `/qr.png`.

#### `GET /instances/{id}/qr`

Resposta `200`: `{"code": "<texto do QR>", "count": 2, "maxCount": 4}`, onde `count` é quantos QR
já foram gerados nesta rodada e `maxCount` o limite (`QR_MAX_CODES`). `409` se a conexão não está esperando pareamento.

#### `GET /instances/{id}/qr.png`

Imagem PNG 320×320. `404` se não há QR disponível agora.

#### `POST /instances/{id}/send/text`

```json
{ "to": "5511999998888", "text": "Olá!" }
```

`to` aceita número com DDI ou JID (`...@s.whatsapp.net`, `...@g.us`, `...@lid`).
Resposta `200`: `{"id": "3EB0...", "timestamp": "2026-12-14T09:10:00-03:00"}`.
Para os outros tipos de mensagem, use a [API compatível](#63-envio-send).

---

### Diagnóstico e operação

**O que fica guardado:** o checklist é calculado na hora (não é guardado). O **histórico de status**
fica no banco por **7 dias** (limpeza diária automática) e o diagnóstico mostra as **15** mudanças mais
recentes. Os **logs** ficam em memória, nos últimos 2.000 registros do servidor (somem ao reiniciar), e o
diagnóstico mostra os **40** mais recentes da conexão. Ou seja, a tela não cresce sem fim; o botão
**Limpar** (`DELETE /instances/{id}/diagnostics`) apaga o histórico e os logs da conexão na hora.

| Método e caminho | Chave | Descrição |
|---|---|---|
| `GET /server/status` | global | Versão, tempo no ar, memória, conexões por status, RabbitMQ (configurado/conectado), eventos parados na fila e configurações (ffmpeg, nome das filas, limite de QR, painel, MCP). |
| `GET /server/settings` | global | Se o MCP está ligado e em só leitura (`mcpEnabled`, `mcpReadOnly`) e o limite das filas (`queueMaxLength`, 0 = sem limite). |
| `GET /server/events` | global | Eventos em tempo real para o painel (SSE): `ready`, `instance` (`{kind, id}`) a cada mudança numa conexão, `resync` e `: ping` a cada 25 s. Ver [Painel em tempo real](#painel-em-tempo-real-e-versão-nova). |
| `GET /server/resources` | global | CPU, memória e disco do serviço, do contêiner e da máquina (no Linux). |
| `GET /server/queues` | global | Filas do RabbitMQ: mensagens, consumidores, estado e o limite por fila. |
| `DELETE /server/queues/{name}/messages` | global | Esvazia uma fila (apaga as mensagens prontas; a fila continua). |
| `GET /server/mcp-audit` | global | Auditoria do MCP (90 dias); `limit` e `q` na query. |
| `GET /server/security` | global | [Limite de tentativas](#limite-de-tentativas): regras, IPs que nunca são bloqueados, IPs bloqueados agora e o seu IP como o servidor vê. |
| `PUT /server/security` | global | Troca `maxFailures` (0 = desligado), `blockSeconds` (60 a 604800), `allowIPs` e o [bloqueio de endereços internos](#proteção-de-endereços-internos-ssrf) (`outboundEnabled`, `outboundAllow`), na hora e sem reiniciar. |
| `DELETE /server/security/blocked/{ip}` | global | Desbloqueia um IP na hora. |
| `GET /server/mcp-key` | global | Se há [chave do MCP](#autenticação), desde quando e os 4 últimos caracteres (nunca a chave). |
| `POST /server/mcp-key` | global | Gera ou troca a chave do MCP e a devolve **uma vez** (201); a anterior para de valer na hora. Sem reiniciar e sem afetar a API. |
| `DELETE /server/mcp-key` | global | Revoga a chave do MCP (use se vazou). O MCP continua aceitando chaves de conexão. |
| `GET /server/alerts` | global | [Alertas](#alertas): configuração, último envio de cada canal e quantos esperam. Os segredos nunca voltam. |
| `PUT /server/alerts` | global | Salva os alertas (Telegram, e-mail, webhook, espera, conexões que não avisam). |
| `POST /server/alerts/test` | global | Manda um teste pelo `channel` com o que veio no corpo, sem salvar. |
| `POST /server/alerts/telegram/chats` | global | Quem falou com o bot nas últimas 24 h, para achar o `chatId`. |
| `GET /server/backups` | global | [Backups](#backups): lista, configuração e último resultado. `?s3=1` consulta também o S3. |
| `POST /server/backups` | global | Faz um backup agora (201). `{"move": true}` para as conexões antes (mudança de servidor). |
| `PUT /server/backups/settings` | global | Horário, quantos guardar e S3. Testa o S3 antes de salvar. |
| `GET /server/backups/{name}` | global | Baixa o arquivo `.icb`. |
| `DELETE /server/backups/{name}` | global | Apaga do servidor e do S3 (204). |
| `POST /server/backups/restore` | global | Envia um backup (arquivo no corpo, ou JSON com o `name` de um guardado) e confere. Nada muda ainda. |
| `POST /server/backups/restore/confirm` | global | Restaura: cópia de segurança, reinício e troca (202). |
| `DELETE /server/backups/restore` | global | Desiste de uma restauração não confirmada. |
| `POST /server/connections/resume` | global | Reabre as conexões paradas para a mudança de servidor. |
| `GET /server/email` | global | [E-mail de contato e sinal de vida](#tela-de-boas-vindas-e-mail-de-contato-e-sinal-de-vida): situação (`pending`, `skipped`, `saved`), e-mail, se o servidor confirmou, código da instalação e o último sinal. |
| `PUT /server/email` | global | Salva o e-mail de contato (`{"email": "..."}`), substituindo o "pulou". `409` se já há e-mail salvo. |
| `GET /setup/email` | nenhuma | Situação da tela de boas-vindas (`{"state": "pending"}`); nunca o e-mail. |
| `POST /setup/email` | nenhuma | Responde a tela de boas-vindas: `{"email": "..."}` ou `{"skip": true}`. Só enquanto a situação é `pending`; depois `409`. |
| `POST /server/restart` | global | Reinicia o serviço (202; encerra com calma e o Docker sobe de novo). |
| `PUT /server/settings` | global | Liga/desliga o MCP e o só leitura e troca o limite das filas, na hora e sem reiniciar. Campos ausentes ficam como estão. Ver [Limite das filas do RabbitMQ](#limite-das-filas-do-rabbitmq). |
| `GET /logs` | global | Últimos registros (até 2.000 em memória), **sem senhas nem chaves**. Filtros na query: `instance` (nome ou ID), `level` (`debug`, `info`, `warn`, `error`), `q` (texto), `since` (`30m`, `2h` ou data RFC 3339), `limit` (até 1000). |
| `GET /outbox` | global | Eventos parados na fila de saída por conexão e destino: quantidade, o mais antigo, tentativas e último erro. Filtro: `instance` (ID). |
| `GET /instances/{id}/logs` | global ou da conexão | Os mesmos filtros de `/logs`, só desta conexão. |
| `GET /instances/{id}/history` | global ou da conexão | Mudanças de status dos **últimos 7 dias** (conectou, caiu, QR, QR expirou, saiu do aparelho…), da mais recente para a mais antiga. `limit` até 500. |
| `GET /instances/{id}/diagnostics` | global ou da conexão | **Checklist da conexão** (veja abaixo). |
| `GET /instances/{id}/health` | global ou da conexão | **Saúde do número** (veja [abaixo](#saúde-do-número)). |
| `DELETE /instances/{id}/diagnostics` | global ou da conexão | **Limpa o diagnóstico:** apaga o histórico de status da conexão e os logs dela em memória (`{"history": 12, "logs": 38}` = quantos apagou). Não mexe na conexão. |
| `POST /instances/{id}/reconnect` | global ou da conexão | Derruba e abre de novo a conexão. |
| `POST /instances/{id}/webhook/test` | global ou da conexão | Manda um evento `WebhookTest` (mesmo envelope dos eventos reais) direto ao webhook e devolve `{ok, status, ms, error, response}`. |

**Diagnóstico** (`GET /instances/{id}/diagnostics`) devolve `status` (`ok`, `warn` ou
`fail`), `summary`, `checks` (cada um com `label`, `status`, `detail` e `hint` = o que
fazer), `history` (últimas mudanças), `pending` (eventos parados) e `recentLogs`. Os itens:

| Item | O que verifica |
|---|---|
| Sessão pareada | se há sessão salva (número) |
| Conectada agora | se está no ar; senão, por quê (QR, reconectando, saiu do aparelho, QR expirou, bloqueio, aberta em outro lugar, parada) |
| Volta sozinha ao reiniciar | se reconecta na subida do serviço |
| Quedas nas últimas 24 h | quantas vezes ficou **mais de 30 segundos** fora do ar, há quanto tempo foi a última e quanto durou a mais longa. Só as quedas da **última hora** geram alerta (até 3 = atenção, mais = instável); as antigas são só informação. Quando volta em até 30 segundos, é uma **reconexão rápida**: o WhatsApp ou a rede fechou a ligação e outra foi aberta, o que é normal. Ela aparece como informação e só vira atenção com 6 ou mais na última hora. Reinício do serviço não conta |
| Destino dos eventos | avisa se não há webhook nem RabbitMQ |
| Webhook responde | um `HEAD` no endereço (sem mandar evento); para um envio de verdade use `webhook/test` |
| RabbitMQ | ligado na conexão, mas sem `AMQP_URL`; conectado; ou falhando com eventos esperando |
| Eventos parados na fila | quantos, desde quando e o último erro (vira falha depois de 30 min) |
| Proxy | qual está em uso |
| Eventos enviados | a assinatura atual |
| Avisos e erros (30 min) | quantos registros de aviso/erro a conexão teve. Os registros da ligação que fechou e abriu de novo não contam aqui: o item das quedas já cuida deles |

O histórico de status fica em `ic_instance_events` e é apagado depois de 7 dias.

## 6. API compatível (formato Evolution Go)

Mesmos caminhos, corpos e respostas da Evolution Go, para quem já tem um cliente
nesse formato.

- Cabeçalho `apikey`: a **chave da conexão** (ou a global, nas rotas de administração).
- Sucesso: `{"message": "success", "data": ...}`.
- Erro: `{"error": "mensagem"}` (mensagens em inglês, como na Evolution Go).

### 6.1 Instância (`/instance`)

| Método e caminho | Chave | Descrição |
|---|---|---|
| `POST /instance/create` | global | Cria uma conexão com a chave escolhida. |
| `GET /instance/all` | global | Lista as conexões. |
| `GET /instance/info/{id}` | global | Dados de uma conexão. |
| `DELETE /instance/delete/{id}` | global | Apaga a conexão (igual a `DELETE /instances/{id}`, inclusive as filas no RabbitMQ). |
| `POST /instance/forcereconnect/{id}` | global ou da conexão | Reconecta usando a sessão guardada do número. |
| `POST /instance/connect` | da conexão | Grava webhook/eventos/RabbitMQ e conecta. |
| `GET /instance/qr` | da conexão | QR code atual. |
| `GET /instance/status` | da conexão | Se está conectada. |
| `POST /instance/disconnect` | da conexão | Desliga sem apagar a sessão. |
| `POST /instance/reconnect` | da conexão | Derruba e abre de novo. |
| `DELETE /instance/logout` | da conexão | Sai do aparelho e apaga as chaves. |
| `GET /instance/{id}/advanced-settings` | da conexão | Opções avançadas. |
| `PUT /instance/{id}/advanced-settings` | da conexão | Troca as opções avançadas. |

#### `POST /instance/create`

```json
{
  "name": "Comercial",
  "token": "chave-escolhida-com-16-a-128-caracteres",
  "tenant": "Minha Empresa",
  "advancedSettings": {
    "alwaysOnline": false, "rejectCall": true, "msgRejectCall": "Não atendemos ligações.",
    "readMessages": false, "ignoreGroups": true, "ignoreStatus": true
  }
}
```

`name` é obrigatório (até 100 caracteres, pode repetir entre conexões); `token` é
obrigatório e único. Resposta: o [objeto instância](#objeto-instância-formato-evolution-go).

#### Objeto instância (formato Evolution Go)

```json
{
  "id": "9ce35207-...", "name": "Comercial", "token": "<chave>",
  "webhook": "https://meu-sistema.exemplo/webhook", "rabbitmqEnable": "enabled",
  "websocketEnable": "", "natsEnable": "",
  "jid": "5511999998888:51@s.whatsapp.net",
  "qrcode": "data:image/png;base64,...|<texto do QR>",
  "connected": true, "expiration": 0, "disconnect_reason": "",
  "events": "MESSAGE,CONNECTION,QRCODE", "os_name": "Inova Conecta",
  "proxy": "", "client_name": "", "createdAt": "2026-12-14T09:00:00-03:00",
  "alwaysOnline": false, "rejectCall": false, "msgRejectCall": "",
  "readMessages": false, "ignoreGroups": false, "ignoreStatus": false,
  "tenant": "Minha Empresa", "status": "connected"
}
```

`tenant` e `status` são extras do Inova Conecta Go.

#### `POST /instance/connect`

```json
{
  "webhookUrl": "https://meu-sistema.exemplo/webhook",
  "subscribe": ["MESSAGE", "SEND_MESSAGE", "READ_RECEIPT", "CONNECTION", "QRCODE"],
  "rabbitmqEnable": "enabled",
  "phone": "",
  "history": { "from": "2026-11-01", "to": "2026-11-30", "groups": false }
}
```

- Campo ausente mantém o valor salvo; `rabbitmqEnable: "enabled"` liga o RabbitMQ.
- `phone` (opcional) pede código de pareamento em vez de QR.
- Com a conexão já aberta, só atualiza as configurações (não derruba).
- `history` (opcional, só do Inova Conecta Go): [importação de conversas](#importação-de-conversas-histórico)
  no **próximo pareamento**. Datas em `AAAA-MM-DD` (o dia inteiro), `AAAA-MM-DDTHH:MM`
  ou RFC3339; `to` vazio = até agora; `groups` inclui conversas de grupo. `null` (ou `{}`)
  cancela o pedido; ausente mantém. O pedido aparece no objeto da conexão
  (`GET /instances/{id}`) como `historyImport` e é apagado quando a importação termina.

Resposta: `{"jid": "...", "webhookUrl": "...", "eventString": "MESSAGE,...", "pairingCode": "..."}`.

#### `GET /instance/qr`

Resposta: `{"qrcode": "data:image/png;base64,...", "code": "<texto do QR>"}`.
Erros: `session already logged in`, `qr code not available yet`.

#### `GET /instance/status`

Resposta: `{"Connected": true, "LoggedIn": true, "Name": "Nome do perfil"}`.

#### `POST /instance/forcereconnect/{id}`

Corpo: `{"number": "5511999998888"}`. Procura a sessão guardada desse número (com ou
sem o 9º dígito) e reconecta.

#### Opções avançadas

Corpo e resposta: `alwaysOnline`, `rejectCall`, `msgRejectCall`, `readMessages`,
`ignoreGroups`, `ignoreStatus` (mesmo significado das [configurações](#configurações-settings);
`msgRejectCall` é o texto enviado a quem ligou quando a chamada é recusada).

### 6.2 Campos comuns dos envios

Todas as rotas `/send/*` aceitam:

| Campo | Tipo | Descrição |
|---|---|---|
| `number` | texto | Destino: número com DDI, ou JID (`@s.whatsapp.net`, `@g.us`, `@lid`). Obrigatório. |
| `formatJid` | bool | `true` aplica a [regra do país](#7-números-e-destinatários) ao número. |
| `id` | texto | ID próprio para a mensagem (opcional). |
| `delay` | número (ms) | Mostra "digitando..." antes de enviar (máx. 30 s). |
| `quoted` | objeto | Responder a uma mensagem: `{"messageId": "...", "participant": "<JID de quem enviou>", "text": "<texto da citada>", "fromMe": false}`. `text` (ou `message`, a mensagem completa no formato dos eventos) aparece como prévia e faz a citação abrir a original ao tocar; sem ele a citação sai vazia. Sem `participant`: `fromMe: true` usa o número da conexão; em conversa individual, o contato. |
| `mentionedJid` | lista | JIDs mencionados. |
| `mentionAll` | bool | Menciona todos do grupo. |
| `forwardingScore` | número | Marca como encaminhada. |

Resposta de todo envio:

```json
{
  "message": "success",
  "data": {
    "Info": { "ID": "3EB0B624E97D99B205EB8D", "Chat": "...", "Sender": "...",
              "IsFromMe": true, "IsGroup": false, "Timestamp": "...", "Type": "ExtendedTextMessage" },
    "Message": { ... mensagem enviada ... }
  }
}
```

`data.Info.ID` é o ID da mensagem (use em reação, edição, exclusão e no status).

### 6.3 Envio (`/send`)

| Método e caminho | Descrição |
|---|---|
| `POST /send/text` | Texto. |
| `POST /send/media` | Foto, vídeo, vídeo redondo, áudio (voz) ou documento — JSON ou multipart. |
| `POST /send/sticker` | Figurinha. |
| `POST /send/location` | Localização. |
| `POST /send/contact` | Cartão de contato. |
| `POST /send/poll` | Enquete. |
| `POST /send/link` | Texto com prévia de link. |
| `POST /send/button` | Botões (resposta, link, copiar, ligar, Pix). |
| `POST /send/carousel` | Carrossel de cards com foto/vídeo e botões. |
| `POST /send/story` | Story (Status do WhatsApp): texto, foto, vídeo ou áudio. |
| `POST /send/list` | **Não suportada** (responde `501`; veja [limites](#10-limites-e-comportamentos)). |

#### `POST /send/text`

```json
{ "number": "5511999998888", "text": "Olá! *negrito* _itálico_", "formatJid": true }
```

#### `POST /send/media` (JSON)

```json
{
  "number": "5511999998888",
  "type": "image",
  "url": "https://exemplo.com/foto.jpg",
  "caption": "Legenda",
  "filename": "foto.jpg",
  "mimetype": "image/jpeg"
}
```

- `type`: `image`, `video`, `ptv` (vídeo redondo), `audio` (vai sempre como mensagem
  de voz) ou `document`.
- `url`: endereço http(s), data URI (`data:image/png;base64,...`) **ou base64 puro**.
- `caption`: legenda (foto, vídeo e documento).
- `filename` (ou `fileName`): nome do documento.
- `mimetype` (ou `mimeType`): tipo informado; no documento, vale mais que a extensão.

#### `POST /send/media` (multipart)

Campos do formulário: `file` (o arquivo), `number`, `type`, e opcionalmente
`caption`, `filename`, `mimetype`, `formatJid` (`"true"`/`"false"`), `id`, `delay`,
`mentionAll`, `mentionedJid` (vários ou separados por vírgula) e `quoted` (JSON
`{"messageId":"...","participant":"..."}`, ou os campos `quoted.messageId` e
`quoted.participant`).

```bash
curl -X POST http://localhost:8095/send/media -H "apikey: $TOKEN_DA_CONEXAO" \
  -F number=5511999998888 -F type=document -F caption="Seu boleto" \
  -F file=@boleto.pdf
```

#### `POST /send/sticker`

```json
{ "number": "5511999998888", "sticker": "https://exemplo.com/figurinha.png" }
```

`sticker` aceita URL, data URI ou base64. WebP vai como veio; PNG/JPG viram WebP
512×512; **GIF vira figurinha animada** (até 6 s). Sem ffmpeg, só WebP.

#### `POST /send/location`

```json
{ "number": "5511999998888", "latitude": -23.5505, "longitude": -46.6333,
  "name": "Praça da Sé", "address": "São Paulo - SP" }
```

#### `POST /send/contact`

```json
{ "number": "5511999998888",
  "vcard": { "fullName": "Maria Silva", "organization": "Loja Exemplo", "phone": "5511988887777" } }
```

O cartão sai com o botão "Conversar" quando o telefone tem conta.

#### `POST /send/poll`

```json
{ "number": "5511999998888", "question": "Qual horário prefere?",
  "options": ["Manhã", "Tarde", "Noite"], "maxAnswer": 1 }
```

De 2 a 12 opções diferentes. `maxAnswer`: `1` = uma resposta; `0` = várias.

#### `POST /send/link`

```json
{ "number": "5511999998888", "text": "Veja nosso site: https://exemplo.com",
  "title": "", "description": "", "imgUrl": "" }
```

Título, descrição e imagem são lidos da página (Open Graph) quando não vierem no
corpo. Se a página não responder, a mensagem sai sem prévia. `url` pode vir à parte:
se não estiver no texto, é acrescentada ao fim.

#### `POST /send/button`

```json
{
  "number": "5511999998888",
  "title": "Confirma o pedido?",
  "description": "Pedido #123 — R$ 89,90",
  "footer": "Loja Exemplo",
  "imageUrl": "",
  "buttons": [
    { "type": "reply", "id": "sim", "displayText": "Sim" },
    { "type": "reply", "id": "nao", "displayText": "Não" }
  ]
}
```

| `type` | Campos | Efeito |
|---|---|---|
| `reply` | `displayText`, `id` | Botão de resposta (até 3). |
| `url` | `displayText`, `url` | Abre o link. |
| `copy` | `displayText`, `copyCode` | Copia o código. |
| `call` | `displayText`, `phoneNumber` | Liga para o número. |
| `pix` | `name`, `key`, `keyType` (`phone`, `email`, `cpf`, `cnpj`, `random`), `currency` | Pix com chave (sozinho na mensagem). |

Regras: até 3 botões `reply`; `reply` não se mistura com `url`/`copy`/`call`;
`pix` vai sozinho. `imageUrl` ou `videoUrl` põem uma mídia no topo.
O título vai em negrito antes da descrição.

#### `POST /send/carousel`

```json
{
  "number": "5511999998888",
  "body": "Confira as ofertas",
  "footer": "Loja Exemplo",
  "cards": [
    {
      "header": { "title": "Tênis", "subtitle": "R$ 199", "imageUrl": "https://exemplo.com/tenis.jpg" },
      "body": { "text": "Tamanhos 34 a 44" },
      "footer": "Frete grátis",
      "buttons": [ { "type": "REPLY", "displayText": "Quero este", "id": "tenis" } ]
    }
  ]
}
```

De 1 a 10 cards. Botões do card: `REPLY` (`id` = resposta), `URL` (`id` = endereço),
`CALL` (`id` = telefone), `COPY` (`copyCode`). Pix não é aceito no carrossel.

#### `POST /send/story`

Posta no **Status** (stories) da conta. Não tem `number`: um pedido por story.

```json
{ "type": "text", "text": "Novidades hoje!", "backgroundColor": "#6D28D9", "textColor": "#FFFFFF", "font": "bold" }
{ "type": "image", "url": "https://exemplo.com/foto.jpg", "caption": "Só esta semana" }
```

| Campo | Uso |
|---|---|
| `type` | `text`, `image`, `video` (mp4) ou `audio` (sempre como voz). |
| `text` | Story de texto, até 700 letras. |
| `url` | Arquivo: endereço http(s), data URI ou base64. No multipart, vai no campo `file`. |
| `caption` | Legenda da foto ou do vídeo. |
| `backgroundColor` | `#RRGGBB`, para texto e áudio. Padrão `#075E54`. |
| `textColor` | `#RRGGBB`, para texto. Padrão branco. |
| `font` | Para texto: `system` (padrão), `bold`, `script`, `breeze`, `calistoga`, `exo` ou `typewriter`. |

- A resposta é a de qualquer envio, mais `recipients`: para quantos contatos o story foi endereçado. São os contatos
  **salvos na agenda do celular**, conforme a privacidade do Status escolhida nele. Não é o número de visualizações, e
  menos gente pode receber: em geral, só quem também tem o seu número salvo.
- **Apagar:** `POST /message/delete` com `{"chat": "status@broadcast", "messageId": "<data.Info.ID>"}`.
- Os recibos chegam no evento `Receipt` com `Chat` = `status@broadcast`, quem viu em `identity.sender` e os IDs dos
  stories em `MessageIDs`: `state` é `Read` na visualização e `Delivered` na entrega. Com `ignoreStatus` ligado, só as
  visualizações saem. Quem desliga a confirmação de leitura não aparece.
- **Stories postados pelo celular:** assine `STORY` para receber o evento `Story`, com o mesmo `data` de `Message` e
  `Chat` = `status@broadcast`. Apagar um pelo celular também manda `Story`, com `protocolMessage` do tipo `REVOKE` e o ID do
  story apagado em `key.ID`. Funciona com `ignoreStatus` ligado, nunca traz os stories dos contatos e não repete o que foi
  postado por `/send/story`. Stories de antes da conexão não são importados.
- O story some em 24 horas. Prefira vídeos curtos e evite postar muitos seguidos.

#### Respostas do cliente aos botões

Quando o cliente toca num botão, chega um evento `Message`:

- botão de resposta: `buttonsResponseMessage` (com `selectedButtonID`) e o texto
  escolhido também em `conversation`;
- botão do carrossel: `templateButtonReplyMessage` (`selectedID`, `selectedDisplayText`);
- além disso, um evento `ButtonClick` com `buttonId`, `buttonText` e o ID da mensagem.

### 6.4 Mensagens (`/message`)

| Método e caminho | Corpo | Resposta (`data`) |
|---|---|---|
| `POST /message/react` | `number`, `id` (mensagem), `reaction` (emoji; vazio remove), `fromMe`, `participant` (grupo) | igual a um envio |
| `POST /message/edit` | `chat`, `messageId`, `message` (texto novo) | `{"messageId", "timestamp"}` |
| `POST /message/delete` | `chat`, `messageId` | `{"messageId", "timestamp"}` (apaga para todos) |
| `POST /message/markread` | `number` (conversa), `id` (lista de IDs) | `{"timestamp"}` |
| `POST /message/presence` | `number`, `state` (`composing`, `recording`, `paused`), `isAudio` | `{"timestamp"}` |
| `POST /message/status` | `id` | `{"result": {"message_id", "status", "timestamp", "source"}}` |

A edição sai como `ExtendedTextMessage`, o mesmo tipo do `/send/text` (com outro tipo o WhatsApp ignora a edição sem avisar). Em conversas com **mensagens temporárias**, todo envio sai com o tempo da conversa (aprendido das mensagens recebidas; em grupo, o do grupo).

`/message/status` só conhece mensagens enviadas pela API (guardadas 30 dias):
`status` vai de `Sent` a `Delivered` e `Read` conforme os recibos chegam.

### 6.5 Usuário (`/user`)

| Método e caminho | Corpo | Resposta (`data`) |
|---|---|---|
| `POST /user/check` | `number` (lista), `formatJid` | `{"Users": [{"Query", "IsInWhatsapp", "JID", "RemoteJID", "LID", "PhoneNumber", "VerifiedName"}]}` |
| `POST /user/avatar` | `number`, `preview` | `{"url", "id", "type", "direct_path"}` |
| `GET /user/contacts` | — | lista de `{"Jid", "Found", "FirstName", "FullName", "PushName", "BusinessName"}` |
| `POST /user/profileName` | `name` | `{"success": true}` — **muda o nome do perfil da conta** |
| `POST /user/profilePicture` | `image` (URL, data URI ou base64; até 10 MB) | `{"success": true}` — **muda a foto do perfil da conta** |

Em `/user/check`, quando o servidor responde só com o LID, `JID` e `RemoteJID` vêm
com o LID, e `LID` e `PhoneNumber` trazem o par (quando conhecido).

---

## 7. Números e destinatários

- Use o número com DDI, só dígitos: `5511999998888`.
- Também aceita JID: `...@s.whatsapp.net` (número), `...@g.us` (grupo), `...@lid`
  (identificador oculto do WhatsApp).
- Com `CHECK_USER_EXISTS=true`, antes do envio o serviço pergunta ao WhatsApp se o
  número tem conta, primeiro como veio e depois com a regra do país, e usa o número
  que ele devolver:
  - **Brasil:** tira o 9º dígito de celulares de DDD 31 em diante quando a conta é
    antiga (sem o 9);
  - **México:** tira o "1" de celular depois do 52;
  - **Argentina:** tira o "9" depois do 54.
- O resultado fica 30 min em memória (5 min quando não tem conta).

---

## 8. Eventos (RabbitMQ e webhook)

### Entrega

- **RabbitMQ** (`rabbitmq: true` e `AMQP_URL` configurada): uma fila por conexão e
  evento, criada sozinha (tipo *quorum*, durável).
  - `QUEUE_NAMING=classic`: `<id-da-conexão>.<evento em minúsculas>`,
    ex.: `9ce35207-....message`, `9ce35207-....receipt`.
  - `QUEUE_NAMING=descriptive` (padrão): `<empresa>.<conexão>.<id>.<evento>` (sem
    acento, minúsculas, hífens). Sem empresa (`tenant` vazio): `sem-empresa`.
  - **Filas principais já nascem com a conexão** (ao conectar, ao reconectar na
    subida e ao mudar a configuração), antes do primeiro evento: `message`,
    `sendmessage`, `receipt`, `connected`, `disconnected`, `loggedout`,
    `pairsuccess`, `qrcode`, `qrtimeout` e `picture` (só as dos eventos assinados).
    Assim quem consome acha todas de uma vez, no primeiro evento. As dos outros
    eventos (mais raros) nascem no primeiro uso.
  - **Apagar a conexão apaga as filas dela** (veja `DELETE /instances/{id}`).
- **Webhook** (`webhookUrl`): `POST` com `Content-Type: application/json` e
  `User-Agent: inova-conecta-go`, tempo limite de 8 s. Responda `2xx`; outra resposta
  conta como falha. Redirecionamentos não são seguidos. Com a proteção de endereços internos ligada, webhook em endereço interno (mesma
  máquina ou rede privada) só funciona se estiver liberado na aba **Segurança** (ou em `OUTBOUND_ALLOW_NETWORKS`)
  (veja [Endereços internos bloqueados](#proteção-de-endereços-internos-ssrf)).
- **Sem perda:** se o destino estiver fora, o evento vai para a fila de saída no
  PostgreSQL e é reenviado **na mesma ordem**, destino por destino, com espera
  crescente. É descartado só depois de 7 dias (RabbitMQ) ou 24 h (webhook).

- **Destinos independentes:** RabbitMQ e webhook podem ficar ligados juntos ou sozinhos. Cada conexão tem o seu
  entregador de webhook, um evento por vez e na ordem: webhook lento não atrasa o RabbitMQ nem as outras conexões.
  Depois de reiniciar o serviço ou de uma resposta perdida, o mesmo evento pode chegar duas vezes; responda rápido e ignore repetidos.

### Envelope

Todo evento tem o mesmo envelope:

```json
{
  "event": "Message",
  "instanceId": "9ce35207-e415-4518-8783-4533f25568d8",
  "instanceName": "Comercial",
  "tenant": "Minha Empresa",
  "instanceToken": "<chave da conexão, para o receptor conferir a origem>",
  "state": "",
  "data": { ... }
}
```

### Assinaturas

O campo `events`/`subscribe` da conexão escolhe o que é publicado:

| Assinatura | Eventos |
|---|---|
| `MESSAGE` | `Message` (recebidas e enviadas pelo celular), `ButtonClick` |
| `SEND_MESSAGE` | `SendMessage` (enviadas pela API) |
| `READ_RECEIPT` | `Receipt` (entregue, lida) |
| `CONNECTION` | `Connected`, `Disconnected`, `LoggedOut`, `ConnectFailure`, `TemporaryBan`, `PairSuccess`, `OfflineSyncCompleted`, `KeepAliveTimeout`, `KeepAliveRestored` |
| `QRCODE` | `QRCode`, `QRTimeout`, `QRSuccess` |
| `PICTURE` | `Picture` (troca de foto de perfil/grupo) |
| `CONTACT` | `Contact`, `PushName` |
| `PRESENCE` | `Presence` (online/offline) |
| `CHAT_PRESENCE` | `ChatPresence` ("digitando..."), `Archive` |
| `CALL` | `CallOffer`, `CallAccept`, `CallTerminate`, `CallOfferNotice`, `CallRelayLatency` |
| `GROUP` | `GroupInfo`, `JoinedGroup` |
| `LABEL` | `LabelEdit`, `LabelAssociationChat`, `LabelAssociationMessage` |
| `NEWSLETTER` | `NewsletterJoin`, `NewsletterLeave` |
| `BUTTON_CLICK` | `ButtonClick` |
| `STORY` | `Story` (story postado ou apagado pelo celular) |
| `VIEW_ONCE` | `ViewOnce` (aviso de mensagem de visualização única, sem o conteúdo) |
| `ALL` | todos |

### `Message` (mensagem recebida)

`data` traz `Info` (ID, conversa, remetente, data, se é grupo...), `Message` (o
conteúdo, no formato do protocolo do WhatsApp: `conversation`, `extendedTextMessage`,
`imageMessage`, `audioMessage`...) e `identity`:

```json
"identity": {
  "chat":   { "lid": "10000000000001@lid", "phone": "5511999998888@s.whatsapp.net" },
  "sender": { "lid": "10000000000001@lid", "phone": "5511999998888@s.whatsapp.net" }
}
```

- `identity` traz **sempre o LID e o número** quando o serviço conhece o par; o que
  não for conhecido vem vazio.
- Em grupo, também vêm `groupData` (nome do grupo) e, quando a mensagem é resposta,
  `quoted`.
- Mídias **não** vêm baixadas: `url`, `directPath` e `mediaKey` na mensagem permitem
  baixar e decifrar. Miniaturas são retiradas para deixar o evento leve.
- Edição chega como `protocolMessage` do tipo `MESSAGE_EDIT` com o conteúdo novo em
  `editedMessage`; exclusão como `protocolMessage` do tipo `REVOKE`.

### `ViewOnce` (visualização única)

O WhatsApp não entrega o conteúdo das mensagens de visualização única aos aparelhos conectados, só um aviso de que chegou
uma. Assine `VIEW_ONCE` para receber esse aviso no evento `ViewOnce`: `data` traz `Info` (ID, conversa, remetente, data),
`identity` e, em grupo, `groupData`, no mesmo formato de `Message`. Não há o campo `Message`, nem como saber se era foto,
vídeo ou áudio: ela só abre no celular. Uma enviada pelo próprio celular da conta pode chegar com `IsFromMe: true`. Se o
conteúdo vier, ele chega como `Message` comum, e não como `ViewOnce`.

### `Receipt` (recibo)

`data` traz `MessageIDs`, `Chat`, `Sender`, `Timestamp` e `Type`. O envelope já traz o `state` pronto: `Delivered`
(entregue), `Read` (lida) ou `ReadSelf` (lida em outro aparelho da mesma conta). Outros recibos, como "áudio ouvido", não são publicados.

### `QRCode`

`data` traz o QR em imagem (data URI) e em texto, o número do QR (`count`) e o
limite (`maxCount`). Depois do último sem leitura vem `QRTimeout`.

### Importação de conversas (histórico)

O WhatsApp só manda o histórico no **pareamento** (ler o QR ou digitar o código), e
quanto tempo para trás vem **é o celular que decide**; a conexão só pede um limite
em dias. Com o pedido gravado (`history` em `POST /instance/connect`):

1. no pareamento, o serviço pede ao celular o histórico completo dos dias do período
   (só no pacote de pareamento desta conexão);
2. a cada pacote do histórico, filtra as mensagens do período (sem status, sem canais,
   sem o chat de avisos do WhatsApp `0@s.whatsapp.net` e sem robôs `@bot`, grupos só se pedido) e manda em lotes de até 50, da mais antiga para a mais nova;
3. no fim apaga o pedido (a importação vale para um pareamento).

O antigo evento `HISTORY_SYNC` (pacote bruto do histórico) foi retirado: a assinatura é aceita e ignorada.

**Só pelo webhook, nunca pelo RabbitMQ**, e independente dos eventos assinados (precisa
da `webhookUrl` na conexão). Eventos:

| Evento | `data` |
|---|---|
| `HistoryImport` | `{"status": "started", "from", "to", "groups"}` no pareamento; `{"status": "done", "messages", "chunks"}` no fim; `{"status": "cancelled", ...}` se cancelada |
| `HistoryContacts` | `{"items": [{"phone", "lid", "name"}]}`, lotes de até 500: nome que o celular tem para cada conversa importada (agenda, depois o nome do perfil, depois o comercial; sem nome fica de fora). Sai logo depois do `done` e de novo 2 min depois (os nomes da agenda chegam depois das mensagens). `phone`/`lid` podem vir vazios |
| `HistoryMessages` | `{"items": [...], "syncType", "chunkOrder", "progress"}`: cada item tem **o mesmo formato do `data` do evento `Message`** (com `Info`, `Message` e `identity`) |

O fim sai quando chega o histórico completo (100%) ou depois de 5 min sem pacote novo
(também quando o celular não manda nada do período: `messages: 0`). Mídias antigas
podem não baixar mais (os links expiram). Métrica: `inova_conecta_history_messages_total`.

#### Cancelar a importação

`DELETE /instance/history` (chave da conexão), sem corpo. Apaga o pedido e, se a
importação estiver rodando, para de mandar lotes (inclusive no meio de um pacote) e
avisa o webhook com `HistoryImport` `{"status": "cancelled", "messages", "chunks"}`.
Os lotes já mandados não voltam: quem recebe decide o que fazer com eles.

```json
{ "data": { "cancelled": true, "wasRunning": true }, "message": "success" }
```

`wasRunning: false`: não havia importação rodando (só o pedido, se houvesse, foi apagado).

### `InstanceUpdated` (configuração da conexão alterada)

Para quem guarda uma cópia da configuração ficar sempre em dia (ex.: mudança feita direto no
painel). Sai **só pelo webhook**, sem precisar assinar, toda vez que uma destas rotas grava uma
mudança **de fato** (sem mudança, nada sai):

| Rota | `source` |
|---|---|
| `PUT /instances/{id}/name`, `PUT /instances/{id}/settings`, `PUT /instances/{id}/proxy`, `POST /instances/{id}/token` (painel, MCP, chave global) | `inova` |
| `POST /instance/connect`, `PUT /instance/{id}/advanced-settings` (formato Evolution Go) | `evolution` |

```json
{
  "event": "InstanceUpdated",
  "instanceId": "9ce35207-...", "instanceName": "comercial", "tenant": "Minha Empresa",
  "instanceToken": "chave-da-conexao",
  "data": {
    "source": "inova",
    "changed": ["events", "alwaysOnline"],
    "name": "comercial", "tenant": "Minha Empresa",
    "settings": { "webhookUrl": "...", "events": ["MESSAGE", "QRCODE"], "rabbitmq": true,
                  "alwaysOnline": true, "rejectCall": true, "msgRejectCall": "...",
                  "readMessages": false, "ignoreGroups": false, "ignoreStatus": true },
    "proxy": { "protocol": "http", "host": "10.0.0.1", "port": "3128", "username": "", "hasPassword": false }
  }
}
```

- `changed`: nomes dos campos que mudaram (`name`, `tenant`, `webhookUrl`, `events`, `rabbitmq`,
  `alwaysOnline`, `rejectCall`, `msgRejectCall`, `readMessages`, `ignoreGroups`, `ignoreStatus`,
  `proxy`, `token`); `settings` e `proxy` já com os valores novos (a senha do proxy nunca vai).
- **Troca de chave** (`changed` com `token`): o aviso vai assinado com a chave **antiga** (a que
  quem recebe conhece) e traz a nova em `data.token`.
- Webhook trocado: o aviso vai para o **novo**; webhook apagado: vai para o **antigo** (avisa que
  deixou de receber).

### Saúde do número

Uma estimativa de quanto o comportamento do número parece arriscado, feita a cada 5 minutos e comparada com o normal **daquele número**.
Só mostra e avisa: nunca segura nem muda uma mensagem. `GET /instances/{id}/health` devolve `level` (`learning`, `green`,
`yellow` ou `red`), os motivos com o que fazer (`signals`), as contagens (`numbers`) e os últimos 30 dias (`days`).
`GET /instances` traz a mesma cor no campo `health`.

```json
{
  "level": "yellow", "since": "2026-12-22T10:00:00-03:00", "checkedAt": "2026-12-22T10:05:00-03:00", "newConnection": false,
  "signals": [{ "id": "undelivered", "level": "yellow", "value": 0.38, "normal": 0.09, "text": "...", "hint": "..." }],
  "numbers": { "sent": 100, "undelivered": 38, "normalUndelivered": 0.09, "newContacts": 12, "normalNewContacts": 10,
    "called": 60, "replied": 21, "sameText": 4, "perMinute": 2 },
  "days": [{ "day": "2026-12-22", "sent": 100, "undelivered": 38, "newContacts": 12, "replied": 5 }]
}
```

`text` e `hint` vêm no idioma do `Accept-Language`. Enquanto aprende, `learningUntil` diz até quando. `level` vem vazio quando a
conexão ainda não tem número.

| Sinal | Amarelo | Vermelho |
|---|---|---|
| `undelivered`: sem entrega em 6 h (mínimo de 30 mensagens) | mais de 25% e o dobro do normal | mais de 50% e o dobro do normal |
| `new_contacts`: contatos novos chamados em 24 h | 30 e 3x o normal | 100 e 5x o normal |
| `replies`: contatos novos que respondem em 48 h (mínimo de 30) | menos de 10% | – |
| `same_text`: pessoas que receberam o mesmo conteúdo em 1 h | 50 | 200 |
| `speed`: pessoas por minuto, 5 minutos seguidos | 20 | – |
| `banned`: bloqueio temporário | – | por 3 dias |

- Três amarelos viram vermelho. São limites nossos, para começar: o WhatsApp não divulga os dele.
- Nos primeiros **7 dias** o nível é `learning` e só `banned` e `same_text` contam. Conexão com menos de **14 dias** usa metade dos limites de quantidade.
- `same_text` e `speed` ignoram quem escreveu nas últimas 24 horas: saudação e atendimento não contam. Ficam valendo por 24 horas.
- A cor piora na hora e só melhora depois de 1 hora. Fora do ar, ela é mantida por até 24 horas.
- Conta o que sai pela API para pessoas. Grupos, stories, edições, reações e o que é digitado no celular ficam de fora.
- Quem está na agenda do celular não é contato novo. Parear outro número começa do zero.
- Fica guardado: contagens por dia (90 dias) e um código embaralhado de cada contato (180 dias sem conversa). Nunca o texto.
- É uma estimativa: ninguém informa quem bloqueou ou denunciou o número, e verde não garante que não haverá bloqueio.

### Alertas

Aviso por **Telegram**, **e-mail** (SMTP) e/ou **webhook**, configurado no painel (aba Alertas) ou pela API:

| Quando | Aviso |
|---|---|
| Uma conexão está fora do ar e não volta | depois de `waitMinutes` (padrão 5) |
| Saiu do aparelho, bloqueio temporário, mesma sessão aberta em outro lugar | na hora |
| Voltou depois de um aviso | na hora, com o tempo que ficou fora (`recovered`) |
| Um backup falhou ou não chegou ao S3 | na hora (`backups`) |
| A [saúde](#saúde-do-número) de um número ficou amarela ou vermelha, ou voltou ao normal | na próxima conta, a cada 5 minutos (`health`) |

- Desconectar pelo painel ou pela API, esperar o QR, reiniciar o serviço por menos tempo que a espera e a mudança de servidor não avisam.
- Várias quedas juntas viram uma mensagem só. O mesmo problema é avisado uma vez.
- Aviso que não conseguiu sair (ex.: a internet do próprio servidor caiu) espera no banco e é tentado de novo por 24 horas.
- Todas as conexões avisam, inclusive as novas; `muted` lista as exceções.
- Se o servidor inteiro cair, ele não consegue avisar: use um monitor externo em `GET /health`.
- O token do bot e a senha do e-mail ficam criptografados no banco e nunca voltam.

Corpo do `PUT /server/alerts` (mande sempre a configuração inteira):

```json
{
  "serverName": "VPS 1", "waitMinutes": 5, "recovered": true, "backups": true, "health": true,
  "lang": "pt-BR", "muted": [],
  "telegram": { "enabled": true, "chatId": "-1001234567890" }, "telegramToken": "<token-do-bot>",
  "webhook": { "enabled": false, "url": "" },
  "email": { "enabled": false, "host": "smtp.example.com", "port": 465, "security": "tls",
    "user": "alerts@example.com", "from": "alerts@example.com", "to": ["team@example.com"] }, "emailPassword": ""
}
```

`waitMinutes` vai de 1 a 1440, `lang` (`pt-BR` ou `en`) é o idioma das mensagens, `muted` recebe IDs de conexões e `security` é
`tls`, `starttls` ou `none`. `telegramToken` e `emailPassword` vazios mantêm os salvos; o `GET` só diz se existem
(`hasToken`, `hasPassword`). O `POST /server/alerts/test` recebe o mesmo corpo mais `"channel": "telegram"`, `"email"` ou `"webhook"`.

O webhook recebe um POST em JSON. `text` e `content` levam a mensagem pronta, então o endereço de um webhook do Slack ou do Discord funciona direto:

```json
{
  "event": "alert", "type": "connections", "server": "VPS 1", "at": "2026-12-22T10:05:00-03:00",
  "subject": "[VPS 1] Conexão com problema: comercial", "text": "...", "content": "...",
  "items": [{ "kind": "down", "instanceId": "9ce35207-...", "instanceName": "comercial", "tenant": "Minha Empresa",
    "number": "5511999998888", "reason": "", "since": "2026-12-22T10:00:00-03:00", "offlineSeconds": 300 }]
}
```

`type`: `connections`, `health`, `backup` ou `test`. `kind`: `down`, `logged_out`, `banned`, `replaced`, `recovered`, `backup_error`, `health_yellow`, `health_red` ou `health_green`.

### Backups

Cópia do banco inteiro (conexões, chaves das sessões, configurações), feita sem parar as conexões. O arquivo `.icb` é comprimido e
**criptografado com a `TOKEN_ENCRYPTION_KEY`**: sem essa chave, ninguém abre. Como usar, restaurar e trocar de servidor sem ler os QR
de novo: [guia de produção](producao.md#backup-e-restauração).

- Automático todo dia às 03:00 (fuso em `TZ`), guardando 7 diários e 4 semanais. Os manuais ficam até alguém apagar.
- Guardado em `BACKUP_DIR` e, se quiser, em qualquer armazenamento compatível com S3.
- Para restaurar, use a mesma versão do Inova Conecta Go que fez o backup.
- **Nunca abra as mesmas conexões em dois servidores.** Por isso a cópia feita com `move: true` para as conexões no antigo.

Corpo do `PUT /server/backups/settings` (`daily` de 1 a 60, `weekly` de 0 a 52; `s3SecretKey` vazio mantém o salvo):

```json
{ "enabled": true, "time": "03:00", "daily": 7, "weekly": 4,
  "s3": { "enabled": true, "endpoint": "https://s3.example.com", "region": "", "bucket": "backups", "folder": "conecta", "accessKey": "<access-key>" },
  "s3SecretKey": "<secret-key>" }
```

Restaurar são duas chamadas: `POST /server/backups/restore` confere o arquivo e mostra o que tem nele, e
`POST /server/backups/restore/confirm` restaura. Para um backup de outro servidor, mande a `TOKEN_ENCRYPTION_KEY` dele no
cabeçalho `X-Backup-Key` da primeira (`422` = chave faltando ou errada, `409` = feito por outra versão).

```bash
curl -X POST http://localhost:8095/server/backups/restore -H "apikey: $GLOBAL_API_KEY" \
  -H "Content-Type: application/octet-stream" --data-binary @auto-20261222-030000.icb
curl -X POST http://localhost:8095/server/backups/restore/confirm -H "apikey: $GLOBAL_API_KEY"
```

### Limite de tentativas

Toda chave errada (resposta `401` a um pedido que mandou chave) conta contra o IP do cliente: API própria, API
compatível, MCP e `/metrics`. Quando um IP chega a **`maxFailures` chaves erradas em 1 minuto** (padrão **10**),
ele fica **bloqueado por `blockSeconds`** (padrão **15 minutos**): toda chamada responde `429` com o cabeçalho
`Retry-After`, mesmo com a chave certa. Pedido sem chave não conta.

- **Configurar** no painel (aba **Segurança**) ou com `PUT /server/security`: o número de tentativas (0 desliga
  o bloqueio) e o tempo de bloqueio (atalhos de 2 min, 10 min, 15 min e 1 hora, ou qualquer valor de 1 minuto a 7
  dias). Fica no banco e vale na hora.
- **Desbloquear** um IP na aba **Segurança** ou com `DELETE /server/security/blocked/{ip}` (ex.: o próprio sistema
  estava com a chave antiga e foi bloqueado). Os bloqueios ficam em memória: reiniciar também limpa.
- **Nunca bloquear** IPs de confiança (ex.: o servidor do sistema que usa a API): `allowIPs`, na mesma tela. O
  painel mostra o seu IP como o servidor vê, com um botão para liberar.
- O `/health` e os arquivos do painel continuam abrindo para um IP bloqueado; as chamadas à API dele ficam
  bloqueadas. Se o seu próprio navegador for bloqueado, desbloqueie por outro IP ou espere o tempo passar.
- **Atrás de um proxy** (HAProxy, Nginx, Caddy), configure `TRUSTED_PROXIES` com o IP dele. Senão todos os clientes
  aparecem com o IP do proxy e um bloqueio pegaria todo mundo. Os cabeçalhos `X-Forwarded-For` / `X-Real-IP` só
  valem quando a conexão vem desses proxies.

### Proteção de endereços internos (SSRF)

Alguns recursos fazem o **servidor** buscar um endereço que vem pela API: mídia por URL (`/send/media`,
figurinha, imagens de botões e carrossel), prévia de link, foto de perfil e **webhook** (inclusive o
**Testar webhook** e o item do diagnóstico). Com a proteção **ligada**, nenhum deles chega à **rede
interna**: quem tem uma chave não consegue usar o servidor para ler serviços internos (ex.: o endereço de
metadados da nuvem `169.254.169.254` ou a porta de administração do RabbitMQ) e mandar o conteúdo como
mensagem.

- **Desligada por padrão:** uma instalação nova vem com a proteção **desligada**, para tudo funcionar de
  primeira (inclusive webhook na mesma máquina ou na rede privada). **Em produção, ligue**: painel, aba
  **Segurança** > **Endereços internos (SSRF)** > **Ligar a proteção**, ou `PUT /server/security` com
  `outboundEnabled: true`. `OUTBOUND_PROTECTION=true` já sobe ligada (valor inicial, enquanto nada foi
  salvo no painel).
- **Bloqueados quando ligada:** loopback (`127.0.0.0/8`, `::1`), redes privadas (`10/8`, `172.16/12`,
  `192.168/16`, `fc00::/7`), link-local (`169.254/16`, `fe80::/10`), CGNAT (`100.64/10`), multicast,
  faixas reservadas e de documentação, e NAT64.
- **Como:** a conferência é feita no IP **já resolvido pelo DNS**, logo antes de cada conexão. Por isso
  vale também para **cada redirecionamento** (cada um abre uma conexão nova) e para DNS que troca de IP
  entre a consulta e a conexão. Variáveis `HTTP_PROXY` são ignoradas nessas buscas.
- **Liberar um destino de confiança:** antes de ligar, libere o que precisa continuar alcançável, ex.: o
  sistema que recebe o webhook na rede interna: painel (aba **Segurança** > **Endereços internos**) ou
  `PUT /server/security` (`outboundAllow`). Vale **na hora, sem reiniciar**, e fica no banco.
  `OUTBOUND_ALLOW_NETWORKS` só dá o valor inicial (enquanto nada foi salvo no painel); valor inválido nela
  impede o serviço de subir, com a mensagem dizendo qual item está errado. Libere só o necessário.
- **Quando algo é bloqueado:** o envio de mídia falha com `endereço interno bloqueado`, o evento do
  webhook espera na fila de saída (o diagnóstico mostra **Endereço interno bloqueado** com o que fazer) e o
  **Testar webhook** devolve a mesma mensagem.

### Limite das filas do RabbitMQ

Se quem consome uma fila parar (ex.: o sistema fora do ar), as mensagens se acumulam no RabbitMQ
até acabar a memória ou o disco. O limite impede isso: **cada fila guarda no máximo N mensagens** e,
passando disso, o RabbitMQ **descarta só as mais antigas** (a fila nunca é zerada).

- **Onde configurar:** painel, aba **Servidor** > *Limite das filas do RabbitMQ*, ou
  `PUT /server/settings` com `{"queueMaxLength": 15000}` (de 0 a 10.000.000; **0 tira o limite**).
  Fica gravado no banco; `QUEUE_MAX_LENGTH` só dá o valor inicial.
- **Como funciona:** uma **política** do RabbitMQ chamada `inova-conecta-limite-filas`
  (`pattern: ".*"`, `apply-to: queues`, `max-length: N`, `overflow: drop-head`, prioridade 0), gravada
  pela API de administração (porta 15672). Vale para **todas as filas do vhost**, inclusive as que já
  existem, e muda na hora, **sem recriar fila**. Política própria com prioridade maior vence a nossa.
  Se o RabbitMQ estiver fora do ar na subida, o serviço tenta gravar de novo a cada minuto; pelo
  `PUT`, se o RabbitMQ não aceitar, responde **502** e nada muda.
- **Alerta:** de minuto em minuto o serviço confere as filas. Fila com mensagens **igual ou acima do
  limite** está descartando as mais antigas: aparece em `GET /server/status` (`queueLimit.atLimit`),
  num aviso no Dashboard e na aba Servidor do painel, no log (`WARN`, uma vez a cada 10 min por fila)
  e nas métricas `inova_conecta_queue_max_length` e `inova_conecta_queues_at_limit`.

```json
"queueLimit": {
  "limit": 15000, "applied": true, "checkedAt": "2026-12-15T13:40:00-03:00",
  "atLimit": [{ "name": "empresa.comercial.9ce35207.message", "messages": 15000 }]
}
```

Fila no limite quase sempre quer dizer **consumidor parado ou lento**: confira quem consome antes de
aumentar o número.

---

## 9. Erros

| Código | Quando |
|---|---|
| `400` | Corpo inválido, campo obrigatório faltando, número inválido, tipo de mídia ou botão inválido. |
| `401` | Chave ausente ou sem acesso a essa rota/conexão. |
| `404` | Conexão não encontrada. |
| `409` | Chave já usada por outra conexão; conexão não conectada ou não esperando pareamento (API própria). |
| `413` | Mídia maior que `MEDIA_MAX_MB`. |
| `429` | Chaves erradas demais deste IP: ele está [bloqueado por um tempo](#limite-de-tentativas) (cabeçalho `Retry-After` com os segundos que faltam). |
| `500` | Falha no envio (API compatível: o texto real do erro da biblioteca de mensagens, ex.: `server returned error 479`), conexão sem sessão ativa (API compatível: `no active session found`) ou falha interna inesperada (mensagem genérica). |
| `501` | Recurso não suportado (`/send/list`). |
| `504` | Tempo esgotado. |

Corpo do erro, nas duas APIs: `{"error": "mensagem"}`. Falha interna inesperada responde `500` com mensagem
genérica (`erro interno`); o detalhe fica só no log do servidor. Exceção: falhas de **envio** de mensagem na
API compatível (`/send/*`, reação, apagar, editar) devolvem o texto real do erro, como a Evolution Go. Na API própria, a mensagem segue o
`Accept-Language` (veja [Idioma das respostas](#idioma-das-respostas)).

---

## 10. Limites e comportamentos

- **Mídia:** até `MEDIA_MAX_MB` (padrão 100 MB).
  - **Foto:** JPEG e PNG vão como vieram; WebP e GIF viram JPEG; vai com largura,
    altura e miniatura.
  - **Vídeo:** só MP4/MOV; com ffmpeg, vai com duração, tamanho e miniatura.
  - **Áudio:** sempre como mensagem de voz (ogg/opus) com duração e forma de onda;
    sem ffmpeg, só aceita ogg/opus.
  - **Documento:** o tipo vem do informado, depois da extensão, depois do conteúdo.
    Não tem miniatura da página do PDF.
- **Botões e carrossel:** saem no formato que o servidor do WhatsApp aceita hoje
  (fluxo nativo). Testados em iPhone: aparecem, e os toques voltam como eventos.
- **Lista (`/send/list`): não suportada.** Nenhum formato de lista aparece no
  iPhone: a lista nova é entregue mas não é mostrada, e a antiga é recusada pelo
  servidor. A rota responde `501`. Use até 3 botões ou um menu numerado em texto.
- **Voto de enquete:** decifrado automaticamente. O evento `Message` mantém o `pollUpdateMessage`
  original e ganha `data.pollVote` = `{ pollMessageId, pollName, selectedOptions[], selectedHashes[], known }`
  (`selectedOptions` vazio = a pessoa tirou o voto). Para traduzir o voto, as opções de cada enquete enviada
  ou recebida ficam guardadas por 30 dias; enquete mais antiga (ou criada antes da conexão existir) vem com
  `known: false` e só os hashes (SHA-256 do texto de cada opção).
- **Grupos:** envio para `...@g.us` funciona com as mesmas rotas; `mentionAll`
  menciona todos.
- **Canais (newsletter):** envio ainda não suportado.
- **Perfil:** `/user/profileName` e `/user/profilePicture` mudam o perfil real da
  conta conectada.

---

## 11. Painel web

Abra `http://<servidor>:8095/painel/` (a raiz `/` leva para lá). Navegação por abas no
topo (**Início**, **Conexões**, **Servidor**, **Segurança**, **Alertas**, **Backup**, **Logs**, **Explorar API**, **Referência**) e um **menu da conta**
(servidor, aparência clara/escura/sistema, idioma e sair).

**Idioma:** o painel está em **português do Brasil** e em **inglês**. A escolha fica na tela de
entrada e no menu da conta (bandeira antes do nome); a tela troca na hora. Fica guardada no
navegador; na primeira visita vale o idioma do navegador. O painel manda `Accept-Language` para a
API, então o diagnóstico e as mensagens de erro também vêm nesse idioma.

### Tela de boas-vindas, e-mail de contato e sinal de vida

**Tela de boas-vindas (e-mail opcional).** Na primeira vez que o painel é aberto numa instalação, aparece a
tela **Boas-vindas!** com um campo de e-mail opcional ("Usamos só para te mandar novidades do projeto") e o botão
**Pular**. Depois vai para a tela de entrada e não aparece mais naquela instalação.

- O que a instalação guarda (tabela `ic_settings`, chave `contact_email`): uma de três situações:
  `pending` (ninguém respondeu ainda), `skipped` (pulou) ou `saved` (com o e-mail).
- **Pulou:** daí em diante o painel vai direto para a tela de entrada. Depois de entrar, uma caixinha no rodapé
  (**Novidades? Insira seu e-mail**) ainda oferece o campo, sem janela que salta na tela. Digitou, salva na hora e
  substitui o "pulou".
- **Salvo:** nada mais pede e-mail naquela instalação. Instalação nova (outro banco) começa do zero.
- As rotas abertas (`/setup/email`) só dizem a situação, nunca o e-mail, e só aceitam resposta **uma vez**.
  Depois disso, só a chave global muda (`PUT /server/email`, e só enquanto não há e-mail salvo).

**Sinal de vida.** O serviço manda um sinal anônimo em segundo plano para o servidor de
licenças do projeto (`https://telemetria.inovaweb.com.br/heartbeat.php`):
o primeiro **30 segundos** depois de subir, depois **de hora em hora**. Nunca trava nada; falha vai só para o
log (`falha no sinal de vida`) e tenta de novo no próximo. É sempre enviado: não há configuração para desligar.

O que vai no sinal:

| Campo | O que é |
|---|---|
| `installId` | Código aleatório da instalação (UUID v4), criado uma vez e guardado em `ic_settings` (`install_id`). Não vem da máquina, do IP nem de conexão nenhuma. |
| `version` | Versão do Inova Conecta Go. |
| `email` | Só enquanto o e-mail salvo não foi confirmado pelo servidor. Vai uma vez; se o servidor não confirmar, vai de novo no próximo sinal. |
| `sentAt` | Hora do sinal (UTC, RFC 3339). |

Nada mais é enviado: nenhum campo de IP, nome de conexão, número, mensagem ou chave.

**Formato do servidor (para quem monta o receptor).** `POST` para o endereço acima com
`Content-Type: application/json` e `User-Agent: inova-conecta-go/<versão>`:

```json
{"installId":"c75ed2cf-5937-407e-9797-fbeede83c954","version":"1.3.2","email":"voce@empresa.com","sentAt":"2026-12-18T02:40:35Z"}
```

Resposta esperada: **HTTP 200** com o JSON

```json
{"ok": true, "emailReceived": true}
```

- `ok: true` = sinal recebido. Qualquer outro status, ou corpo fora desse formato, conta como falha (só log).
- `emailReceived: true` = o e-mail foi gravado; só então a instalação marca como enviado e para de mandar.
  Responda `false` (ou deixe de fora) quando não veio e-mail ou ele não foi gravado.
- O serviço espera até 15 s, não segue redirecionamento e lê no máximo 64 KB da resposta. Use `https://`.
- O mesmo `installId` se repete em todo sinal: use como chave (uma linha por instalação, atualizando `version` e
  a última vez visto).

O painel vê a situação em `GET /server/email` (chave global): `state`, `email`, `sent`, `sentAt`, `installId`,
`heartbeatEnabled`, `lastHeartbeat` e `lastError`.

### Painel em tempo real e versão nova

- **Tempo real:** o painel abre `GET /server/events` (SSE, lido com `fetch` para mandar a chave)
  e, a cada mudança numa conexão (criada, apagada, status, configuração, proxy, chave), vinda do
  painel, da API, do MCP ou da própria conexão, recarrega o Início, a lista de Conexões e a conexão
  aberta na hora. Se o canal cair (ex.: serviço reiniciando), tenta de novo sozinho (1 s até 30 s) e
  recarrega tudo ao voltar. A consulta periódica (15 s) fica só de reserva.
- **Versão nova sem Shift+F5:** o `index.html` vai com `Cache-Control: no-store` (nunca fica guardado)
  e os arquivos de `assets/` (nome com hash) com `immutable` (guardados para sempre, porque nunca
  mudam). O painel aberto confere `panel` em `GET /health` a cada 60 s, ao voltar para a aba e quando
  o canal reconecta: mudou, a aba escondida recarrega sozinha e a aberta mostra o aviso **Há uma versão
  nova do painel · Atualizar agora**.
- As chamadas do painel à API usam `cache: no-store` (nunca resposta guardada pelo navegador).

- **Entrar:** URL da API e a `GLOBAL_API_KEY`. A chave fica só na aba do navegador
  (`sessionStorage`) e vai no cabeçalho `apikey` de cada chamada; fechar a aba sai.
- **Início:** total de conexões, conectadas, aguardando pareamento e com problema;
  cartão do **servidor** (versão, tempo no ar, RabbitMQ, eventos parados, ffmpeg, MCP);
  lista resumida e atalhos.
- **Logs:** os registros do servidor ao vivo (sem segredos), filtrados por conexão,
  nível, período e texto; clique num registro para ver os detalhes.
- **Conexões:** ao abrir, nenhuma conexão vem escolhida (o meio mostra "Selecione uma conexão"). Lista à esquerda com rolagem própria (aguenta centenas de conexões; só ela rola, a busca e os filtros ficam fixos) (busca, filtros Todas / No ar / Paradas) e os detalhes
  da conexão escolhida à direita, com as seções:
  - **Visão geral:** número, perfil, empresa, webhook, RabbitMQ, data de criação e a
    chave (mostrar, copiar, gerar nova);
  - **Diagnóstico:** o checklist da conexão com o que fazer, botões **Reconectar** e
    **Testar webhook** e **Limpar** (apaga histórico e logs da conexão), histórico de status e últimos logs, cada um com rolagem própria;
  - **Conectar:** QR code (até 4, com "QR x de 4") ou código de pareamento; volta
    sozinha para a visão geral quando conecta;
  - **Eventos:** URL do webhook, RabbitMQ, empresa e o que enviar;
  - **Opções:** sempre online, rejeitar chamadas (com mensagem), marcar como lida,
    ignorar grupos e status;
  - **Proxy;**
  - **Testar** (com a conexão no ar): texto, botões (1 ou 3 de resposta, copiar, link,
    ligar, Pix, ações agrupadas) e carrossel, com a chave da própria conexão;
  - **Zona de perigo:** desconectar, sair do aparelho e apagar, com confirmação.
- **Nova conexão:** nome, empresa, chave (opcional) e proxy (opcional); a chave aparece
  ao criar e "Conectar agora" abre direto a seção Conectar.
- **Explorar API:** barra de requisição (rota, conexão do `{id}` e chave) com busca de
  rotas pelo teclado (**Ctrl+K**); corpo e resposta lado a lado (status e tempo);
  histórico das últimas chamadas; copia o comando `curl`.
- **Referência:** índice de rotas, explicação de cada uma (quem pode chamar, parâmetros,
  campos do corpo) e exemplos prontos em **cURL, JavaScript e Python** com a resposta;
  o arquivo **OpenAPI** para baixar, em inglês (`/painel/openapi.json`) ou em português
  (`/painel/openapi.pt-BR.json`), importável no Swagger, Postman ou Insomnia. O painel
  mostra o do idioma escolhido.

Painel hospedado em **outro endereço**: libere esse endereço em `CORS_ORIGINS`.
O painel usa só a API; tudo o que ele faz pode ser feito pela API.

**Sem chat nem histórico de mensagens (por decisão):** o Inova Conecta Go não guarda
nem mostra conversas. As mensagens recebidas e enviadas são repassadas na hora por
[webhook e RabbitMQ](#8-eventos-rabbitmq-e-webhook), como na Evolution Go; quem guarda e
mostra as conversas é o sistema que consome a API.

---

## 12. MCP (IA operando o servidor)

O Inova Conecta Go tem um servidor **MCP** (Model Context Protocol) em `/mcp`. Com ele,
uma IA (Claude Code, Claude Desktop ou outro cliente MCP) consegue ver, diagnosticar e
operar as conexões: o mesmo que o painel faz.

### Ligar

Pelo painel: aba **Servidor**, no topo, ao lado de Conexões (seção MCP). Tem duas
chaves, **Ligar o MCP** e **Só leitura**, que mudam na hora, sem reiniciar. A escolha fica
gravada no banco (tabela `ic_settings`) e continua valendo depois de reiniciar.

Pela API (chave global):

```bash
curl http://localhost:8095/server/settings -H "apikey: $CHAVE_GLOBAL"
curl -X PUT http://localhost:8095/server/settings -H "apikey: $CHAVE_GLOBAL" \
  -H "Content-Type: application/json" -d '{"mcpEnabled": true, "mcpReadOnly": false}'
```

`MCP_ENABLED` e `MCP_READONLY` no ambiente só dão o **valor inicial** (enquanto ninguém
mudou pelo painel). Desligado, `/mcp` responde `503` com "o MCP está desligado neste servidor".

Transporte: **Streamable HTTP**, sem sessão (cada chamada é independente).

### Autenticação

No cabeçalho `Authorization: Bearer <chave>` (ou `apikey`):

- **chave do MCP** (acesso total): chave **própria** do MCP, separada da chave global. Gere no
  painel (aba **Servidor** > **Chave do MCP**) ou com `POST /server/mcp-key`; começa com `icmcp_` e
  aparece **uma única vez**. Se vazar (ex.: colada numa conversa com uma IA), revogue ou gere outra:
  ela para de valer na hora, **sem reiniciar e sem afetar a API**. No banco fica só o hash.
- **chave de uma conexão:** a IA só enxerga e opera aquela conexão (bom para dar acesso
  limitado). Ferramentas do servidor inteiro (status, fila de saída, criar) são recusadas.
- **A chave global NÃO vale no MCP** (`401` com a mensagem para usar a chave do MCP). Assim a chave
  que controla tudo fica fora das conversas com IA.

As ferramentas chamam a própria API por dentro: com a chave da conexão, usando ela; com a chave do
MCP, usando a chave global, que nunca sai do servidor. Valem as mesmas validações e limites.
**Chaves nunca aparecem nas respostas** (`"token": "***"`), e os logs já saem sem segredos. A
auditoria registra quem chamou como `chave do MCP` ou `chave da conexão <nome>`.

### Conectar o Claude

Claude Code (linha de comando):

```bash
claude mcp add --transport http inova-conecta https://api.seudominio.com/mcp \
  --header "Authorization: Bearer <CHAVE_DO_MCP>"
```

Ou no arquivo `.mcp.json` do projeto (guarde a chave numa variável de ambiente, nunca no arquivo):

```json
{
  "mcpServers": {
    "inova-conecta": {
      "type": "http",
      "url": "https://api.seudominio.com/mcp",
      "headers": { "Authorization": "Bearer ${INOVA_CONECTA_MCP_CHAVE}" }
    }
  }
}
```

### Ferramentas

As ferramentas aceitam a conexão pelo **nome ou pela ID** (`conexao`). Com a chave de
uma conexão, o campo pode ficar vazio.

| Ferramenta | Tipo | O que faz |
|---|---|---|
| `status_servidor` | leitura | Versão, tempo no ar, conexões por status, RabbitMQ, eventos parados (só chave do MCP). |
| `listar_conexoes` | leitura | Conexões com status, número, perfil e configurações. |
| `ver_conexao` | leitura | Dados de uma conexão. |
| `diagnosticar_conexao` | leitura | O [checklist](#diagnóstico-e-operação) com o que fazer, histórico e logs recentes. **Comece por aqui.** |
| `limpar_diagnostico` | alteração | Apaga o histórico de status e os logs da conexão em memória (não mexe na conexão). |
| `ver_historico` | leitura | Mudanças de status dos últimos 7 dias. |
| `ver_logs` | leitura | Logs filtrados por conexão, nível, texto e período. |
| `ver_fila_saida` | leitura | Eventos parados por destino, com o último erro (só chave do MCP). |
| `ver_qr` | leitura | Texto do QR atual e "x de 4" (para ler, abra o painel). |
| `conferir_numeros` | leitura | Confere se números têm conta (número certo com/sem 9º dígito e LID). |
| `ver_recursos` | leitura | CPU, memória e disco: do serviço, do contêiner (limites do Docker) e da máquina (só chave do MCP). |
| `ver_filas_rabbitmq` | leitura | Filas do RabbitMQ: mensagens (total, prontas, sem confirmação), consumidores, estado e o limite por fila (só chave do MCP). |
| `ver_configuracoes_servidor` | leitura | MCP ligado/só leitura e limite das filas (só chave do MCP). |
| `ver_auditoria_mcp` | leitura | Tudo o que a IA fez pelo MCP, com filtro (só chave do MCP). |
| `ver_saude_numero` | leitura | [Saúde do número](#saúde-do-número): nível, motivos com o que fazer, contagens e os últimos 30 dias. |
| `ver_catalogo` | leitura | Catálogo do WhatsApp Business da conta conectada, em páginas (`limite`, `apos`). |
| `ver_alertas` | leitura | Configuração dos [alertas](#alertas), último envio de cada canal e quantos esperam (só chave do MCP; senhas e o caminho do webhook não aparecem). |
| `listar_backups` | leitura | [Backups](#backups), configuração e último resultado; `incluirS3` consulta também o S3 (só chave do MCP). |
| `criar_conexao` | alteração | Cria uma conexão (só chave do MCP; a chave dela não é mostrada). |
| `alterar_configuracoes` | alteração | Muda só os campos informados: empresa, webhook, eventos, RabbitMQ, sempre online, rejeitar chamadas (e mensagem), marcar como lida, ignorar grupos e status. |
| `renomear_conexao` | alteração | Troca o nome da conexão (`novoNome`) sem desconectar. |
| `alterar_proxy` | alteração | Grava ou remove (host vazio) o proxy. |
| `conectar` | alteração | Abre a conexão; sem sessão, gera QR ou código de pareamento (com `telefone`). |
| `desconectar` | alteração | Desliga mantendo a sessão. |
| `reconectar` | alteração | Derruba e abre de novo. |
| `testar_webhook` | alteração | Envia um evento de teste ao webhook e mostra a resposta. |
| `enviar_mensagem_teste` | alteração | Envia um texto de teste (só para número informado pelo usuário). |
| `alterar_configuracoes_servidor` | alteração | Troca o limite de mensagens por fila do RabbitMQ (`limiteFilas`, 0 = sem limite). **Não** liga/desliga o MCP nem o só leitura: isso é só no painel (só chave do MCP). |
| `alterar_alertas` | alteração | Espera, o que avisar, canais ligados ou não e conexões silenciadas (`silenciar`, `reativar`). Token, senha e destinos só no painel (só chave do MCP). |
| `testar_alerta` | alteração | Manda um aviso de teste por um canal já configurado no painel (só chave do MCP). |
| `fazer_backup` | alteração | Faz um backup agora, sem parar as conexões (só chave do MCP). |
| `alterar_backup` | alteração | Backup automático: ligado ou não, horário, quantos guardar e S3 ligado ou não. Endereço e chaves do S3 só no painel (só chave do MCP). |
| `gerar_nova_chave` | **destrutiva** | Troca a chave da conexão (a antiga para de valer). |
| `sair_do_aparelho` | **destrutiva** | Sai do aparelho e apaga a sessão (precisa parear de novo). |
| `apagar_conexao` | **destrutiva** | Apaga a conexão, a sessão e a chave. |
| `esvaziar_fila` | **destrutiva** | Apaga as mensagens prontas de **uma** fila do RabbitMQ (a fila continua; só chave do MCP). |
| `reiniciar_servico` | **destrutiva** | Reinicia o serviço: ele se encerra e o Docker o sobe de novo; as conexões voltam sozinhas (só chave do MCP). **Não** existe volta de versão pelo MCP (exigiria controlar o Docker da máquina). |
| `postar_story` | **com confirmação** | Posta um story que os contatos da conta veem por 24 h: texto, foto, vídeo ou áudio (por endereço http(s)). O código vale só para aquele conteúdo. |
| `apagar_story` | **com confirmação** | Apaga um story para todos, pela ID dele. |
| `apagar_backup` | **com confirmação** | Apaga um backup do servidor e do S3 (só chave do MCP). |
| `retomar_conexoes` | **com confirmação** | Reabre as conexões pausadas para mudar de servidor. Nunca com elas já abertas no servidor novo (só chave do MCP). |

**Só no painel, de propósito:** baixar um backup (ele leva as sessões do WhatsApp), restaurar e mudar de servidor.

Com `MCP_READONLY=true` só as de leitura existem.

### Confirmação das ações

As ações que não dão para desfazer ou que chegam aos contatos (`gerar_nova_chave`, `sair_do_aparelho`, `apagar_conexao`, `esvaziar_fila`, `reiniciar_servico`, `postar_story`, `apagar_story`, `apagar_backup`, `retomar_conexoes`) funcionam em **dois passos**, e a confirmação acontece **só na conversa com a IA** (não há passo no painel):

1. A primeira chamada **não faz nada**: devolve um resumo ("Ação: apagar a conexão…;
   Conexão: comercial") e um **código** como `B9AD-D217`, que vale **2 minutos**.
2. A IA mostra o resumo ao usuário e, só com a autorização dele, chama de novo com
   `confirmacao` = o código. O código vale **uma vez**, só para a mesma ferramenta, o
   mesmo alvo (conexão, fila ou servidor) e a mesma chave.

Além disso, as ferramentas vão marcadas no protocolo como **destrutivas** (`destructiveHint`)
e as de leitura como **somente leitura** (`readOnlyHint`), para o cliente pedir aprovação.

### Registro

Toda ação feita pelo MCP (inclusive o pedido de confirmação) fica:

- **no banco** (tabela `ic_mcp_audit`, **90 dias**): quando, ferramenta, alvo (conexão ou fila),
  quem chamou (`chave global` ou `chave da conexão <nome>`, nunca a chave) e resultado. Consulta:
  `GET /server/mcp-audit?limit=&q=`, ferramenta `ver_auditoria_mcp` e painel, aba **Servidor** >
  **Ações da IA (MCP)**;
- **no log** como `ação do MCP` (`origem=mcp`): aparece em `GET /logs`, no painel (Logs) e no diagnóstico.
