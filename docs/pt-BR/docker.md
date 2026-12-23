# Tutorial: Inova Conecta Go no Docker

**[English](../docker.md)** · **Português (Brasil)**

Guia passo a passo para quem **nunca subiu o Inova Conecta Go**. No fim você terá, numa
VPS, o serviço, o banco e o RabbitMQ rodando, o painel aberto no navegador e a primeira
conexão pareada, pronta para ser usada pelo seu sistema (atendimento, CRM, chatbot) pela API, webhook ou RabbitMQ.

Tempo: uns 20 minutos (a primeira compilação da imagem leva de 3 a 8 minutos).

> Para o dia a dia de produção (firewall em detalhe, métricas, memória), veja também
> [producao.md](producao.md). Rotas e eventos: [api.md](api.md).

## Sumário

1. [O que vai subir](#1-o-que-vai-subir)
2. [O que você precisa](#2-o-que-você-precisa)
3. [Instalar o Docker na VPS](#3-instalar-o-docker-na-vps)
4. [Baixar o código](#4-baixar-o-código)
5. [Criar o arquivo de configuração (.env)](#5-criar-o-arquivo-de-configuração-env)
6. [Subir](#6-subir)
7. [Conferir se está tudo bem](#7-conferir-se-está-tudo-bem)
8. [Abrir o painel e criar a primeira conexão](#8-abrir-o-painel-e-criar-a-primeira-conexão)
9. [HTTPS com domínio (recomendado)](#9-https-com-domínio-recomendado)
10. [Firewall](#10-firewall)
11. [Comandos do dia a dia](#11-comandos-do-dia-a-dia)
12. [Atualizar para uma versão nova](#12-atualizar-para-uma-versão-nova)
13. [Backup](#13-backup)
14. [Problemas comuns](#14-problemas-comuns)
15. [Sem o Compose: só o contêiner do serviço](#15-sem-o-compose-só-o-contêiner-do-serviço)

---

## 1. O que vai subir

O arquivo `deploy/docker-compose.yml` sobe **três contêineres** que conversam numa rede
interna (`inova_conecta_net`):

| Contêiner | O que é | Porta |
|---|---|---|
| `inova_conecta_go` | o serviço: API, painel (`/painel/`) e MCP (`/mcp`) | `8095` (aberta) |
| `inova_conecta_postgres` | banco: conexões e **chaves das sessões** | nenhuma (só a rede interna) |
| `inova_conecta_rabbitmq` | filas dos eventos (mensagens, recibos, status), para o seu sistema consumir | `5672` e `15672`, só na própria máquina por padrão |

Os dados ficam em `/opt/inova-conecta-go` na VPS (`postgres/` e `rabbitmq/`), então
**apagar ou recriar os contêineres não perde nada**. Os três voltam sozinhos se a VPS
reiniciar (`restart: unless-stopped`).

## 2. O que você precisa

- Uma **VPS Linux** (Ubuntu 22.04/24.04 ou Debian 12), com acesso `root` ou `sudo`.
  Mínimo: **2 vCPU, 4 GB de RAM e 20 GB de disco** (até umas 50 conexões).
- Opcional, mas recomendado: um **domínio** (ex.: `conecta.suaempresa.com.br`)
  apontando para o IP da VPS, para usar HTTPS.

## 3. Instalar o Docker na VPS

Entre na VPS (`ssh root@IP-DA-VPS`) e rode:

```bash
curl -fsSL https://get.docker.com | sh
docker --version          # deve mostrar a versão (24 ou mais nova)
docker compose version    # deve mostrar o plugin "compose"
```

Se a VPS já tem Docker, pule este passo.

## 4. Baixar o código

```bash
apt-get install -y git             # Ubuntu/Debian
git clone https://github.com/inovaweb-oficial/inova-conecta-go.git /opt/inova-conecta-go-src
cd /opt/inova-conecta-go-src
git checkout v1.3.0                # a versão que você quer instalar
```

## 5. Criar o arquivo de configuração (.env)

O Compose lê as senhas e opções de um arquivo `.env` na pasta `deploy/`. Ele **nunca vai
para o Git**; existe um modelo, o `.env.example`.

```bash
cd /opt/inova-conecta-go-src/deploy
cp .env.example .env
```

Gere **uma chave diferente para cada campo** (rode o comando uma vez por campo e copie):

```bash
openssl rand -hex 32
```

> [!IMPORTANT]
> Use `-hex`, e não `-base64`. As senhas do PostgreSQL e do RabbitMQ entram dentro de um
> endereço de conexão, e o Base64 pode gerar uma `/`, que quebra esse endereço: o serviço não
> sobe. Se criar a senha à mão, use só letras e números.

Abra o arquivo (`nano .env`) e preencha **pelo menos**:

| Campo | O que é | Exemplo |
|---|---|---|
| `GLOBAL_API_KEY` | chave mestra da API e do painel (é a que o seu sistema usa para chamar a API). **Mínimo de 32 caracteres**: o comando acima gera 64 | (gerada) |
| `TOKEN_ENCRYPTION_KEY` | criptografa a chave de cada conexão no banco. **Nunca troque depois de usar** e guarde num cofre de senhas | (gerada) |
| `POSTGRES_PASSWORD` | senha interna do banco | (gerada) |
| `RABBITMQ_PASSWORD` | senha interna do RabbitMQ | (gerada) |
| `VERSION` | versão instalada (vira o nome da imagem) | `1.3.0` |

Os outros campos já vêm com valores bons. Os mais comuns de mexer:

| Campo | Padrão | Quando mudar |
|---|---|---|
| `CONECTA_PORT` | `8095` | se a porta estiver ocupada por outro programa |
| `RABBITMQ_BIND` | `127.0.0.1` | `0.0.0.0` se o sistema que consome as filas estiver em **outra** máquina (veja o passo 10) |
| `DEVICE_NAME` | `Inova Conecta` | nome que aparece no celular em "Aparelhos conectados" |
| `QUEUE_MAX_LENGTH` | `0` | limite de mensagens por fila (dá para mudar depois pelo painel) |
| `CONECTA_MEMORY` | `2g` | limite de memória do serviço (mantenha `CONECTA_GOMEMLIMIT` ~10% abaixo) |

Salve (`Ctrl+O`, `Enter`, `Ctrl+X` no nano) e proteja o arquivo:

```bash
chmod 600 .env
```

## 6. Subir

Ainda na pasta `deploy/`:

```bash
docker compose up -d --build
```

- `--build` compila a imagem do Inova Conecta Go a partir do código (painel + serviço).
  Na primeira vez leva alguns minutos; nas próximas, só o que mudou.
- `-d` deixa rodando em segundo plano.
- O serviço só sobe depois que o banco e o RabbitMQ estão prontos. O RabbitMQ leva uns
  **40 segundos** na primeira subida.

## 7. Conferir se está tudo bem

```bash
docker compose ps
```

Os três devem aparecer como **`healthy`** (se algum estiver `starting`, espere um
minuto e rode de novo). Depois:

```bash
curl http://localhost:8095/health
# {"database":"ok","panel":"index-....js","status":"ok","version":"1.3.0"}
```

Para ver o que o serviço está fazendo:

```bash
docker compose logs -f inova-conecta      # Ctrl+C para sair
```

As tabelas do banco são criadas sozinhas na primeira subida.

## 8. Abrir o painel e criar a primeira conexão

1. No navegador: `http://IP-DA-VPS:8095/painel/` (ou o seu domínio, depois do passo 9).
2. **URL da API:** o mesmo endereço sem `/painel/` (ex.: `http://IP-DA-VPS:8095`).
   **API Key:** a `GLOBAL_API_KEY` do `.env`.
3. Aba **Conexões** > **Nova**: dê um nome (ex.: `comercial`). Se quiser receber os
   eventos, preencha a URL do webhook e/ou ligue o RabbitMQ. Se o webhook está nesta mesma
   máquina ou numa rede privada, funciona direto (a proteção de endereços internos vem desligada).
   Antes de ir para produção, ligue a proteção na aba **Segurança**, liberando antes o IP do webhook
   (veja o [guia de segurança](seguranca.md#4-proteção-de-endereços-internos-ssrf)).
4. Clique na conexão > **Conectar** > leia o **QR code** com o celular
   (WhatsApp > Aparelhos conectados > Conectar aparelho). Também dá para usar o
   **código de pareamento** informando o número.
5. Pronto: o status vira **Conectada**. O painel se atualiza sozinho.

Para testar o envio pela aba **Testar** da conexão ou pela API:

```bash
curl -X POST http://IP-DA-VPS:8095/send/text \
  -H "apikey: <chave-da-conexão>" -H "Content-Type: application/json" \
  -d '{"number":"5511999999999","text":"Olá!"}'
```

(A chave da conexão aparece em **Visão geral** > Chave da conexão.)

## 9. HTTPS com domínio (recomendado)

Sem HTTPS, a chave global trafega aberta. O jeito mais simples é o **Caddy**, que tira e
renova o certificado sozinho.

1. Aponte o domínio para o IP da VPS (registro **A** no seu DNS) e espere propagar.
2. Instale e configure:

```bash
apt-get install -y caddy
cat > /etc/caddy/Caddyfile <<'EOF'
conecta.suaempresa.com.br {
    reverse_proxy 127.0.0.1:8095
}
EOF
systemctl reload caddy
```

3. No `.env`, feche a porta `8095` para fora (`CONECTA_BIND=127.0.0.1`) e rode
   `docker compose up -d` de novo. Agora tudo passa pelo `https://conecta.suaempresa.com.br`.

O painel em tempo real usa um canal aberto (SSE): o Caddy já repassa sem precisar de
ajuste. Com **nginx**, desligue o buffer nesse caminho (`proxy_buffering off;`).

> **Não deixe a `8095` aberta para a internet sem HTTPS.** Exemplos prontos de Caddy e
> de Nginx + Certbot, e o que ajustar depois: [HTTPS com proxy
> reverso](producao.md#https-com-proxy-reverso).

## 10. Firewall

| Porta | Quem pode acessar |
|---|---|
| `22` (SSH) | você |
| `80` e `443` | todos (se usar o Caddy do passo 9) |
| `8095` | só se **não** usar HTTPS; de preferência, só o IP do sistema que usa a API |
| `5672` e `15672` (RabbitMQ) | **só o IP de quem consome as filas**, e só se estiver em outra máquina |

Exemplo com UFW (o sistema que consome as filas está em outra máquina, IP `203.0.113.10`):

```bash
ufw allow 22/tcp
ufw allow 80/tcp && ufw allow 443/tcp
ufw allow from 203.0.113.10 to any port 5672 proto tcp
ufw allow from 203.0.113.10 to any port 15672 proto tcp
ufw enable
```

> O Docker abre as portas publicadas **por fora** do UFW. Por isso o RabbitMQ vem
> ligado só em `127.0.0.1`: mude `RABBITMQ_BIND=0.0.0.0` **junto** com as regras acima
> (ou use o firewall do provedor da VPS). Mais detalhes em [producao.md](producao.md#firewall).

## 11. Comandos do dia a dia

Sempre na pasta `/opt/inova-conecta-go-src/deploy`:

| Para… | Comando |
|---|---|
| ver se está tudo de pé | `docker compose ps` |
| ver os logs do serviço | `docker compose logs -f --tail 200 inova-conecta` |
| reiniciar só o serviço (as conexões voltam sozinhas, sem QR) | `docker compose restart inova-conecta` |
| parar tudo (sem perder nada) | `docker compose stop` |
| ligar de novo | `docker compose start` |
| ver uso de CPU e memória | `docker stats --no-stream` |

O painel também mostra tudo isso: **Início** (resumo), **Logs** (ao vivo), **Servidor**
(limite das filas, ações da IA) e o **Diagnóstico** de cada conexão.

## 12. Atualizar para uma versão nova

```bash
cd /opt/inova-conecta-go-src
git fetch --tags
git checkout v1.3.0              # a versão nova
cd deploy
nano .env                         # VERSION=1.3.0
docker compose up -d --build inova-conecta
```

Só o serviço é recriado; banco e RabbitMQ continuam. As conexões voltam sozinhas, **sem
QR**, e o painel aberto se atualiza para a versão nova sozinho. Para voltar atrás, faça o
mesmo com a versão anterior.

### Da 1.1.0 para a 1.3.0

- **Usando este repositório:** os comandos acima também trazem o `docker-compose.yml` novo (com o volume dos backups) e o
  `rabbitmq.conf`. Para o RabbitMQ ler a configuração nova, rode também `docker compose restart rabbitmq` (uns 20 segundos).
- **Usando o seu Compose com a imagem do Docker Hub:** além da versão, acrescente o volume dos backups. Sem ele, recriar o
  contêiner apaga os backups:

  ```yaml
  services:
    inova-conecta:
      image: inovaweb/inova-conecta-go:1.3.0
      volumes:
        - backups:/backups
  volumes:
    backups:
  ```

- Nada é obrigatório no `.env`. Se sobrou uma linha `HEARTBEAT_URL`, pode apagar.
- Os eventos novos `Story` e `ViewOnce` vêm desligados: ligue na seção **Eventos** da conexão se o seu sistema usar.

## 13. Backup

O que importa está no banco: conexões e **chaves das sessões**. **Perder o banco =
parear todos os números de novo.**

A aba **Backup** do painel já faz um todo dia às 03:00. Para guardar também fora da VPS, ligue o S3 lá ou
baixe o arquivo. Por comando:

```bash
# backup (rode todo dia, por exemplo no cron, e copie para fora da VPS)
docker exec inova_conecta_postgres pg_dump -U conecta -d conecta -Fc > conecta-$(date +%F).dump
```

Guarde junto, num cofre de senhas, a `TOKEN_ENCRYPTION_KEY`: sem ela o backup não serve.
Restauração e detalhes: [producao.md, Backup](producao.md#backup-e-restauração).

## 14. Problemas comuns

| Sintoma | O que fazer |
|---|---|
| `defina GLOBAL_API_KEY no .env` ao subir | faltou preencher o campo no `.env` (passo 5) |
| `port is already allocated` | a porta está em uso: troque `CONECTA_PORT` (ou `RABBITMQ_AMQP_PORT`) no `.env` |
| seu sistema para de receber eventos depois de entrarem mais conexões | limite de canais do RabbitMQ: veja [Configuração do RabbitMQ](producao.md#configuração-do-rabbitmq) (o Compose já vem com os valores certos) |
| RabbitMQ fica `starting` por mais de 2 minutos | `docker compose logs rabbitmq`; normalmente é pouca memória na VPS |
| `/health` responde `503` | o banco não respondeu: `docker compose logs postgres` |
| painel abre mas não entra | confira a **URL da API** (sem `/painel/`) e a `GLOBAL_API_KEY` |
| QR expira sem ler | são 4 QR (uns 2 minutos); peça **Conectar** de novo |
| conexão cai e volta toda hora | aba **Diagnóstico** da conexão: mostra o motivo e o que fazer |
| seu sistema não recebe os eventos | aba **Diagnóstico** da conexão: "webhook respondendo" e "RabbitMQ"; e o botão **Testar webhook**. "Endereço interno bloqueado": libere o IP do webhook na aba **Segurança** > **Endereços internos** |
| o serviço não sobe: `GLOBAL_API_KEY ... pelo menos 32 caracteres` | gere uma chave maior (`openssl rand -hex 32`), troque no `.env` e no seu sistema |
| o serviço fica reiniciando e o log mostra endereço ou porta inválida do banco ou do RabbitMQ | alguma senha tem `/` ou outro símbolo. Gere novas com `openssl rand -hex 32` e troque [como mostrado abaixo](#trocar-uma-senha-que-tem-símbolos) |
| a API responde `429` (muitas tentativas) | o IP errou a chave várias vezes: corrija a chave e desbloqueie na aba **Segurança** |
| errei a `TOKEN_ENCRYPTION_KEY` | volte a chave antiga; com outra chave, as conexões precisam ser criadas de novo |

Uma IA (Claude ou outra) também pode diagnosticar pelo **MCP**: ligue na aba **Servidor**
do painel, gere a **chave do MCP** lá (a chave global não vale no MCP) e siga as instruções.

Tudo sobre chaves, bloqueio de IP, endereços internos e HTTPS, com problemas e soluções, está no
[guia de segurança](seguranca.md).

### Trocar uma senha que tem símbolos

O banco e o RabbitMQ guardam a senha da primeira subida, então trocar só o `.env` não basta.
Coloque as senhas novas no `.env` e rode, na pasta `deploy/` (nada se perde):

```bash
docker exec inova_conecta_postgres psql -U conecta -d conecta -c "ALTER USER conecta PASSWORD 'NOVA_SENHA_POSTGRES'"
docker exec inova_conecta_rabbitmq rabbitmqctl change_password conecta 'NOVA_SENHA_RABBITMQ'
docker compose up -d
```

Não troque a `TOKEN_ENCRYPTION_KEY`: ela pode ter símbolos, porque não entra em endereço.

## 15. Sem o Compose: só o contêiner do serviço

Se você já tem Postgres (e, se quiser, RabbitMQ) em outro lugar, dá para subir só o
serviço:

```bash
cd /opt/inova-conecta-go-src
docker build --build-arg VERSION=1.3.0 -t inova-conecta-go:1.3.0 .

docker run -d --name inova_conecta_go --restart unless-stopped -p 8095:8095 \
  -e DATABASE_URL="postgres://usuario:senha@host-do-banco:5432/conecta?sslmode=disable" \
  -e GLOBAL_API_KEY="<chave gerada>" \
  -e TOKEN_ENCRYPTION_KEY="<chave gerada>" \
  -e AMQP_URL="amqp://usuario:senha@host-do-rabbit:5672/" \
  inova-conecta-go:1.3.0
```

Sem `AMQP_URL`, os eventos vão só por webhook. A lista completa de variáveis está em
[api.md, seção 2](api.md#2-configuração).
