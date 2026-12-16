# Inova Conecta Go em produção

**[English](../production.md)** · **Português (Brasil)**

Este guia sobe o serviço numa VPS com Docker, mostra como acompanhar se está tudo
bem e como trocar a Evolution Go pelo Inova Conecta Go.

> **Instalando pela primeira vez?** Comece pelo [tutorial passo a passo](docker.md).

## Sumário

1. [O que sobe](#o-que-sobe)
2. [Instalar](#instalar)
3. [Firewall](#firewall)
4. [Atualizar a versão](#atualizar-a-versão)
5. [Backup e restauração](#backup-e-restauração)
6. [Métricas](#métricas)
7. [Logs](#logs)
8. [Memória e CPU](#memória-e-cpu)
9. [Trocar a Evolution Go pelo Inova Conecta Go](#trocar-a-evolution-go-pelo-inova-conecta-go)

---

## O que sobe

Arquivos na pasta `deploy/`:

| Arquivo | Para quê |
|---|---|
| `docker-compose.yml` | Os três serviços abaixo, com verificação de saúde, limite de memória e logs rotativos |
| `.env.example` | Modelo das variáveis. Copie para `.env` e preencha (o `.env` nunca vai para o git) |
| `rabbitmq.conf` | Limites de memória e disco do RabbitMQ |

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
openssl rand -base64 32
```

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
porta do serviço.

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
git pull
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
| `inova_conecta_status_changes_total{status}` | contador | Mudanças de status (`reconnecting` = quedas) |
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

## Trocar a Evolution Go pelo Inova Conecta Go

O Inova Conecta Go responde nas mesmas rotas e publica os mesmos eventos da
Evolution Go. Para o sistema que consome a API, a troca é mudar **endereço, chave
global e RabbitMQ**.

**Nome das filas:** o padrão é `descriptive` (`<empresa>.<conexão>.<id>.<evento>`).
Se o consumidor só lê o formato da Evolution Go (`<id>.<evento>`), use
`QUEUE_NAMING=classic`. No caso do InovaWeb, o braço lê os dois formatos a partir
da versão com a leitura dupla: **essa versão do braço precisa estar em produção antes**
de ligar o Inova Conecta Go com `descriptive`.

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
