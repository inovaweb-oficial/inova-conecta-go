# Inova Conecta Go em produção

**[English](../production.md)** · **Português (Brasil)**

Este guia sobe o serviço numa VPS com Docker, mostra como acompanhar se está tudo
bem e como trocar a Evolution Go pelo Inova Conecta Go.

> **Instalando pela primeira vez?** Comece pelo [tutorial passo a passo](docker.md).

## Sumário

1. [O que sobe](#o-que-sobe)
2. [Instalar](#instalar)
3. [HTTPS com proxy reverso](#https-com-proxy-reverso)
4. [Firewall](#firewall)
5. [Atualizar a versão](#atualizar-a-versão)
6. [Backup e restauração](#backup-e-restauração)
7. [Métricas](#métricas)
8. [Logs](#logs)
9. [Memória e CPU](#memória-e-cpu)
10. [Configuração do RabbitMQ](#configuração-do-rabbitmq)
11. [Trocar a Evolution Go pelo Inova Conecta Go](#trocar-a-evolution-go-pelo-inova-conecta-go)

---

## O que sobe

Arquivos na pasta `deploy/`:

| Arquivo | Para quê |
|---|---|
| `docker-compose.yml` | Os três serviços abaixo, com verificação de saúde, limite de memória e logs rotativos |
| `.env.example` | Modelo das variáveis. Copie para `.env` e preencha (o `.env` nunca vai para o git) |
| `rabbitmq.conf` | Limites do RabbitMQ: memória, disco, canais e conexões. Veja [Configuração do RabbitMQ](#configuração-do-rabbitmq) |

| Serviço | Imagem | Porta | Observação |
|---|---|---|---|
| `inova-conecta` | construída do código (`Dockerfile`) | `8095` (API, painel e MCP) | Sobe só depois que o banco e o RabbitMQ estiverem saudáveis |
| `postgres` | `postgres:19.0-alpine3.25` | nenhuma publicada | Só o serviço fala com ele, pela rede interna |
| `rabbitmq` | `rabbitmq:4.4.1-management-alpine` | `5672` (filas) e `15672` (gerenciamento) | Só nesta máquina por padrão. Veja [Firewall](#firewall) |

Todas as imagens têm **versão exata**: atualizar é uma decisão, nunca uma surpresa
num reinício.

## Instalar

Requisitos: Docker 24+ com o plugin `docker compose`.

```bash
git clone <repositório> /opt/inova-conecta-go-src
cd /opt/inova-conecta-go-src/deploy
cp .env.example .env
```

Preencha o `.env`. Gere cada chave assim (uma diferente para cada campo):

```bash
openssl rand -hex 32
```

> [!IMPORTANT]
> Use `-hex`, e não `-base64`. As senhas do PostgreSQL e do RabbitMQ entram dentro de um
> endereço de conexão, e o Base64 pode gerar uma `/`, que quebra esse endereço: o serviço não
> sobe. Se criar a senha à mão, use só letras e números.

| Campo | Observação |
|---|---|
| `GLOBAL_API_KEY` | Acesso total à API. É a chave que o sistema de atendimento usa |
| `TOKEN_ENCRYPTION_KEY` | Criptografa a chave de cada conexão no banco. **Não troque depois de usar** |
| `POSTGRES_PASSWORD`, `RABBITMQ_PASSWORD` | Senhas internas |
| `METRICS_KEY` | Opcional: abre só `/metrics`, para o Prometheus |
| `CONECTA_PORT` | Porta da API no servidor. Se a Evolution Go estiver na mesma máquina, use outra |
| `DATA_DIR` | Onde ficam os dados do banco e do RabbitMQ (padrão `/opt/inova-conecta-go`) |

Suba:

```bash
docker compose up -d --build
docker compose ps          # os três devem ficar "healthy"
curl http://localhost:8095/health
# {"database":"ok","status":"ok","version":"..."}
```

A primeira subida do RabbitMQ leva cerca de 40 s; o serviço espera por ele.
As tabelas do banco são criadas sozinhas. O painel fica em
`http://<servidor>:8095/painel/` (entre com a URL e a `GLOBAL_API_KEY`).

Para HTTPS, coloque um proxy na frente (nginx, Caddy, HAProxy) apontando para a
porta do serviço. Veja [HTTPS com proxy reverso](#https-com-proxy-reverso).

## HTTPS com proxy reverso

O serviço sempre atende em HTTP simples na própria porta (padrão `8095`), no mesmo
padrão da Evolution Go. O Compose não muda. O HTTPS fica com um proxy reverso na
frente, que guarda o certificado e repassa para `127.0.0.1:8095`.

> [!WARNING]
> Em produção, a porta `8095` **não** pode ficar acessível pela internet sem HTTPS.
> O login do painel e toda chamada da API mandam a chave no cabeçalho: em HTTP simples,
> qualquer um no caminho consegue ler. Faça uma das duas:
>
> - **Proxy na mesma máquina:** coloque `CONECTA_BIND=127.0.0.1` no `deploy/.env` e rode
>   `docker compose up -d` de novo. A porta passa a responder só localmente, para o proxy.
> - **Proxy em outra máquina:** libere a `8095` no firewall **só** para o IP do proxy
>   (veja [Firewall](#firewall)).

Antes de começar: aponte o domínio para o servidor (registro **A** no seu DNS) e libere
as portas `80` e `443`. Os exemplos usam `api.seudominio.com`; troque pelo seu domínio.

### Opção A: Caddy (certificado automático)

O Caddy tira e renova sozinho o certificado do Let's Encrypt. `Caddyfile` completo:

```caddyfile
api.seudominio.com {
    reverse_proxy 127.0.0.1:8095
}
```

Para rodar:

```bash
apt-get install -y caddy
# salve o bloco acima em /etc/caddy/Caddyfile
systemctl reload caddy
```

O Caddy já repassa o canal em tempo real (SSE), as requisições demoradas e os envios
grandes sem ajuste nenhum.

### Opção B: Nginx + Certbot

Bloco completo, por exemplo em `/etc/nginx/sites-available/inova-conecta`:

```nginx
server {
    listen 80;
    server_name api.seudominio.com;

    # envio de mídia de até 100 MB
    client_max_body_size 110m;

    location / {
        proxy_pass http://127.0.0.1:8095;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 300s;
        proxy_send_timeout 300s;
    }

    # canal em tempo real do painel (Server-Sent Events)
    location /server/events {
        proxy_pass http://127.0.0.1:8095;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_buffering off;
        proxy_read_timeout 300s;
    }
}
```

Ative e tire o certificado (o Certbot acrescenta a parte da `443` e a renovação):

```bash
apt-get install -y nginx certbot python3-certbot-nginx
ln -s /etc/nginx/sites-available/inova-conecta /etc/nginx/sites-enabled/
nginx -t && systemctl reload nginx
certbot --nginx -d api.seudominio.com
```

### Traefik

Com o Traefik, coloque labels no serviço num Compose complementar seu (o Compose oficial
fica como está): um router com ``Host(`api.seudominio.com`)``, `entrypoints=websecure`,
`tls.certresolver=<seu resolver>` e `loadbalancer.server.port=8095`. O SSE funciona sem
ajuste.

### Depois do HTTPS

- Abra o painel em `https://api.seudominio.com/painel/` e entre com esse endereço.
- Aponte o sistema consumidor (e o cliente MCP) para `https://api.seudominio.com`.
- Painel hospedado em **outro domínio**: libere esse domínio em `CORS_ORIGINS`.
- Se o proxy estiver em outra máquina ou rede, preencha `TRUSTED_PROXIES` com o IP dele
  para o serviço enxergar o IP real do cliente (veja
  [docs/api.md, Configuração](api.md#2-configuração)). O limite de tentativas erradas usa
  esse IP.

## Firewall

| Porta | Quem precisa | Recomendação |
|---|---|---|
| `8095` (ou `CONECTA_PORT`) | o sistema que usa a API; você, para o painel | Liberar só para os IPs desse sistema (ou só pelo proxy HTTPS) |
| `5672` (RabbitMQ) | quem consome as filas | Se for outra máquina: `RABBITMQ_BIND=0.0.0.0` e liberar **só o IP dela** |
| `15672` (gerenciamento do RabbitMQ) | quem lista/limpa filas pela API de gerenciamento | Mesmo cuidado da `5672`. Nunca aberta para a internet |
| `5432` (Postgres) | ninguém de fora | Não é publicada |

Exemplo com UFW, liberando o RabbitMQ só para o servidor que consome os eventos:

```bash
ufw allow from <IP-do-consumidor> to any port 5672 proto tcp
ufw allow from <IP-do-consumidor> to any port 15672 proto tcp
```

> O Docker publica portas por fora das regras comuns do UFW. Por isso o padrão
> do Compose é `127.0.0.1`: só abra para `0.0.0.0` junto com a regra do firewall
> (ou com o firewall do provedor da VPS).

## Atualizar a versão

```bash
cd /opt/inova-conecta-go-src
git fetch --tags
git checkout v<nova versão>
cd deploy
# no .env: VERSION=<nova versão>
docker compose up -d --build inova-conecta
```

Só o serviço é recriado; banco e RabbitMQ continuam. Na parada, o serviço fecha a
API e desliga as conexões **sem sair do aparelho** (leva 1 a 2 s). Na subida, todas
voltam sozinhas, sem QR. Os eventos que chegarem nesse meio tempo ficam no próprio
celular e são entregues quando a conexão volta.

Para voltar atrás: `VERSION=<versão anterior>` e o mesmo comando. As mudanças no
banco são sempre aditivas, e a versão anterior continua lendo.

## Backup e restauração

O que importa está no Postgres: conexões, chaves das sessões e a fila de saída dos
eventos. **Perder o banco = parear todos os números de novo.**

### Pelo painel (recomendado)

A aba **Backup** faz uma cópia todo dia às 03:00 com as conexões no ar, guarda 7 diários e 4 semanais e pode mandar também
para um armazenamento compatível com S3 (AWS, RustFS, MinIO, R2). Prefira um S3 em **outro** servidor: a cópia que está na
mesma VPS se perde com ela.

- **Guarde a `TOKEN_ENCRYPTION_KEY` num cofre de senhas.** O arquivo é criptografado com ela; sem ela o backup não serve.
- Os arquivos ficam no volume `inova_conecta_backups` (`/backups` no contêiner). Se o seu `docker-compose.yml` é de antes da
  1.3.0, atualize: sem o volume, recriar o contêiner apaga os backups (a aba avisa).
- **Restaurar:** aba Backup, **Restaurar** num item ou **Restaurar um arquivo**. Antes é feita uma cópia do que há agora, e o
  serviço reinicia. A versão precisa ser a que fez o backup: restaure e depois atualize.

### Trocar de servidor sem ler os QR de novo

1. Instale o Inova Conecta Go no servidor novo, **na mesma versão**, e abra o painel dele.
2. No antigo, aba Backup, **Parar conexões e baixar**. Elas ficam paradas lá, mesmo reiniciando.
3. No novo, **Restaurar um arquivo**, e informe a `TOKEN_ENCRYPTION_KEY` do servidor **antigo** quando pedir. O novo continua com as chaves dele.
4. As conexões voltam sozinhas no novo. Aponte para ele o domínio e os sistemas que usam a API.
5. Desligue o antigo. Desistiu **antes** do passo 3? **Retomar** no antigo.

> Nunca abra as mesmas conexões nos dois servidores: o WhatsApp derruba as sessões e pode ser preciso parear de novo.

Atrás do Nginx, um backup grande precisa de um `client_max_body_size` maior (o exemplo acima usa 110 MB).

### Pela linha de comando

```bash
# backup (comprimido, com data no nome)
docker exec inova_conecta_postgres pg_dump -U conecta -d conecta -Fc > conecta-$(date +%F).dump

# restaurar (serviço parado)
docker compose stop inova-conecta
docker exec -i inova_conecta_postgres pg_restore -U conecta -d conecta --clean --if-exists < conecta-AAAA-MM-DD.dump
docker compose start inova-conecta
```

Guarde os backups fora da VPS. O `TOKEN_ENCRYPTION_KEY` precisa ser o mesmo do
backup (sem ele, as chaves das conexões ficam ilegíveis): guarde-o junto, num cofre
de senhas.

O RabbitMQ não precisa de backup: o que estiver nele já foi entregue ao serviço, e
o que não chegou ao RabbitMQ espera na fila de saída do Postgres.

## Métricas

`GET /metrics` responde no formato de texto do Prometheus. Abre com a
`GLOBAL_API_KEY` ou com a `METRICS_KEY` (que não abre mais nada).

| Métrica | Tipo | O que mostra |
|---|---|---|
| `inova_conecta_info{version,go}` | valor | Versão do serviço e do Go |
| `inova_conecta_uptime_seconds` | valor | Tempo no ar |
| `inova_conecta_instances_total` | valor | Conexões cadastradas |
| `inova_conecta_instances_online` | valor | Conexões no ar agora |
| `inova_conecta_instances{status}` | valor | Conexões por status gravado |
| `inova_conecta_rabbitmq_connected` | valor | `1` = ligado ao RabbitMQ (conferido a cada 30 s) |
| `inova_conecta_outbox_pending{target}` | valor | Eventos parados esperando o destino voltar |
| `inova_conecta_events_total{event}` | contador | Eventos publicados, por tipo |
| `inova_conecta_deliveries_total{target,result}` | contador | Entregas no RabbitMQ/webhook (`ok`/`error`) |
| `inova_conecta_deliveries_dropped_total{target}` | contador | Eventos descartados por ficarem velhos demais |
| `inova_conecta_messages_sent_total{result}` | contador | Mensagens enviadas pela API |
| `inova_conecta_status_changes_total{status}` | contador | Mudanças de status (`reconnecting` = quedas, inclusive as rápidas, que voltam em segundos) |
| `inova_conecta_queues_deleted_total` | contador | Filas do RabbitMQ apagadas junto com conexões apagadas |
| `inova_conecta_memory_heap_bytes`, `_memory_sys_bytes`, `_goroutines` | valor | Memória e trabalho do Go |
| `inova_conecta_queue_max_length` | valor | Limite de mensagens por fila do RabbitMQ (só aparece com limite ligado) |
| `inova_conecta_queues_at_limit` | valor | Filas no limite, descartando as mensagens mais antigas |
| `inova_conecta_panics_total{task}` | contador | Erros inesperados contidos numa tarefa (a conexão segue no ar) |
| `inova_conecta_history_messages_total` | contador | Mensagens antigas mandadas na importação de conversas |

Os contadores zeram quando o serviço reinicia (o Prometheus trata isso sozinho).

Coleta no Prometheus:

```yaml
scrape_configs:
  - job_name: inova-conecta
    scrape_interval: 30s
    authorization:
      credentials: <METRICS_KEY>
    static_configs:
      - targets: ["<servidor>:8095"]
```

Alertas que valem a pena:

| Alerta | Regra |
|---|---|
| RabbitMQ fora | `inova_conecta_rabbitmq_connected == 0` por 2 min |
| Eventos parados | `sum(inova_conecta_outbox_pending) > 0` por 5 min |
| Conexões caindo | `increase(inova_conecta_status_changes_total{status="reconnecting"}[15m]) > 10` |
| Envio falhando | `increase(inova_conecta_messages_sent_total{result="error"}[10m]) > 20` |
| Serviço fora | `up{job="inova-conecta"} == 0` por 1 min |
| Fila descartando | `inova_conecta_queues_at_limit > 0` por 5 min (consumidor parado ou lento) |
| Erro inesperado | `increase(inova_conecta_panics_total[15m]) > 0` |

Sem Prometheus, o mesmo diagnóstico está no painel (Início, Logs e Diagnóstico de
cada conexão) e em `GET /server/status`.

## Logs

```bash
docker logs -f inova_conecta_go             # acompanhar
docker logs --since 1h inova_conecta_go     # última hora
```

- **Leves por padrão:** `LOG_LEVEL=info` registra o que muda (conexão caiu/voltou,
  entrega falhou, configuração alterada). Mensagens não aparecem no log.
- **Sem segredos:** chaves, senhas e tokens são mascarados antes de gravar.
- **`LOG_FORMAT=json`** para mandar a um coletor (Loki, etc.).
- **Rotação:** cada contêiner guarda até 6 arquivos de 50 MB (`json-file`).
- **Para investigar um problema:** `LOG_LEVEL=debug` por pouco tempo. A biblioteca
  de conexão tem o próprio nível (`LIB_LOG_LEVEL`), muito falante em `debug`.
- **Avisos inofensivos da biblioteca ficam escondidos** (recado vazio de um contato, contato que trocou de
  celular, status/story que não abriu). Só aparecem com `LOG_LEVEL=debug` e `LIB_LOG_LEVEL=debug`.
- **Mensagem que chegou sem conteúdo:** o serviço pede de novo ao remetente e ao celular da conta. O log diz
  depois se ela foi recuperada (`INFO`) ou não em 2 minutos (`WARN`), com contato e horário: no segundo
  caso, confira a mensagem no celular.
- **Ajustes das conversas fora de sincronia** (fixar, arquivar, silenciar): o serviço baixa tudo de novo e, se
  ainda não bater, pede uma cópia ao celular, no máximo uma vez a cada 6 horas. Envio e recebimento não são afetados.
- Os últimos 2.000 registros também ficam em memória: aba **Logs** do painel e
  `GET /logs` (com filtro por conexão, nível e texto).

## Memória e CPU

| Serviço | Limite padrão | Em uso (parado, sem conexões) |
|---|---|---|
| `inova-conecta` | 2 GB (`CONECTA_MEMORY`) | ~10 MB |
| `postgres` | 1 GB (`POSTGRES_MEMORY`) | ~50 MB |
| `rabbitmq` | 1 GB (`RABBITMQ_MEMORY`) | ~110 MB |

- Cada conexão no ar usa poucos MB. Mídias grandes (até `MEDIA_MAX_MB`) passam pela
  memória durante o envio.
- `GOMEMLIMIT` (`CONECTA_GOMEMLIMIT`, padrão `1800MiB`) faz o Go liberar memória
  antes de chegar no limite do contêiner. Mantenha uns 10% abaixo de `CONECTA_MEMORY`.
- O RabbitMQ para de aceitar mensagens ao usar 60% do limite dele ou com menos de
  2 GB de disco livre (`rabbitmq.conf`). Nesse caso, os eventos esperam na fila de
  saída do serviço, sem perda.

## Configuração do RabbitMQ

> [!IMPORTANT]
> O `deploy/rabbitmq.conf` do Compose já vem com estes valores. **Se você usa o seu próprio
> RabbitMQ, ou um Compose sem esse arquivo (como o exemplo do Docker Hub), aplique-os você mesmo.**
> Sem eles, tudo funciona no começo e quebra quando o número de conexões cresce.

### Valores

| Configuração | Use | Padrão do RabbitMQ 4.4 | Por quê |
|---|---|---|---|
| `max_channels_per_connection` | `2048` | `256` | Consumidores como o InovaWeb abrem **um canal por fila** numa única conexão, e cada conexão tem umas 10 filas. Com o padrão, o consumidor para de abrir filas perto de **25 conexões** e deixa de receber os eventos. |
| `max_connections` | `20000` | sem limite | Teto contra um cliente preso em reconexão, bem acima do uso normal. |
| `tcp_listen_options.backlog` | `4096` | `128` | Muitos consumidores reconectando juntos (depois de um reinício) não são recusados. |
| `vm_memory_high_watermark.relative` | `0.6` | `0.6` | Para de aceitar mensagens ao usar 60% do limite de memória, em vez de cair. Os eventos esperam na fila de saída do serviço, sem perda. |
| `total_memory_available_override_value` | igual ao `RABBITMQ_MEMORY` (`1GB`) | a máquina inteira | **O RabbitMQ não enxerga o limite de memória do contêiner.** Sem esta linha, os 60% acima são calculados sobre o servidor inteiro: o Docker mata o RabbitMQ no limite do contêiner antes de o alarme proteger. |
| `disk_free_limit.absolute` | `2GB` | `50MB` | Para de aceitar mensagens antes de o disco encher. |

Copie de [`deploy/rabbitmq.conf`](../../deploy/rabbitmq.conf).

### Limite de memória

- **Sempre dê um limite de memória ao contêiner do RabbitMQ** (`RABBITMQ_MEMORY`), para ele não sufocar o banco.
- **Informe esse limite ao RabbitMQ** com `total_memory_available_override_value` no `rabbitmq.conf`,
  com o mesmo valor. O RabbitMQ não lê o limite do contêiner: num teste com contêiner de 4 GB num
  servidor de 16 GB, o alarme ficou em 10 GB, ou seja, nunca dispararia.
- `RABBITMQ_MEMORY` vem com `1g`, suficiente para dezenas de conexões. Com muitas conexões, ou com
  um consumidor que pode ficar horas fora (as mensagens se acumulam nas filas), use `4g` e
  `total_memory_available_override_value = 4GB`.
- Para conferir: `docker exec inova_conecta_rabbitmq rabbitmqctl -q status | grep -i "high watermark"`
  deve mostrar 60% do seu limite (`0.6 gb` para 1 GB, `2.4 gb` para 4 GB).

### Um usuário para cada consumidor

O Compose cria um usuário (`RABBITMQ_USER`), usado pelo próprio serviço. **Não compartilhe.**
Crie um usuário para cada sistema que consome as filas e outro para as pessoas:

```bash
for u in meu-sistema eu; do
  P=$(openssl rand -hex 32)
  docker exec inova_conecta_rabbitmq rabbitmqctl add_user "$u" "$P" >/dev/null
  docker exec inova_conecta_rabbitmq rabbitmqctl set_permissions -p / "$u" ".*" ".*" ".*" >/dev/null
  echo "$u: $P"     # guarde num cofre de senhas
done
docker exec inova_conecta_rabbitmq rabbitmqctl set_user_tags meu-sistema management
docker exec inova_conecta_rabbitmq rabbitmqctl set_user_tags eu administrator
```

- Assim, trocar a senha ou os limites do usuário de uma pessoa nunca derruba o serviço nem o
  consumidor.
- Usuário novo **sem permissão** no vhost `/` entra na página de gerenciamento, mas toda conexão é
  recusada (`ACCESS_REFUSED`). A linha `set_permissions` acima evita isso.
- `management` deixa o consumidor usar a API de gerenciamento (porta `15672`) para listar as filas;
  `administrator` é só para pessoas.
- Gere as senhas com `openssl rand -hex 32`: uma `/` quebra o endereço `amqp://`.

### Conferir e aplicar

```bash
# valores em vigor (esperado: 2048, 20000 e 4096)
docker exec inova_conecta_rabbitmq rabbitmqctl -q environment | grep -E "channel_max|connection_max|backlog"

# depois de editar o rabbitmq.conf: reinicie só o RabbitMQ (uns 20 segundos)
docker compose restart rabbitmq
```

Durante o reinício, o serviço guarda os eventos na fila de saída e envia quando o RabbitMQ volta.
Os consumidores precisam reconectar sozinhos (o InovaWeb reconecta).

### Sintomas

| O que aparece | Causa | Solução |
|---|---|---|
| O consumidor para de receber eventos depois de entrarem mais conexões; o log cita `channel_max` | limite de canais por conexão | `max_channels_per_connection = 2048` e reiniciar o RabbitMQ |
| `ACCESS_REFUSED` ou "login recusado" | senha errada, ou usuário sem permissão no vhost `/` | `set_permissions` (acima); confira a senha no endereço `amqp://` |
| Conexões no estado `blocked`; eventos esperando na fila de saída | alarme de memória ou de disco | aumente `RABBITMQ_MEMORY` ou libere disco; confira se o consumidor está lendo |
| O serviço não sobe, endereço ou porta inválida do RabbitMQ | senha com `/` ou outro símbolo | gere com `openssl rand -hex 32` |

## Trocar a Evolution Go pelo Inova Conecta Go

O Inova Conecta Go responde nas mesmas rotas e publica os mesmos eventos da
Evolution Go. Para o sistema que consome a API, a troca é mudar **endereço, chave
global e RabbitMQ**.

**Nome das filas:** o padrão é `descriptive` (`<empresa>.<conexão>.<id>.<evento>`).
Se o consumidor só lê o formato da Evolution Go (`<id>.<evento>`), use
`QUEUE_NAMING=classic`. No caso do InovaWeb, o braço lê os dois formatos a partir
da versão com a leitura dupla: **essa versão do braço precisa estar em produção antes**
de ligar o Inova Conecta Go com `descriptive`.

**Webhook na rede interna:** se o sistema consumidor recebe o webhook na mesma máquina ou numa
rede privada (ex.: o braço do InovaWeb em `http://10.0.0.12:8090/...`), funciona com a configuração padrão (a proteção de
endereços internos vem desligada). Em produção, **ligue a proteção** no painel, aba **Segurança** >
**Endereços internos**, depois de liberar esse IP ou rede lá (vale sem reiniciar; `OUTBOUND_PROTECTION` e
`OUTBOUND_ALLOW_NETWORKS` podem dar os valores iniciais). Com a proteção ligada e o IP não liberado, o
webhook é bloqueado como endereço interno e os eventos ficam esperando na fila de saída. Inclua também o IP do sistema consumidor em **IPs que nunca são bloqueados**,
para uma chave errada durante a troca não bloqueá-lo. Veja o [guia de segurança](seguranca.md).

### O que saber antes

- **As sessões não passam de um serviço para o outro.** Cada número pareia de novo
  (QR ou código) no Inova Conecta Go.
- **Os dois podem ficar ligados ao mesmo número.** Cada um aparece como um aparelho
  em "Aparelhos conectados" (o celular aceita até 4). Se a Evolution Go ficar
  **parada** (sem sair do aparelho), dá para voltar para ela sem novo QR, desde que
  seja em poucos dias.
- **Se o sistema consumidor só aceita um servidor** (um endereço e um RabbitMQ para
  tudo), a troca é de todas as conexões de uma vez. Para trocar uma por uma, o
  consumidor precisa aceitar um servidor por conexão.

### Roteiro

1. **Subir em paralelo.** Inova Conecta Go em outra porta (ou outra VPS), com o
   próprio RabbitMQ. A Evolution Go continua atendendo.
2. **Testar sem clientes.** Uma instalação de teste do sistema consumidor apontada
   para o Inova Conecta Go, com um número de teste: receber e enviar texto, mídia,
   botões; desconectar e reconectar; reiniciar o contêiner.
3. **Acompanhar 1 ou 2 dias** pelo painel e por `/metrics`: quedas, eventos
   parados, erros de envio.
4. **Janela de troca** (horário de pouco movimento, clientes avisados):
   1. no sistema consumidor, trocar endereço, chave global e RabbitMQ para os do
      Inova Conecta Go;
   2. criar as conexões e parear cada número;
   3. conferir mensagens chegando em cada uma;
   4. **parar** o contêiner da Evolution Go (`docker stop`), **sem** desconectar os
      números.
5. **Voltar atrás, se preciso:** ligar a Evolution Go e devolver a configuração
   antiga no sistema consumidor. As sessões dela ainda valem.
6. **Depois de 1 a 2 semanas sem problemas:** remover a Evolution Go do celular
   ("Aparelhos conectados") e desligar de vez.
