# Como o Inova Conecta Go funciona

**[English](../how-it-works.md)** · **Português (Brasil)**

Comportamento por dentro: arquitetura, regras de conexão, status, chaves, a regra LID + número e o histórico das fases. A referência das rotas e dos eventos está em [api.md](api.md); a operação em produção, em [producao.md](producao.md).

## Como funciona

```
Seu sistema ──HTTP──► Inova Conecta Go ──► whatsmeow ──► servidores de mensagens
                           │
                        Postgres (cadastro das conexões + chaves de sessão)
```

- **Gerente de sessões** (`internal/session`): uma sessão por conexão; pareamento por QR ou código; reconexão da própria whatsmeow (espera crescente e reconexão forçada após 3 min sem keepalive).
- **Cadastro** (`internal/instances`): tabela `ic_instances`. As chaves de criptografia ficam nas tabelas `whatsmeow_*`, criadas pela biblioteca no mesmo banco.
- **API** (`internal/httpapi`): REST com chave global e chave por conexão.

### Regras de comportamento

1. **Subida sem clique:** ao iniciar, lê as conexões pareadas e ativas no Postgres e reconecta todas, uma a uma (`RESTORE_DELAY_MS` entre elas). A API já responde enquanto isso.
2. **QR nunca em loop:** a subida **não** gera QR para conexão não pareada. No pareamento são gerados **no máximo 4** QR codes (`QR_MAX_CODES`, de 1 a 4). Se ninguém ler até o último, a conexão **para** (status `qr_expired`) e só volta com um novo pedido de conexão, que começa do QR 1.
3. **Saiu pelo celular** (`logged_out`): as chaves são apagadas e a conexão não volta sozinha.
4. **Outra conexão com a mesma sessão** (`replaced`): esta para e não briga com a outra.
5. **Desligar o serviço** (SIGTERM) fecha as conexões sem mudar nada: na próxima subida elas voltam.
6. **Eventos não se perdem:** o servidor só recebe o "recebido" de uma mensagem depois que o evento foi publicado (`SynchronousAck`). RabbitMQ ou webhook fora: o evento vai para a fila de saída no Postgres (`ic_outbox`) e é entregue quando o destino voltar, **na mesma ordem**, destino por destino (descarta só depois de 7 dias no RabbitMQ e 24 h no webhook).
7. **Como o aparelho se apresenta:** no pareamento, como navegador Chrome, com o nome `DEVICE_NAME` (o que aparece em "Aparelhos conectados") e a versão do WhatsApp Web da biblioteca. No login vai o padrão da whatsmeow, sem alterar nada. Os dados do pareamento só valem para aparelhos pareados depois dessa mudança (14/12/2026).
8. **Erro `500 / biz vname fetch error` no login:** é uma falha **dentro do servidor** do WhatsApp ao buscar o nome comercial de conta Business (chega 15 a 30 s depois do login). A biblioteca trata como passageira e tenta de novo, com espera crescente; não há ação do nosso lado. Em 14/12 durou das 01:20 às 03:11 com a conta de teste e voltou sozinha.

### Status

| Status | Significado |
|---|---|
| `created` | criada, nunca conectou |
| `connecting` | abrindo a conexão |
| `qr` | esperando a leitura do QR ou do código |
| `connected` | conectada e pronta |
| `reconnecting` | caiu; a biblioteca está tentando voltar |
| `disconnected` | parada (pedido da API ou falha) |
| `logged_out` | saiu do aparelho; precisa parear de novo |
| `qr_expired` | limite de QR sem leitura; sessão encerrada |
| `banned` | bloqueio temporário da conta |
| `replaced` | outra conexão abriu com a mesma sessão |

**Documentação completa da API** (instalação, configuração, todas as rotas, eventos e limites): [docs/api.md](api.md).

**Produção** (Docker Compose, firewall, backup, métricas, logs e troca da Evolution Go): [docs/producao.md](producao.md).

## Chaves de acesso

Cabeçalho `apikey: <chave>` (ou `Authorization: Bearer <chave>`).

- **Chave global** (`GLOBAL_API_KEY`, definida no Docker Compose, mínimo de 32 caracteres): acesso total, inclusive criar, listar e apagar conexões. Não vale no MCP.
- **Chave do MCP**: gerada no painel (aba **Servidor**), só para o `/mcp`; guardada como hash, revogável sem reiniciar.
- **Chave da conexão**: informada ao criar (como o braço do InovaWeb faz) ou gerada. No banco ficam o **hash sha256** (para conferir) e uma **cópia criptografada** com AES-256-GCM (`TOKEN_ENCRYPTION_KEY`), porque o webhook manda a chave em texto no campo `instanceToken`, como a Evolution Go. Vale apenas para as rotas `/instances/{id}/...` daquela conexão.

## Plano em fases

