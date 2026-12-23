<div align="center">

<img src="docs/assets/banner.png" alt="Inova Conecta Go" width="100%">

**[English](README.md)** · **Português (Brasil)**

<br>

[![Versão](https://img.shields.io/badge/versão-1.3.0-10b981?style=for-the-badge)](https://github.com/inovaweb-oficial/inova-conecta-go/releases)
[![Licença GPL-3.0](https://img.shields.io/badge/licença-GPL--3.0-0f766e?style=for-the-badge)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?style=for-the-badge&logo=go&logoColor=white)](go.mod)
[![Docker](https://img.shields.io/badge/Docker-pronto-2496ED?style=for-the-badge&logo=docker&logoColor=white)](docs/pt-BR/producao.md)
[![Docker Hub](https://img.shields.io/badge/Docker%20Hub-imagem-2496ED?style=for-the-badge&logo=docker&logoColor=white)](https://hub.docker.com/r/inovaweb/inova-conecta-go)
[![Documentação](https://img.shields.io/badge/documentação-api.md-14b8a6?style=for-the-badge)](docs/pt-BR/api.md)
[![CI](https://img.shields.io/github/actions/workflow/status/inovaweb-oficial/inova-conecta-go/ci.yml?branch=main&style=for-the-badge&label=CI)](https://github.com/inovaweb-oficial/inova-conecta-go/actions/workflows/ci.yml)
[![Site](https://img.shields.io/badge/site-conectago-10b981?style=for-the-badge)](https://conectago.inovaweb.com.br)
[![Telegram](https://img.shields.io/badge/Telegram-grupo%20oficial-26A5E4?style=for-the-badge&logo=telegram&logoColor=white)](https://t.me/+0hiBzSmp4Q04M2U5)
[![Apoie](https://img.shields.io/badge/sponsor-%E2%9D%A4-db61a2?style=for-the-badge&logo=githubsponsors&logoColor=white)](https://github.com/sponsors/ddgrique)

**[Site](https://conectago.inovaweb.com.br)** ·
**[Grupo no Telegram](https://t.me/+0hiBzSmp4Q04M2U5)** ·
**[Instalação com Docker](docs/pt-BR/docker.md)** ·
**[Imagem no Docker Hub 🐳](https://hub.docker.com/r/inovaweb/inova-conecta-go)** ·
**[Documentação](docs/pt-BR/api.md)** ·
**[Segurança](docs/pt-BR/seguranca.md)** ·
**[Issues](https://github.com/inovaweb-oficial/inova-conecta-go/issues)** ·
**[Suporte](mailto:suporte@inovaweb.com.br)** ·
**[Apoie ❤️](https://github.com/sponsors/ddgrique)**

</div>

---

## Sobre

O **Inova Conecta Go** é uma API para conectar contas de mensageria **multiaparelho** e integrá-las a qualquer sistema: atendimento, CRM, chatbots e automações. Cada conexão funciona como um aparelho vinculado. Você pareia por QR code ou por código, e a conexão fica salva e volta sozinha quando o serviço reinicia.

Ele é escrito em **Go** sobre a biblioteca [whatsmeow](https://github.com/tulir/whatsmeow). Já vem com **painel web**, **servidor MCP** para IA e entrega de eventos por **webhook e RabbitMQ sem perder mensagem**. As rotas de envio seguem o formato mais usado pelo mercado, então quem já integra com outras APIs do tipo troca sem reescrever o sistema.

O projeto é gratuito e de código aberto, sob a licença **GPL-3.0**.

> [!NOTE]
> Projeto independente, sem afiliação com a Meta Platforms, Inc. ou com qualquer serviço de mensagens. Nomes de produtos de terceiros pertencem aos seus donos.

## Recursos

### Conexões
- Pareamento por **QR code** ou **código de pareamento**, com limite de QR para nunca ficar em loop.
- **Reconexão automática**, com espera crescente, e **retomada de todas as conexões** quando o serviço sobe.
- **Proxy por conexão** (HTTP, HTTPS e SOCKS5).
- **Atualização automática da versão do protocolo**: se o servidor recusar a versão, o serviço busca a atual e reconecta sem pedir QR de novo.
- **Renomear** a conexão sem desconectar.
- **Presença inteligente**: a conta fica offline por padrão para o **celular do dono continuar recebendo notificações**, e só aparece "digitando" quando o seu sistema pede.

### Envio
- Texto, imagem, vídeo, documento, **áudio de voz** (converte para ogg/opus), **figurinha** (inclusive animada), localização, contato, enquete e link com prévia.
- **Stories (Status)**: texto em fundo colorido, foto, vídeo ou áudio, com as visualizações.
- **Botões**, **carrossel** e **Pix** no formato que o servidor aceita hoje.
- Responder com **citação completa**, reagir, **editar**, apagar, marcar como lida e mencionar todos do grupo.
- **Mensagens temporárias** respeitadas: o tempo da conversa é aprendido e aplicado nos envios.
- Número brasileiro **com ou sem o 9º dígito**.
- **Leitura do catálogo do WhatsApp Business** da conta conectada.

### Eventos
- **Webhook** e **RabbitMQ**, juntos ou separados, com filas de nome legível: `<empresa>.<conexão>.<id>.<evento>`.
- **Nenhum evento se perde**: se o destino estiver fora do ar, o evento espera no banco e é entregue depois, **na ordem**.
- Toda pessoa vem com **número e LID** (`identity`), já resolvidos.
- **Aviso de configuração alterada** (`InstanceUpdated`): o seu sistema fica sempre em dia, mesmo quando alguém muda algo pelo painel.
- **Stories postados pelo celular** e **aviso de mensagem de visualização única**, opcionais.
- **Limite de mensagens por fila** do RabbitMQ, configurável no painel: se quem consome parar, cada fila guarda no máximo N mensagens e descarta só as mais antigas. O painel avisa quando alguma fila chega ao limite.

### Importação de conversas
- Traz o **histórico de um período** ao parear, só pelo webhook, em lotes, com **cancelamento** a qualquer momento.
- No fim, completa o **nome da agenda** e o **número** dos contatos.

### Saúde, alertas e backup
- **Saúde do número**: verde, amarelo ou vermelho em cada conexão, por entregas, contatos novos, respostas e ritmo, comparados com o normal **daquele número**, com os motivos e o que fazer. Nunca segura uma mensagem.
- **Alertas** por Telegram, e-mail ou webhook quando uma conexão cai e não volta, sai do aparelho ou é bloqueada, quando a saúde de um número piora e quando um backup falha.
- **Backup**: cópia criptografada automática todo dia sem parar as conexões, restauração e envio opcional para qualquer armazenamento compatível com S3.
- **Trocar de servidor sem ler os QR de novo.**

### Painel, IA e operação
- **Painel web embutido** em `/painel/`: conexões, QR na tela, eventos explicados, logs, diagnóstico, **Referência** da API e **Explorador** para testar rotas.
- O painel se atualiza **em tempo real** (SSE) e uma versão nova aparece sozinha, sem Shift+F5.
- **Servidor MCP** em `/mcp`: a sua IA opera e diagnostica o serviço à distância (conexões, filas do RabbitMQ, CPU/memória/disco, configurações, reinício), em modo só leitura ou completo, com **chave própria** (revogável no painel sem reiniciar; a chave global não vale no MCP). As ações destrutivas pedem confirmação **na própria conversa**, e tudo o que a IA faz fica registrado por 90 dias.
- **Aba Segurança**: limite de tentativas com bloqueio de IP (tentativas e tempo de bloqueio configuráveis, botão de desbloquear, IPs que nunca bloqueiam) e proteção contra endereços internos (SSRF), desligada por padrão e recomendada em produção, com as redes liberadas trocadas sem reiniciar.
- Painel em **português do Brasil** e em **inglês**.
- **Docker Compose** de produção com Postgres e RabbitMQ, `/health`, métricas no formato do **Prometheus** e logs em JSON.

### Estabilidade
Partimos de problemas reais e recorrentes de APIs do mesmo tipo. Por isso o serviço:
- não deixa a conexão "zumbi": se o servidor parar de responder, a conexão é refeita sozinha;
- não gera QR fantasma depois de parar ou apagar uma conexão;
- recupera a **primeira mensagem de um contato novo** pedindo a cópia ao celular quando ela não pode ser aberta;
- põe na **conversa certa** a mensagem que você manda pelo celular;
- não trava com **grupos grandes**;
- dá um **sinal de uso** periódico para o aparelho vinculado não ser desligado por inatividade;
- protege cada tarefa para que um erro inesperado não derrube as outras conexões.

## Telas

<table>
<tr>
<td width="50%"><img src="docs/assets/screenshots/home.pt-BR.png" alt="Início"><p align="center"><sub><strong>Início</strong>: conexões por status e resumo do servidor</sub></p></td>
<td width="50%"><img src="docs/assets/screenshots/connections.pt-BR.png" alt="Conexões"><p align="center"><sub><strong>Conexões</strong>: lista com busca e filtros, e os detalhes de cada conexão</sub></p></td>
</tr>
<tr>
<td width="50%"><img src="docs/assets/screenshots/server.pt-BR.png" alt="Servidor"><p align="center"><sub><strong>Servidor</strong>: MCP com chave própria, limite das filas do RabbitMQ e registro das ações da IA</sub></p></td>
<td width="50%"><img src="docs/assets/screenshots/security.pt-BR.png" alt="Segurança"><p align="center"><sub><strong>Segurança</strong>: IPs bloqueados com desbloquear, regra de bloqueio e proteção de endereços internos</sub></p></td>
</tr>
</table>

O painel vem embutido no binário em `/painel/`, em **português do Brasil** e em **inglês** (bandeiras na tela de entrada e no menu da conta). Também tem **Logs**, o **Explorador** da API e a **Referência**. Guia completo em [docs/pt-BR/painel.md](docs/pt-BR/painel.md). <sub>Telas com dados de demonstração.</sub>

## Imagem pronta no Docker Hub

<table>
<tr>
<td width="120" align="center"><a href="https://hub.docker.com/r/inovaweb/inova-conecta-go"><img src="https://cdn.simpleicons.org/docker/2496ED" width="72" alt="Docker"></a></td>
<td>

**Não quer compilar nada?** A imagem oficial está no Docker Hub, pronta para rodar:

### 🐳 [hub.docker.com/r/inovaweb/inova-conecta-go](https://hub.docker.com/r/inovaweb/inova-conecta-go)

[![Docker Hub](https://img.shields.io/badge/Docker%20Hub-inovaweb%2Finova--conecta--go-2496ED?style=for-the-badge&logo=docker&logoColor=white)](https://hub.docker.com/r/inovaweb/inova-conecta-go)
[![Downloads](https://img.shields.io/docker/pulls/inovaweb/inova-conecta-go?style=for-the-badge&logo=docker&logoColor=white&color=2496ED&label=downloads)](https://hub.docker.com/r/inovaweb/inova-conecta-go)
[![Tamanho](https://img.shields.io/docker/image-size/inovaweb/inova-conecta-go/latest?style=for-the-badge&logo=docker&logoColor=white&color=2496ED&label=tamanho)](https://hub.docker.com/r/inovaweb/inova-conecta-go/tags)

</td>
</tr>
</table>

Baixe a imagem:

```bash
docker pull inovaweb/inova-conecta-go:latest
```

Rode com o seu PostgreSQL (o RabbitMQ é opcional):

```bash
docker run -d --name inova-conecta-go --restart unless-stopped -p 8095:8095 \
  -e DATABASE_URL="postgres://usuario:senha@seu-postgres:5432/conecta?sslmode=disable" \
  -e GLOBAL_API_KEY="$(openssl rand -hex 32)" \
  -e TOKEN_ENCRYPTION_KEY="$(openssl rand -hex 32)" \
  -v inova_conecta_backups:/backups \
  inovaweb/inova-conecta-go:latest
```

Ou use no Docker Compose, no lugar do `build:`:

```yaml
services:
  inova-conecta:
    image: inovaweb/inova-conecta-go:latest   # ou uma versão fixa, ex.: :1.3.0
    restart: unless-stopped
    ports:
      - "8095:8095"
    environment:
      DATABASE_URL: postgres://usuario:senha@postgres:5432/conecta?sslmode=disable
      GLOBAL_API_KEY: ${GLOBAL_API_KEY}              # no mínimo 32 caracteres
      TOKEN_ENCRYPTION_KEY: ${TOKEN_ENCRYPTION_KEY}
      AMQP_URL: amqp://usuario:senha@rabbitmq:5672/  # opcional
    volumes:
      - backups:/backups                             # backups automáticos
volumes:
  backups:
```

Depois abra `http://localhost:8095/painel/`. Guarde a `GLOBAL_API_KEY` e a `TOKEN_ENCRYPTION_KEY`: a chave de criptografia não pode mudar depois da primeira subida. Em produção, fixe uma versão em vez de `latest`. Todas as variáveis estão em [Configuração](#configuração).

## Começo rápido

> **Primeira vez?** Siga o **[tutorial passo a passo de instalação com Docker](docs/pt-BR/docker.md)**: instalar o Docker na VPS, baixar o código, gerar as chaves, subir, conferir, abrir o painel, HTTPS, firewall, atualizar e backup.
>
> **Vai instalar ou operar com a ajuda de uma IA?** Peça para ela ler antes o **[AGENTS.md](AGENTS.md)**: chaves, backup e a **[configuração obrigatória do RabbitMQ](docs/pt-BR/producao.md#configuração-do-rabbitmq)**.

Requisitos: **Docker 24+** com o plugin `docker compose`.

```bash
git clone https://github.com/inovaweb-oficial/inova-conecta-go.git inova-conecta-go
cd inova-conecta-go/deploy
cp .env.example .env
```

Preencha o `.env` (gere cada chave com `openssl rand -hex 32`, uma diferente para cada campo; não use Base64, a `/` dele quebra o endereço do banco) e suba:

```bash
docker compose up -d --build
docker compose ps                 # os três serviços devem ficar "healthy"
curl http://localhost:8095/health # {"database":"ok","status":"ok","version":"..."}
```

Abra `http://localhost:8095/painel/`, entre com a URL e a `GLOBAL_API_KEY` e crie a primeira conexão.

Pela API, o mesmo fluxo fica assim:

```bash
# 1. cria a conexão (devolve o id e a chave da conexão)
curl -X POST http://localhost:8095/instances \
  -H "apikey: $GLOBAL_API_KEY" -H "Content-Type: application/json" \
  -d '{"name":"comercial","webhookUrl":"https://meu-sistema.exemplo/webhook","events":["MESSAGE","CONNECTION","QRCODE"]}'

# 2. conecta e mostra o QR em imagem
curl -X POST http://localhost:8095/instances/<id>/connect -H "apikey: $GLOBAL_API_KEY"
curl http://localhost:8095/instances/<id>/qr.png -H "apikey: $GLOBAL_API_KEY" -o qr.png

# 3. envia uma mensagem com a chave da conexão
curl -X POST http://localhost:8095/send/text \
  -H "apikey: <chave-da-conexao>" -H "Content-Type: application/json" \
  -d '{"number":"5511999999999","text":"Olá!"}'
```

Firewall, backup, HTTPS, métricas e atualização de versão estão em **[docs/producao.md](docs/pt-BR/producao.md)**.

## Configuração

Variáveis principais (a lista completa e os valores padrão estão em [docs/api.md, seção 2](docs/pt-BR/api.md#2-configuração)):

| Variável | Para que serve |
|---|---|
| `DATABASE_URL` | Postgres (cadastro das conexões e chaves de sessão) |
| `GLOBAL_API_KEY` | Chave global: acesso total à API e ao painel. **Mínimo de 32 caracteres** (`openssl rand -hex 32`); não vale no MCP |
| `TOKEN_ENCRYPTION_KEY` | Criptografa a chave de cada conexão no banco (não troque depois de usar) |
| `AMQP_URL` | RabbitMQ (opcional). Sem ele, os eventos vão só por webhook |
| `QUEUE_MAX_LENGTH` | Limite inicial de mensagens por fila do RabbitMQ (0 = sem limite); depois se troca pelo painel, aba **Servidor** |
| `PORT` | Porta da API (padrão `8095`) |
| `QUEUE_NAMING` | Nome das filas: `descriptive` (padrão) ou `classic` |
| `DEVICE_NAME` | Nome que aparece em "Aparelhos conectados" |
| `FFMPEG_PATH` | ffmpeg para áudio de voz, figurinha e prévia de vídeo (a imagem Docker já traz) |
| `PANEL_ENABLED`, `MCP_ENABLED`, `MCP_READONLY` | Painel web e servidor MCP |
| `TRUSTED_PROXIES` | IP do proxy reverso na frente (HAProxy, Nginx, Caddy), para o serviço ver o IP real de cada cliente |
| `OUTBOUND_PROTECTION` | Estado inicial da proteção de endereços internos (SSRF): `false` por padrão; ligue no painel, aba **Segurança** (recomendado em produção) |
| `OUTBOUND_ALLOW_NETWORKS` | Lista inicial de redes internas que o serviço pode chamar quando a proteção está ligada (ex.: webhook na mesma rede); depois se troca pelo painel |
| `BACKUP_DIR` | Pasta dos backups (padrão `/backups` na imagem; deixe num volume) |
| `CORS_ORIGINS`, `METRICS_KEY`, `LOG_LEVEL`, `LOG_FORMAT` | Origens do navegador, chave do `/metrics` e logs |

**Chaves de acesso:** cabeçalho `apikey: <chave>` (ou `Authorization: Bearer <chave>`). A **chave global** abre tudo, menos o MCP; a **chave da conexão** abre só aquela conexão; o MCP usa a **chave do MCP**, gerada no painel. Chaves erradas demais bloqueiam o IP por um tempo (`429`). Tudo sobre chaves, bloqueio, HTTPS e problemas comuns está no **[guia de segurança](docs/pt-BR/seguranca.md)**.

## Rotas principais

| Rota | O que faz |
|---|---|
| `POST /instances` · `GET /instances` | Cria e lista conexões |
| `GET /instances/{id}` · `DELETE /instances/{id}` | Detalhes e exclusão |
| `PUT /instances/{id}/settings` · `PUT /instances/{id}/proxy` | Webhook, eventos, RabbitMQ, opções e proxy |
| `POST /instances/{id}/connect` · `GET /instances/{id}/qr.png` | Conecta (QR ou código) e mostra o QR |
| `POST /instances/{id}/disconnect` · `POST /instances/{id}/logout` | Para ou sai do aparelho |
| `POST /send/text` · `/send/media` · `/send/sticker` · `/send/location` · `/send/contact` · `/send/poll` · `/send/link` | Envios |
| `POST /send/button` · `/send/carousel` | Botões, carrossel e Pix |
| `POST /send/story` | Story (Status): texto, foto, vídeo ou áudio |
| `GET /instances/{id}/health` | Saúde do número |
| `GET /instances/{id}/catalog` | Catálogo do WhatsApp Business |
| `/server/alerts` · `/server/backups` | Alertas e backups |
| `POST /message/react` · `/edit` · `/delete` · `/markread` · `/presence` | Ações em mensagens |
| `POST /user/check` · `/user/avatar` · `GET /user/contacts` | Número existe, foto de perfil e contatos |
| `GET /instances/{id}/diagnostics` · `GET /logs` · `GET /metrics` | Diagnóstico, logs e métricas |
| `DELETE /instance/history` | Cancela a importação de conversas |

A referência completa, com exemplos em cURL, JavaScript e Python, está no painel (aba **Referência**), em [docs/api.md](docs/pt-BR/api.md) e no `openapi.json` (para Swagger, Postman ou Insomnia). Os eventos estão descritos em [docs/pt-BR/eventos.md](docs/pt-BR/eventos.md).

## Estrutura do projeto

```
inova-conecta-go/
├── cmd/inova-conecta-go/   # ponto de entrada do binário
├── internal/
│   ├── session/            # conexões: pareamento, reconexão, eventos, importação
│   ├── httpapi/            # API nativa (/instances, diagnóstico, métricas)
│   ├── compat/             # rotas de envio e de conexão no formato de mercado
│   ├── outbound/           # entrega de eventos (webhook, RabbitMQ, fila de saída)
│   ├── instances/          # cadastro das conexões no Postgres
│   ├── media/              # mídia, ffmpeg e downloads
│   ├── health/             # saúde do número
│   ├── alerts/             # alertas por Telegram, e-mail e webhook
│   ├── backup/             # backups criptografados, restauração e S3
│   ├── mcpsrv/             # servidor MCP
│   ├── panel/              # painel web compilado e embutido
│   └── ...                 # config, database, metrics, secret, logbuf
├── web/                    # painel (React + Vite + Tailwind)
├── deploy/                 # Docker Compose de produção
└── docs/                   # API, eventos, painel, produção e funcionamento
```

Como o serviço funciona por dentro (regras de conexão, status, LID + número, saúde do número, alertas e backup): [docs/pt-BR/funcionamento.md](docs/pt-BR/funcionamento.md).

## Tecnologias

| Camada | Tecnologia |
|---|---|
| Serviço | Go 1.27, [whatsmeow](https://github.com/tulir/whatsmeow), PostgreSQL, RabbitMQ |
| Painel | React, Vite, Tailwind CSS, Magic UI |
| Operação | Docker Compose, Prometheus (métricas), ffmpeg |

## Como contribuir

Contribuições são bem-vindas!

1. Abra uma *issue* descrevendo o problema ou a ideia.
2. Faça um *fork* e crie um *branch* (`git checkout -b minha-melhoria`).
3. Rode os testes: `go vet ./... && go test ./...` e, no painel, `cd web && npm ci && npm run build`.
4. Toda rota ou evento novo entra em [docs/api.md](docs/pt-BR/api.md), na **Referência** do painel e no `openapi.json` (`web/scripts/gen-openapi.mjs`).
5. Abra um *pull request* explicando o que mudou e como testou.

Guia completo: **[CONTRIBUTING.md](CONTRIBUTING.md#como-contribuir)**. O GitHub roda os testes a cada envio e a cada pull request.

Toda contribuição é feita sob a licença GPL-3.0 do projeto.

## Segurança

- Achou uma falha de segurança? **Não abra uma issue pública.** Escreva para **[suporte@inovaweb.com.br](mailto:suporte@inovaweb.com.br)** com o assunto "Segurança" ou use o formulário privado do GitHub. Como funciona: **[SECURITY.md](SECURITY.md#política-de-segurança)**.
- Nada de segredos no repositório: o `.env` é ignorado, e o `.env.example` serve de modelo.
- Os logs não registram o conteúdo das mensagens.
- As chaves das conexões ficam no banco como hash e como cópia criptografada (AES-256-GCM).
- Proteção de endereços internos (SSRF): ligada no painel (aba **Segurança**), as URLs mandadas pela API (mídia, prévia de link, webhook) nunca chegam à rede interna, salvo as redes que você liberar. Vem **desligada** numa instalação nova para tudo funcionar de primeira; **ligue em produção**.
- O MCP tem chave própria, separada da chave global, que pode ser revogada sem reiniciar.
- Chaves erradas demais bloqueiam o IP por um tempo (configurável no painel, aba **Segurança**, com botão de desbloquear).
- A chave global precisa de pelo menos 32 caracteres; erros inesperados nunca mostram detalhes internos; o painel é servido com cabeçalhos de segurança.
- **Privacidade:** a primeira abertura do painel pede um e-mail **opcional** para novidades do projeto (com **Pular**). Sai de hora em hora para o servidor de licenças do projeto um sinal de vida anônimo só com um código aleatório da instalação, a versão e, uma vez, esse e-mail; nenhum campo de IP, número ou mensagem. Não há configuração para desligar; se o envio falhar, o serviço segue normal e tenta de novo no próximo. Detalhes e o formato do receptor em [docs/pt-BR/api.md](docs/pt-BR/api.md#tela-de-boas-vindas-e-mail-de-contato-e-sinal-de-vida).
- Para HTTPS, coloque um proxy reverso na frente: veja [producao.md](docs/pt-BR/producao.md#https-com-proxy-reverso).
- Guia completo, com lista para produção e problemas e soluções: **[docs/pt-BR/seguranca.md](docs/pt-BR/seguranca.md)**. O que mudou em cada versão: [histórico em português](docs/pt-BR/CHANGELOG.md) (a partir da 1.3.0) e [CHANGELOG.md](CHANGELOG.md) (em inglês).

## Comunidade

- 💬 **[Grupo oficial no Telegram](https://t.me/+0hiBzSmp4Q04M2U5)**: dúvidas, novidades e conversa.
- 🌐 **[conectago.inovaweb.com.br](https://conectago.inovaweb.com.br)**: site do projeto.
- 🐛 **[Issues](https://github.com/inovaweb-oficial/inova-conecta-go/issues)**: erros e ideias.

[![Contribuidores](https://contrib.rocks/image?repo=inovaweb-oficial/inova-conecta-go)](https://github.com/inovaweb-oficial/inova-conecta-go/graphs/contributors)

[![Histórico de estrelas](https://api.star-history.com/svg?repos=inovaweb-oficial/inova-conecta-go&type=Date)](https://star-history.com/#inovaweb-oficial/inova-conecta-go&Date)

Gostou do projeto? Deixe uma ⭐ para ajudar mais gente a encontrar.

## Apoie o projeto

O Inova Conecta Go é gratuito e de código aberto, criado e mantido por
**[Luiz Henrique (@ddgrique)](https://github.com/ddgrique)**. Se ele economiza seu tempo ou
seu dinheiro, considere apoiar o desenvolvimento: o patrocínio paga as horas dedicadas a
novos recursos, correções, documentação e a acompanhar as mudanças do protocolo de mensagens.

<a href="https://github.com/sponsors/ddgrique"><img src="https://img.shields.io/badge/Patrocinar%20no%20GitHub-%E2%9D%A4-db61a2?style=for-the-badge&logo=githubsponsors&logoColor=white" alt="Patrocinar no GitHub"></a>

Mensal ou uma vez só, qualquer valor ajuda. Empresas que usam o projeto em produção
são especialmente bem-vindas como patrocinadoras.

## Agradecimentos

- [Tulir Asokan](https://github.com/tulir) e os colaboradores da **whatsmeow** e da **libsignal**, a base de tudo.
- A comunidade de código aberto que mantém as bibliotecas listadas em [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).

## Marca e créditos

O nome **Inova Conecta Go**, o nome **InovaWeb** e os logos **não** fazem parte da licença. Pelos termos adicionais da GPL-3.0 (seção 7), descritos no [NOTICE](NOTICE):

- o crédito **"© 2027 InovaWeb · Desenvolvido por InovaWeb"** exibido no rodapé do painel e na tela de entrada precisa continuar **visível e legível** em qualquer cópia ou versão modificada que tenha interface;
- versões modificadas precisam dizer que foram modificadas, não podem se apresentar como o Inova Conecta Go oficial e, se distribuídas, precisam usar **outro nome e outro logo**.

## Licença

Distribuído sob a **GNU General Public License v3.0** (GPL-3.0-only), **com os termos adicionais da seção 7** (créditos e marca). Veja [LICENSE](LICENSE), [NOTICE](NOTICE) e [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).

<div align="center">
<sub>Feito com 💚 pela equipe InovaWeb.</sub>
</div>
