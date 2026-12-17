# Painel web (Fase 4)

**[English](../panel.md)** · **Português (Brasil)**

**Situação (14/12/2026):** feito em **React 19 + Vite + Tailwind 4 + Magic UI** (o mesmo padrão do frontend do InovaWeb), código em `web/`, compilado para `internal/panel/web` e embutido no binário em `/painel/`. **Organização própria (14/12/2026, para não parecer cópia da Evolution Go):** abas centrais no topo (Início, Conexões, Explorar API, Referência) e menu da conta (servidor, aparência claro/escuro/sistema, sair); **Conexões** em lista + painel de detalhes com seções (Visão geral, Conectar, Eventos, Opções, Proxy, Testar, Zona de perigo), sem janelas; **Explorar API** com barra de requisição, paleta de rotas (Ctrl+K), corpo e resposta lado a lado e histórico; **Referência** em 3 colunas (índice, explicação, exemplos cURL/JavaScript/Python + resposta), lida do OpenAPI gerado por `web/scripts/gen-openapi.mjs`. O Início (dashboard) manteve o conteúdo e ganhou o cartão do **servidor** (versão, tempo no ar, RabbitMQ, eventos parados, ffmpeg, MCP). **Diagnóstico (14/12/2026):** aba **Logs** (ao vivo, filtros por conexão/nível/período/texto) e seção **Diagnóstico** na conexão (checklist com o que fazer, Reconectar, Testar webhook, histórico e últimos logs). Cores próprias (violeta + azul). **Fora por decisão:** WebSocket e NATS; lista; **chat** (decisão de 14/12/2026: o serviço não guarda nem mostra histórico de mensagens: só repassa as mensagens por webhook e RabbitMQ, como a Evolution Go, e quem guarda as conversas é o sistema que consome a API (no caso, o InovaWeb)). Conferido com capturas no Edge (claro e escuro, sem erros no console). Guia: [api.md, seção 11](api.md#11-painel-web).

**17/12/2026 (segurança, parte 2):** na aba **Segurança**, bloco **Endereços internos (SSRF)**: redes internas liberadas (ex.: o IP do InovaWeb que recebe o webhook) e chave para ligar/desligar a proteção, valendo na hora e gravado no banco (`ic_settings` `outbound_guard`; `OUTBOUND_PROTECTION` e `OUTBOUND_ALLOW_NETWORKS` viram só valores iniciais). A proteção vem **desligada** numa instalação nova (decisão de 17/12/2026, para funcionar de primeira); o bloco mostra **desligada** com aviso amarelo recomendando ligar em produção. Painel servido com cabeçalhos de segurança (CSP, X-Frame-Options, nosniff, Referrer-Policy). Erros 500 inesperados respondem "erro interno" (detalhe só no log).

**17/12/2026 (segurança):** aba **Segurança** (`web/src/pages/Security.tsx`): limite de tentativas com chave errada (quantas em 1 minuto bloqueiam o IP, 0 desliga; tempo de bloqueio com atalhos 2 min/10 min/15 min/1 hora ou valor digitado), lista de IPs bloqueados (motivo, desde, até) com **Desbloquear**, IPs que nunca bloqueiam e o seu IP como o servidor vê (botão "Nunca bloquear este IP"). Rotas `/server/security`; detalhes em [api.md](api.md#limite-de-tentativas). Na aba **Servidor**, bloco **Chave do MCP** (gerar, trocar, revogar; a chave aparece uma vez).

**16/12/2026 (idioma):** painel em **português do Brasil** e **inglês**. Escolha na tela de entrada e no menu da conta (bandeiras desenhadas em SVG, porque emoji de bandeira não aparece no Windows); a tela inteira troca na hora (`web/src/lib/i18n.tsx`: cada texto como `tr("pt", "en")`, os dois obrigatórios, e o idioma como `key` da raiz em `main.tsx`). Fica no `localStorage` (`inova-conecta-idioma`); na primeira visita vale o idioma do navegador. O painel manda `Accept-Language` e o servidor responde o diagnóstico, os motivos de status e os erros da API própria nesse idioma (`internal/httpapi/lang.go`; sem o cabeçalho, português como sempre). Referência e Explorador leem `openapi.json` (inglês) ou `openapi.pt-BR.json`, gerados juntos por `web/scripts/gen-openapi.mjs` (cada texto como `L(pt, en)`).

**16/12/2026:** rodapé de créditos em todas as telas ("Inova Conecta Go · © 2026 InovaWeb · Desenvolvido por InovaWeb · Licença GPL-3.0", ver [NOTICE](../../NOTICE)) com o link **♥ Apoie o projeto** para a página de patrocínio no GitHub (github.com/sponsors/ddgrique).

**15/12/2026:** seção **Eventos** da conexão em cartões, cada um com a explicação do que avisa ("Recado" e "Sincronização de Histórico" retirados); **Referência** com a seção **Eventos (webhook e RabbitMQ)**: envelope, `identity`, o que vem em `data` em cada evento e os que vão sempre pelo webhook (`InstanceUpdated`, `HistoryImport`, `HistoryMessages`, `HistoryContacts`); aba **MCP** virou **Servidor**, com o limite das filas do RabbitMQ; aviso no Início quando alguma fila chega ao limite. **Tempo real e versão nova (15/12/2026):** o painel se atualiza sozinho por SSE (`GET /server/events`) a cada mudança numa conexão, venha de onde vier; `index.html` sem cache (`no-store`) e conferência de `panel` em `GET /health`: versão nova recarrega sozinha (aba escondida) ou mostra o aviso **Atualizar agora**. Aba **Servidor** também mostra **Ações da IA (MCP)**, a auditoria de 90 dias. Ver [api.md, Painel em tempo real](api.md#painel-em-tempo-real-e-versão-nova).

Painel próprio do Inova Conecta Go, que funciona **sozinho, sem o InovaWeb**. O fluxo segue o que os usuários já conhecem do gerenciador da Evolution Go, mas com **identidade visual própria** (nome, logo, cores e layout nossos). A política de marca da Evolution protege o visual dela, inclusive o verde neon, então não o copiamos.

## Telas

### 1. Entrar
- Campos **URL da API** e **API Key (GLOBAL_API_KEY)**.
- Dica abaixo da chave: "É a variável `GLOBAL_API_KEY` do `.env` / Docker Compose do servidor."
- A chave fica só no navegador (sessionStorage) e vai no cabeçalho `apikey` de cada chamada.

### 2. Conexões
- Ao abrir a página, **nenhuma conexão vem escolhida**: o meio mostra **"Selecione uma conexão"** e os dados só aparecem depois de clicar numa conexão da lista (15/12/2026; antes abria a primeira sozinha).
- A lista tem **rolagem própria** (testada com 400 conexões): só ela rola; busca e filtros ficam fixos no topo.
- Diagnóstico da conexão: botão **Limpar** (apaga o histórico de status e os logs dela; pede confirmação no painel), histórico e logs com rolagem própria e a explicação do que fica guardado (histórico 7 dias, 15 na tela; logs em memória, 40 na tela).
- Lista com **busca** por nome.
- Cada cartão mostra:
  - **nome**;
  - **status** (Conectado / `open`, Desconectado, QR Code...);
  - **número**;
  - botões **conectar/desconectar**, **teste** (enviar mensagem de teste), **engrenagem** (configurações) e **apagar**. Sem **chat**: fora por decisão (ver Situação).
- Botão **Nova conexão**.

### 3. Nova conexão
- **Nome**: só letras, números, hífen e sublinhado.
- **Token** opcional: se vazio, gera um UUID.
- **Proxy** opcional: host, porta, usuário e senha.

### 4. Configurações da conexão (engrenagem)
- **Informações:**
  - nome, status, nome do perfil e número;
  - token escondido, com botão de mostrar.
- **Webhook:**
  - URL do webhook;
  - eventos para marcar: `ALL`, `MESSAGE`, `READ_RECEIPT`, `PRESENCE`, `CHAT_PRESENCE`, `CALL`, `CONNECTION`, `QRCODE` (e os demais do contrato, como `SEND_MESSAGE`, `PICTURE`, `CONTACT` e `GROUP`);
  - liga/desliga de **RabbitMQ**, **WebSocket** e **NATS**;
  - botão **Salvar Webhook**.
- **Avançadas:**
  - **sempre online**, **rejeitar chamada**, **marcar como lida**, **ignorar grupos**, **ignorar status**;
  - botão **Salvar Avançadas**.
- **Zona de perigo:** **Desconectar** e **Deletar**, com confirmação em janela própria.

### 5. Conectar
- Se a conexão não estiver conectada, o botão **Conectar** abre o **QR Code na tela**.
- O QR se atualiza sozinho e mostra o contador "QR x de N".
- Alternativa: **parear por código**, informando o número.

### 6. Servidor (aba no topo)
- Aba **Servidor** (antes "MCP", renomeada em 15/12/2026) no topo, logo ao lado de **Conexões** (o endereço antigo `#/servidor` cai nela). Tem duas partes: **MCP** e **Limite das filas do RabbitMQ**.
- **Limite das filas do RabbitMQ:** campo com o máximo de mensagens por fila (ex.: 15000; vazio ou 0 = sem limite), botões Salvar limite e Tirar o limite, selo ("N por fila", "pendente", "sem limite") e, quando alguma fila chega ao limite, um aviso amarelo com as filas e quantas mensagens têm. Passou do limite, o RabbitMQ descarta só as mais antigas. O Início também mostra o aviso e o limite no cartão do servidor. Ver [api.md, Limite das filas](api.md#limite-das-filas-do-rabbitmq).
- **Ligar o MCP:** liga/desliga `/mcp` na hora, sem reiniciar (pede confirmação ao ligar). Desligado, `/mcp` responde 503.
- **Só leitura:** a IA só vê (status, conexões, diagnóstico, logs, histórico, fila), sem alterar, conectar ou apagar.
- A escolha fica gravada no banco (`ic_settings`); `MCP_ENABLED`/`MCP_READONLY` só dão o valor inicial.
- Mostra o endereço do MCP, o comando `claude mcp add` e um `.mcp.json` prontos para copiar (a chave fica numa variável de ambiente, nunca no arquivo), a lista de ferramentas e as informações do servidor.
- Usa `GET`/`PUT /server/settings` (chave global; a chave de uma conexão é recusada).

## Dependências da API

| Item do painel | Fase da API |
|---|---|
| Criar com token próprio | feito na Fase 2 (`POST /instances` aceita `token`) |
| Webhook, eventos e RabbitMQ | Fase 2 |
| Avançadas (sempre online, rejeitar chamada, marcar como lida, ignorar grupos/status) | Fase 2 (gravadas e aplicadas nos eventos) |
| Proxy | feito na Fase 4 (`PUT /instances/{id}/proxy`, senha criptografada) |
| WebSocket e NATS | fora (decisão: só RabbitMQ e webhook); não aparecem no painel |
| Mensagem de teste | Fase 3 (API de envio) |
| Chat / histórico de mensagens | fora por decisão: o serviço só repassa as mensagens (webhook e RabbitMQ); as conversas ficam no sistema que consome a API |

## Tamanho e telas menores

- A base do painel é 14 px (15 px em telas a partir de 1800 px de largura). Como o Tailwind trabalha em `rem`, textos, espaços e cartões diminuem juntos.
- Nada pode criar barra de rolagem lateral. Para isso:
  - grades com coluna lateral usam `grid-cols-1` e `minmax(0,1fr)`;
  - as abas quebram linha em vez de rolar;
  - abaixo de 1024 px, o menu do topo mostra só os ícones (o nome aparece ao passar o mouse);
  - blocos de comando quebram linha.
- Conferido em 1366, 1280, 1024, 768 e 390 px de largura, em todas as abas e em todas as seções da conexão (script de auditoria com o Edge sem janela).
