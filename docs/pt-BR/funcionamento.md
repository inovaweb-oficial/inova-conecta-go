# Como o Inova Conecta Go funciona

**[English](../how-it-works.md)** · **Português (Brasil)**

Comportamento por dentro: arquitetura, regras de conexão, status, chaves, a regra LID + número e como funcionam a saúde do número, os alertas e o backup. A referência das rotas e dos eventos está em [api.md](api.md); a operação em produção, em [producao.md](producao.md).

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
7. **Como o aparelho se apresenta:** no pareamento, como navegador Chrome, com o nome `DEVICE_NAME` (o que aparece em "Aparelhos conectados") e a versão do WhatsApp Web da biblioteca. No login vai o padrão da whatsmeow, sem alterar nada.
8. **Erro `500 / biz vname fetch error` no login:** é uma falha **dentro do servidor** do WhatsApp ao buscar o nome comercial de conta Business (chega 15 a 30 s depois do login). A biblioteca trata como passageira e tenta de novo, com espera crescente; não há ação do nosso lado.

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
- **Chave da conexão**: informada ao criar ou gerada. No banco ficam o **hash sha256** (para conferir) e uma **cópia criptografada** com AES-256-GCM (`TOKEN_ENCRYPTION_KEY`), porque o webhook manda a chave em texto no campo `instanceToken`, como a Evolution Go. Vale apenas para as rotas `/instances/{id}/...` daquela conexão.

## Saúde, alertas e backup

- **Saúde do número** (`internal/health`): uma conta a cada 5 minutos, por conexão, comparada com o normal daquele número. Guarda só contagens e um código embaralhado de cada contato, nunca o texto.
- **Alertas** (`internal/alerts`): Telegram, e-mail e webhook. O que não conseguiu sair espera no banco e é tentado por 24 horas.
- **Backup** (`internal/backup`): cópia do banco inteiro, criptografada com a `TOKEN_ENCRYPTION_KEY`, em `BACKUP_DIR` e, se quiser, no S3. A restauração troca o banco na subida, antes de abrir as conexões.

## Regra LID + número em todo evento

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
