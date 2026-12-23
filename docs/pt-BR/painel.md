# Painel web

**[English](../panel.md)** · **Português (Brasil)**

O Inova Conecta Go vem com um painel web próprio, embutido no programa, em `/painel/`. Ele funciona
**sozinho**: por ele você cria e pareia conexões, configura webhook, eventos e RabbitMQ, descobre a causa de
um problema e testa todas as rotas da API. O código (React + Vite + Tailwind + Magic UI) está em `web/`.

## Abas

No topo: **Início**, **Conexões**, **Servidor**, **Segurança**, **Alertas**, **Backup**, **Logs**, **Explorar API** e
**Referência**, mais o **menu da conta** (servidor, tema claro/escuro/sistema, idioma e sair).
Toda tela tem o rodapé de créditos: "Inova Conecta Go · © 2027 InovaWeb · Desenvolvido por InovaWeb ·
Licença GPL-3.0" (veja [NOTICE](../../NOTICE)), com o link **♥ Apoie o projeto**.

### Entrar
- Campos **URL da API** e **API Key** (a `GLOBAL_API_KEY`).
- A chave fica só naquela aba do navegador (`sessionStorage`) e vai no cabeçalho `apikey` de cada chamada.
  Fechou a aba, saiu do painel.

### Início
- Totais: conexões, conectadas, esperando pareamento e com problema.
- Cartão do **servidor**: versão, tempo no ar, RabbitMQ, eventos parados, ffmpeg, MCP e limite das filas.
- Aviso quando uma fila do RabbitMQ chega ao limite (as mensagens mais antigas estão sendo descartadas).

### Conexões
- Ao abrir a página, **nenhuma conexão vem escolhida**: clique numa da lista para ver os dados.
- A lista tem **rolagem própria** (testada com 400 conexões), busca por nome, número ou empresa e os filtros
  Todas / Online / Paradas.
- O **lápis** ao lado do nome renomeia a conexão sem desconectar. Com o RabbitMQ ligado, avisa que o nome das
  filas também muda.
- Detalhes da conexão, por seção:
  - **Visão geral:** número, perfil, empresa, webhook, RabbitMQ, data de criação e a chave da conexão (escondida,
    com mostrar, copiar e gerar outra);
  - **Saúde do número:** verde, amarelo ou vermelho comparado com o normal do próprio número, com os motivos, o que
    fazer e os últimos 30 dias. O coração na lista mostra a mesma cor. Regras em [api.md](api.md#saúde-do-número);
  - **Diagnóstico:** lista de verificação com o que fazer, **Reconectar**, **Testar webhook**, **Limpar** (apaga o
    histórico de status e os logs da conexão), histórico de status (os 15 últimos; o servidor guarda 7 dias) e os
    últimos logs (40, em memória);
  - **Conectar:** QR code na tela (até 4, "QR x de 4") ou **código de pareamento**;
  - **Eventos:** URL do webhook, RabbitMQ ligado ou desligado, empresa e os eventos a enviar, cada cartão com a
    explicação do que avisa;
  - **Opções:** sempre online, rejeitar chamadas (e a mensagem), marcar como lida, ignorar grupos e ignorar status;
  - **Proxy:** HTTP, HTTPS ou SOCKS5 por conexão;
  - **Testar:** envia uma mensagem de teste;
  - **Zona de perigo:** desconectar, sair do aparelho e apagar (com confirmação).
- **Nova** conexão: nome, empresa, chave e proxy opcionais.

### Servidor
- **MCP:** liga e desliga o `/mcp` e o modo só leitura, na hora e gravado no banco (`MCP_ENABLED` e `MCP_READONLY`
  dão só o valor inicial). Mostra o endereço, o comando `claude mcp add`, um `.mcp.json` pronto e as ferramentas.
- **Chave do MCP:** gera a chave própria do MCP (aparece uma vez), troca (a antiga para na hora) ou revoga, sem
  reiniciar. A chave global não vale no MCP. Veja o [guia de segurança](seguranca.md).
- **Limite das filas do RabbitMQ:** máximo de mensagens por fila (ex.: 15000; vazio ou 0 = sem limite). Passou do
  limite, o RabbitMQ descarta só as mais antigas. As filas no limite aparecem com aviso. Veja
  [api.md](api.md#limite-das-filas-do-rabbitmq).
- **Ações da IA (MCP):** tudo o que uma IA fez pelo MCP (90 dias), com filtro.

### Segurança
- **Limite de tentativas:** quantas chaves erradas em 1 minuto bloqueiam um IP (0 desliga) e por quanto tempo
  (2 min, 10 min, 15 min, 1 hora ou qualquer valor até 7 dias). Mostra os IPs bloqueados (motivo, desde, até) com
  **Desbloquear**, os IPs que nunca bloqueiam e o seu IP como o servidor vê. Veja [api.md](api.md#limite-de-tentativas).
- **Endereços internos (SSRF):** liga a proteção e lista os IPs ou redes internas liberados (ex.: o sistema que recebe
  o webhook). Vem **desligada** numa instalação nova; ligar é recomendado em produção. Veja
  [api.md](api.md#proteção-de-endereços-internos-ssrf).
- As duas valem na hora. O painel sai com cabeçalhos de segurança e não pode ser embutido em outro site.

### Alertas
- Telegram, e-mail (SMTP) e webhook, cada um com **Enviar teste**. No Telegram, **Achar chat** descobre o ID.
- Minutos fora do ar até avisar, aviso de volta, backup que falhou, saúde do número e quais conexões avisam. Veja
  [api.md, Alertas](api.md#alertas).

### Backup
- Cópia automática todo dia, fazer agora, baixar, restaurar (item guardado ou arquivo) e S3.
- **Parar conexões e baixar:** troque de servidor sem ler os QR de novo. Passo a passo em
  [producao.md](producao.md#backup-e-restauração).

### Logs
- Logs do servidor ao vivo (sem segredos), com filtro por conexão, nível, período e texto.

### Explorar API
- Barra de requisição, lista de rotas (`Ctrl+K`), corpo e resposta lado a lado e histórico.

### Referência
- Três colunas: índice, explicação e exemplos em cURL, JavaScript e Python com a resposta. Inclui a seção
  **Eventos (webhook e RabbitMQ)**: envelope, `identity`, o que vem em `data` em cada evento e os que vão sempre
  pelo webhook (`InstanceUpdated`, `HistoryImport`, `HistoryMessages` e `HistoryContacts`).

## Idioma

O painel está em **português do Brasil** e em **inglês**. Escolha pelas bandeiras na tela de entrada ou no menu da
conta; a tela inteira troca na hora. A escolha fica no navegador (na primeira visita, vale o idioma dele). O painel
manda `Accept-Language` para a API, então o diagnóstico, os erros, a Referência e o Explorador vêm no mesmo idioma.

## Tempo real e versões novas

- O painel escuta `GET /server/events` (SSE) e atualiza o Início, as Conexões e a conexão aberta sempre que algo muda,
  venha do painel, da API, do MCP ou da própria conexão. A consulta a cada 15 s é só reserva.
- Quando o servidor é atualizado, o painel aberto percebe: numa aba escondida ele recarrega sozinho; na que está à
  vista aparece "versão nova · atualizar agora".

Veja [api.md, seção 11](api.md#11-painel-web).