| Fase | Situação | Entrega |
|---|---|---|
| 0. Prova de conceito | feita e testada com aparelho real | conectar por QR, receber e enviar texto |
| 1. Gerente de sessões | feita e testada com aparelho real (falta testar o pareamento por código) | várias conexões, sessão no Postgres, QR e código, reconexão, reconectar tudo na subida, limite de QR, chave global e chave por conexão |
| 2. Eventos de saída | feita e testada com aparelho real (texto, mídias, localização, contato, reação, edição, apagada, citação, recibos, grupo) | mensagens, recibos e status de conexão publicados em RabbitMQ e webhook, sem perder mensagem, no formato que o braço do InovaWeb já lê. **Contrato completo em [docs/eventos.md](eventos.md)**. Regra LID + número (abaixo). Filas com nome descritivo `<empresa>.<conexão>.<id>.<evento>` e empresa + nome da conexão dentro de cada evento |
| 3. API de envio | feita e testada no ar (3a, 3b e 3c: rotas /instance, /send/* incluindo botões e carrossel (lista fora: não aparece no iPhone), /message, /user no formato da Evolution Go, ver [docs/eventos.md](eventos.md) seção 8; botões no formato que o servidor aceita hoje, diferente do da Evolution) | mídia, figurinha, localização, contato, reação, editar, apagar, marcar como lida, presença, checar número, foto de perfil |
| 4. Painel web | feita (em `/painel/`: React + Magic UI embutido no binário, com organização própria: abas no topo + menu da conta; Conexões em lista e detalhes por seções; Explorar API com Ctrl+K e histórico; Referência em 3 colunas com exemplos em cURL/JS/Python e OpenAPI; proxy por conexão na API). **Diagnóstico e MCP** (14/12/2026): rotas de logs, histórico de status (7 dias), diagnóstico da conexão, fila de saída, status do servidor, reconectar e testar webhook; aba Logs e seção Diagnóstico no painel; servidor **MCP** em `/mcp` para IA operar tudo (liga/desliga e só leitura pelo painel na aba MCP, ao lado de Conexões, na hora e gravado no banco; `MCP_ENABLED` é só o valor inicial), com chave global ou da conexão e confirmação em dois passos nas ações destrutivas ([docs/api.md, seção 12](api.md#12-mcp-ia-operando-o-servidor)). **Chat fora por decisão** (14/12/2026): o serviço não guarda nem mostra histórico de mensagens: só repassa as mensagens por webhook e RabbitMQ, como a Evolution Go, e quem guarda as conversas é o sistema que consome a API (no caso, o InovaWeb) | a pessoa entra com a URL da API e a chave global; vê as conexões, conecta (QR ou código), configura e faz tudo o que a API faz. **Funciona sozinho, sem o InovaWeb**: criar uma conexão completa pelo painel (nome, empresa/tenant, chave), colocar a URL do webhook, escolher os eventos, ligar o RabbitMQ e configurar tudo por ali. **Telas detalhadas em [docs/painel.md](painel.md)** (login com URL + GLOBAL_API_KEY, cartões com busca, nova conexão com token/proxy, engrenagem com informações/webhook/avançadas/zona de perigo, QR na tela) |
| 5. Operação | feita e testada localmente com o Compose (14/12/2026): `deploy/` com serviço + Postgres 19 + RabbitMQ 4.4, versões exatas, saúde, limites de memória, logs rotativos, portas do RabbitMQ só locais por padrão; `/health` confere o banco; `/metrics` no formato do Prometheus (com `METRICS_KEY` própria); `LOG_FORMAT=json`; RabbitMQ ligado e conferido desde a subida. Falta subir numa VPS de verdade | Docker Compose de produção, métricas, logs leves, roteiro de troca ([docs/producao.md](producao.md)) |
| 6. Manutenção | contínua | rotina para atualizar a whatsmeow (subir versão, testar, publicar) |
| Futura | depois de publicar | **acesso por e-mail**: antes de usar, a pessoa informa o e-mail, recebe um código e valida. Exige **aviso de privacidade (LGPD)**: quais dados, para quê, por quanto tempo e como pedir exclusão |

### Fase 2: regra LID + número em todo evento

A mesma pessoa pode aparecer por dois endereços: o **LID** (identificador interno, ex.: `10000000000001@lid`) e o **número de telefone** (ex.: `5511999999999@s.whatsapp.net`). Todo evento enviado ao sistema que consome a API traz **sempre os dois campos** para cada pessoa envolvida (conversa, remetente, destinatário, participante de grupo):

1. Antes de enviar, procurar a ligação na whatsmeow:
   - primeiro o endereço alternativo que já vem na mensagem (`MessageInfo.SenderAlt` / `RecipientAlt`);
   - depois a tabela de ligações do aparelho (`Store.LIDs.GetPNForLID` / `GetLIDForPN`).
2. Achou: preencher os dois campos.
3. Não achou: enviar só o que veio (só o LID ou só o número), com o **outro campo vazio** (`""`), nunca ausente nem inventado.

O sistema que recebe salva o que vier: os dois, só o número ou só o LID.

## Segurança

- Nada de segredos no repositório: `.env` é ignorado; use `.env.example` como modelo.
- Logs não registram o conteúdo das mensagens.
- Consultas SQL sempre com parâmetros.
- **Limite de tentativas** (`internal/authguard`): chaves erradas contadas por IP; passou do limite, o IP recebe `429` por um tempo. Regras e lista de liberados no banco (`ic_settings`), bloqueios em memória. Atrás de proxy, `TRUSTED_PROXIES` dá o IP real do cliente.
- **Endereços internos** (`internal/netguard`): toda busca feita a partir de dados da API (mídia, prévia de link, foto de perfil, webhook) confere o IP resolvido em cada conexão; liga/desliga e redes liberadas no painel.
- **Erros e cabeçalhos:** `500` inesperado responde mensagem genérica (detalhe no log); o painel sai com CSP, `X-Frame-Options`, `X-Content-Type-Options` e `Referrer-Policy`.

Guia completo: [seguranca.md](seguranca.md).
