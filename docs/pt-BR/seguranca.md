# Guia de segurança

**[English](../security.md)** · **Português (Brasil)**

Tudo o que protege uma instalação do Inova Conecta Go, como configurar e como resolver os
problemas comuns sozinho. As rotas estão em [api.md](api.md); a instalação, em
[docker.md](docker.md) e [producao.md](producao.md).

## Sumário

1. [Lista para produção](#1-lista-para-produção)
2. [Chaves](#2-chaves)
3. [Limite de tentativas (bloqueio de IP)](#3-limite-de-tentativas-bloqueio-de-ip)
4. [Proteção de endereços internos (SSRF)](#4-proteção-de-endereços-internos-ssrf)
5. [Chave do MCP](#5-chave-do-mcp)
6. [HTTPS e o IP real do cliente](#6-https-e-o-ip-real-do-cliente)
7. [Mensagens de erro e cabeçalhos do painel](#7-mensagens-de-erro-e-cabeçalhos-do-painel)
8. [Problemas e soluções](#8-problemas-e-soluções)
9. [O que mudou nesta versão](#9-o-que-mudou-nesta-versão)

---

## 1. Lista para produção

| | O que fazer | Onde |
|---|---|---|
| 1 | `GLOBAL_API_KEY` com **pelo menos 32 caracteres** (`openssl rand -hex 32`) | `.env` |
| 2 | **HTTPS** na frente do serviço; porta `8095` fechada para a internet | [producao.md](producao.md#https-com-proxy-reverso) |
| 3 | Atrás de proxy: `TRUSTED_PROXIES` com o IP do proxy | `.env` |
| 4 | Ligar a **proteção de endereços internos**, liberando antes o IP do webhook se ele estiver na rede interna | painel, aba **Segurança** |
| 5 | Servidor do seu sistema em **IPs que nunca são bloqueados** | painel, aba **Segurança** |
| 6 | MCP só se for usar, com a **chave do MCP** (nunca a global) | painel, aba **Servidor** |

---

## 2. Chaves

| Chave | De onde vem | O que abre |
|---|---|---|
| **Global** (`GLOBAL_API_KEY`) | `.env`, mínimo de **32 caracteres** | a API inteira e o painel. **Não** o MCP. |
| **Da conexão** | criada com a conexão (painel ou API) | só aquela conexão, na API e no MCP |
| **Do MCP** | gerada no painel, aba **Servidor** | o MCP com acesso total; revogável sem reiniciar |
| **De métricas** (`METRICS_KEY`, opcional) | `.env` | só `GET /metrics` |

- A chave vai no cabeçalho `apikey` (ou `Authorization: Bearer <chave>`).
- O serviço **não sobe** com chave global menor que 32 caracteres; o log avisa e mostra como gerar.
- As chaves das conexões ficam como hash e cópia criptografada; a do MCP só como hash (aparece uma
  vez, ao gerar).
- Trocar a chave global: mude no `.env`, reinicie o serviço e atualize todos os sistemas que usam.
  Trocar a chave de uma conexão: painel, conexão > **Visão geral** > **Gerar nova chave**.

---

## 3. Limite de tentativas (bloqueio de IP)

Toda **chave errada** conta contra o IP que mandou, em toda rota que pede chave: API própria, API no
formato Evolution, MCP e `/metrics`. Pedido **sem** chave não conta.

Quando um IP chega ao limite em **1 minuto**, ele fica **bloqueado** por um tempo: toda chamada dele
responde **`429`** com o cabeçalho `Retry-After` (segundos que faltam), **mesmo com a chave certa**.

| Configuração | Padrão | Faixa |
|---|---|---|
| Chaves erradas em 1 minuto que bloqueiam | **10** | 0 a 1000 (**0 desliga o bloqueio**) |
| Tempo de bloqueio | **15 minutos** | 1 minuto a 7 dias |
| IPs que nunca são bloqueados | nenhum | IPs ou redes (CIDR) |

### A aba Segurança

Painel > **Segurança**:

- **IPs bloqueados agora:** IP, motivo (quantas chaves erradas e em qual rota), desde quando e até
  quando, e o botão **Desbloquear**. Desbloquear vale na hora.
- **Regra de bloqueio:** número de tentativas e tempo de bloqueio (botões 2 min, 10 min, 15 min, 1 hora,
  ou digite qualquer valor). **Salvar regras** aplica na hora, sem reiniciar.
- **IPs que nunca são bloqueados:** um por linha. Coloque aqui o servidor do sistema que usa a API, para
  uma chave errada do lado dele nunca derrubá-lo. Incluir um IP bloqueado nesta lista solta ele na hora.
- **Seu IP, visto pelo servidor**, com o botão **Nunca bloquear este IP**.

Bom saber:

- Os bloqueios ficam em memória: **reiniciar o serviço limpa todos**. As regras e a lista de liberados
  ficam no banco.
- Um IP bloqueado ainda abre o painel e o `/health`, mas as chamadas à API dele recebem `429`. Se **o seu
  próprio navegador** for bloqueado, desbloqueie por outro IP (outra rede, celular) ou espere o tempo passar.
- Pela API: `GET /server/security`, `PUT /server/security` (`maxFailures`, `blockSeconds`, `allowIPs`) e
  `DELETE /server/security/blocked/{ip}`, todas com a chave global.

---

## 4. Proteção de endereços internos (SSRF)

Alguns recursos fazem **o servidor** buscar um endereço que vem pela API: mídia por URL (`/send/media`,
figurinha, imagens de botões e carrossel), prévia de link, foto de perfil e o **webhook** (inclusive o
**Testar webhook** e o item do diagnóstico). Sem proteção, quem tem uma chave poderia apontar para a rede
interna (ex.: `http://169.254.169.254`, os dados da nuvem, ou `http://127.0.0.1:15672`, a administração do
RabbitMQ) e receber o conteúdo de volta como mensagem.

**A proteção vem DESLIGADA numa instalação nova**, para tudo funcionar de primeira, inclusive webhook na
mesma máquina ou numa rede privada. **Em produção, ligue.** Ligada, estes endereços são bloqueados: loopback
(`127.0.0.0/8`, `::1`), redes privadas (`10/8`, `172.16/12`, `192.168/16`, `fc00::/7`), link-local
(`169.254/16`, `fe80::/10`), CGNAT (`100.64/10`), multicast, faixas reservadas e de documentação, e NAT64. A
conferência é feita no IP já resolvido pelo DNS, antes de cada conexão, inclusive em **cada redirecionamento**.

### Ligar (recomendado em produção)

1. Painel > **Segurança** > **Endereços internos (SSRF)**. Desligada, o bloco mostra **desligada** com um
   aviso amarelo.
2. **Antes**, liste o que precisa continuar alcançável na rede interna, ex.: o sistema que recebe o seu
   webhook: em **IPs ou redes internas liberados**, um por linha, um IP (`10.0.0.12`) ou uma rede
   (`172.18.0.0/16`). Libere só o necessário. Clique em **Salvar redes liberadas**.
3. Clique em **Ligar a proteção**. O bloco mostra **protegido**. Vale **na hora, sem reiniciar**; conexões já
   abertas para um endereço que não está mais liberado são fechadas.
4. Em cada conexão com webhook, **Diagnóstico** > **Testar webhook** para conferir que continua chegando.

Para já subir protegido (ex.: instalação automatizada), use `OUTBOUND_PROTECTION=true` e, se precisar,
`OUTBOUND_ALLOW_NETWORKS` no `.env`. Os dois são só **valores iniciais**: depois de salvo no painel, vale o do
banco. `OUTBOUND_ALLOW_NETWORKS` inválido impede o serviço de subir, com a mensagem dizendo qual item está
errado.

### Desligar

O mesmo bloco tem **Desligar a proteção** (pede confirmação; o log registra um aviso). Desligada, o serviço
chama **qualquer** endereço.

Pela API: `PUT /server/security` com `outboundEnabled` (true/false) e `outboundAllow` (lista).

---

## 5. Chave do MCP

O MCP (`/mcp`) deixa uma IA operar o serviço. Ele tem **chave própria**, separada da chave global:

1. Painel > **Servidor** > ligue **Ligar o MCP**.
2. Em **Chave do MCP**, clique em **Gerar chave do MCP**. A chave (`icmcp_...`) aparece **uma única vez**:
   copie na hora.
3. Configure o cliente de IA com ela (o painel mostra o comando pronto para o Claude Code).

- **A chave global não vale no MCP** (`401` com a mensagem para usar a chave do MCP). Assim a chave que
  controla tudo fica fora das conversas com IA.
- A **chave de uma conexão** também vale no MCP, limitada àquela conexão.
- **Vazou?** **Gerar nova chave** (a antiga para na hora) ou **Revogar**. Nenhum dos dois reinicia o
  serviço nem afeta a API.
- As ações destrutivas continuam pedindo código de confirmação na conversa, e tudo fica registrado em
  **Ações da IA (MCP)** por 90 dias (quem chamou aparece como `chave do MCP`).

---

## 6. HTTPS e o IP real do cliente

O serviço fala HTTP puro na porta `8095`, como a Evolution Go. **Em produção, coloque um proxy reverso
com HTTPS na frente** e não deixe a `8095` aberta para a internet: a entrada no painel e toda chamada à
API levam a chave no cabeçalho, legível sem HTTPS. Exemplos prontos de Caddy, Nginx e Traefik em
[producao.md](producao.md#https-com-proxy-reverso).

Com proxy na frente, todo pedido chega com o **IP do proxy**. Configure `TRUSTED_PROXIES` com o IP (ou a
rede) do proxy para o serviço ler o IP real do cliente em `X-Forwarded-For` / `X-Real-IP`. Sem isso, um
bloqueio do limite de tentativas pegaria **todo mundo**. Esses cabeçalhos só valem quando a conexão vem de
um proxy da lista, então um cliente não consegue forjar o próprio IP.

---

## 7. Mensagens de erro e cabeçalhos do painel

- **Erros internos genéricos:** uma falha inesperada responde `500` com `erro interno` (API própria;
  `internal error` com `Accept-Language: en`) ou `internal error` (API no formato Evolution). O detalhe
  (banco, biblioteca) vai **só para o log do servidor**: veja **Logs** no painel. Mensagens esperadas
  continuam iguais (ex.: `no active session found`, erros de validação `400`). **Exceção:** quando uma
  mensagem falha ao ser **enviada** pela API no formato Evolution (`/send/*`, reação, apagar, editar), o `500`
  continua com o **texto real do erro** da biblioteca de mensagens (ex.: `server returned error 479`), como a
  Evolution Go, para quem integra entender por que a mensagem não saiu.
- **Cabeçalhos de segurança do painel:** o painel é servido com `Content-Security-Policy`,
  `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff` e `Referrer-Policy: no-referrer`. Ele não pode
  ser embutido em outro site (proteção contra clickjacking).

---

## 8. Problemas e soluções

| Sintoma | Causa | O que fazer |
|---|---|---|
| O serviço não sobe: `GLOBAL_API_KEY ... pelo menos 32 caracteres` | chave global menor que 32 caracteres | gere com `openssl rand -hex 32`, coloque no `.env`, atualize os sistemas que usam, reinicie |
| O serviço não sobe: `OUTBOUND_ALLOW_NETWORKS` ou `TRUSTED_PROXIES` inválido | erro de digitação na lista | corrija o item que a mensagem aponta (IP ou CIDR, separados por vírgula) |
| A API responde `429 muitas tentativas com chave inválida` | o IP mandou chaves erradas demais | corrija a chave nesse sistema; desbloqueie em **Segurança**; inclua em **IPs que nunca são bloqueados** |
| O meu próprio navegador recebeu `429` | o seu IP foi bloqueado | desbloqueie por outro IP, espere o tempo ou reinicie o serviço |
| Todo mundo foi bloqueado de uma vez | proxy na frente sem `TRUSTED_PROXIES` | configure `TRUSTED_PROXIES` com o IP do proxy e reinicie; desbloqueie o IP do proxy |
| O webhook parou de receber eventos depois de ligar a proteção; o diagnóstico mostra **Endereço interno bloqueado** | o webhook está na rede interna | libere o IP dele em **Segurança** > **Endereços internos** (ou desligue a proteção) |
| Mídia por URL falha com `endereço interno bloqueado` | proteção ligada e a URL aponta para a rede interna | use uma URL pública, mande o arquivo direto (multipart/base64) ou libere essa rede |
| O MCP responde `401 a chave global não vale no MCP` | o cliente de IA usa a chave global | gere a chave do MCP em **Servidor** e use ela |
| O MCP parou depois de trocar a chave | a chave do MCP foi gerada de novo ou revogada | atualize o cliente de IA com a chave nova |
| A API responde `500 erro interno` | falha interna inesperada | veja **Logs** no painel (ou `docker compose logs`) para o detalhe |
| O envio de mensagem responde `500` com um erro da biblioteca (ex.: `server returned error 479`) | o servidor de mensagens recusou a mensagem | o texto diz o motivo; confira o número, a conexão (**Diagnóstico**) e o conteúdo da mensagem |

---

## 9. O que mudou nesta versão

| Antes | Agora |
|---|---|
| Chave errada à vontade | **IP bloqueado** depois de 10 chaves erradas em 1 minuto, por 15 minutos (configurável) |
| Sem tela de segurança | aba **Segurança**: IPs bloqueados, desbloquear, regras, lista de liberados, proteção de endereços internos |
| O servidor buscava qualquer URL (mídia, prévia, webhook) | **proteção de endereços internos** que você liga no painel (desligada por padrão; recomendada em produção), com redes liberadas |
| — | proteção e redes liberadas no painel; `OUTBOUND_PROTECTION` e `OUTBOUND_ALLOW_NETWORKS` são só valores iniciais |
| O MCP aceitava a chave global | o MCP usa **chave própria**; a global é recusada lá |
| `GLOBAL_API_KEY` com 16+ caracteres | **32+ caracteres** (senão o serviço não sobe) |
| O `500` mostrava o texto do erro interno | o `500` mostra **mensagem genérica**; o detalhe fica no log (falhas de envio de mensagem continuam com o erro real) |
| Painel sem cabeçalhos de segurança | **CSP, X-Frame-Options, nosniff, Referrer-Policy** |
| IP real do cliente não considerado | **`TRUSTED_PROXIES`** lê dos cabeçalhos do proxy |
| HTTPS sem documentação | **guia de proxy reverso** (Caddy, Nginx, Traefik) |

Nada foi retirado da API: todas as rotas e eventos continuam funcionando. Os pontos de atenção ao
atualizar são: o **tamanho da chave global** (32+), **clientes MCP** que usavam a chave global (gere a
chave do MCP). A proteção de endereços internos vem desligada, então nada muda para os webhooks até você
ligá-la; ao ligar, libere antes os webhooks internos.
