# Contributing to Inova Conecta Go

**English** · [Português (Brasil)](#como-contribuir)

Thank you for helping! Bug reports, ideas, documentation, translations and code are all welcome.

- **Questions and conversation:** [official Telegram group](https://t.me/+0hiBzSmp4Q04M2U5).
- **Bugs and ideas:** [issues](https://github.com/inovaweb-oficial/inova-conecta-go/issues).
- **Security problems:** never in public. Follow [SECURITY.md](SECURITY.md).

## Reporting a bug

Search the open issues first. Then tell us the version (`GET /health`), how it is installed, what you did, what you
expected and what happened, with the logs. **Remove keys, phone numbers and message content.**

## Sending code

For a large change, open an issue before you start, so we can agree on the approach.

1. Fork the repository and create a branch: `git checkout -b my-improvement`.
2. Make the change, with a test when it changes behavior.
3. Run the checks below.
4. Open a pull request that explains what changed, why, and how you tested it.

You need **Go 1.27**, **Node.js 26** (for the panel) and **PostgreSQL 13+**. RabbitMQ and ffmpeg are optional.

```bash
gofmt -l cmd internal              # must print nothing
go vet ./...
go test ./...

cd web && npm ci && npm run build  # type check and panel build
```

The delivery and database tests only run when you give them an **empty, test-only** database:

```bash
export TEST_DATABASE_URL="postgres://user:password@localhost:5432/conecta_test?sslmode=disable"
export TEST_AMQP_URL="amqp://user:password@localhost:5672/"   # optional
go test -p 1 ./...                 # one package at a time: they share the database
```

GitHub runs the same checks on every push and pull request.

## Rules for the code

- **Never log** message content, keys or phone numbers beyond what is already there.
- SQL always with parameters, never by joining text.
- No event may be lost: if a destination fails, the event waits in the outbox, in order.
- A new route or event goes into [docs/api.md](docs/api.md) and its [pt-BR version](docs/pt-BR/api.md), the panel
  **Reference** and `web/scripts/gen-openapi.mjs`.
- Panel texts come in English and Brazilian Portuguese: `tr("português", "English")`.
- If you change `web/`, commit the result of `npm run build` too (`internal/panel/web`): it is embedded in the binary.
- Pin dependencies to exact versions.
- Keep the credit header of each file and the panel credits (see [NOTICE](NOTICE)).

## License

Contributions are made under the project's license, **GPL-3.0-only**, with the additional terms in [NOTICE](NOTICE).

---

# Como contribuir

Obrigado por ajudar! Avisos de erro, ideias, documentação, traduções e código são bem-vindos.

- **Dúvidas e conversa:** [grupo oficial no Telegram](https://t.me/+0hiBzSmp4Q04M2U5).
- **Erros e ideias:** [issues](https://github.com/inovaweb-oficial/inova-conecta-go/issues).
- **Falhas de segurança:** nunca em público. Siga o [SECURITY.md](SECURITY.md#política-de-segurança).

## Avisar de um erro

Procure antes nas issues abertas. Depois conte a versão (`GET /health`), como foi instalado, o que você fez, o que
esperava e o que aconteceu, com os logs. **Tire chaves, números de telefone e conteúdo de mensagens.**

## Enviar código

Para uma mudança grande, abra uma issue antes de começar, para combinarmos o caminho.

1. Faça um fork e crie um branch: `git checkout -b minha-melhoria`.
2. Faça a mudança, com teste quando ela muda um comportamento.
3. Rode as checagens da parte em inglês acima (os comandos são os mesmos). Os testes de entrega e de banco só rodam
   com `TEST_DATABASE_URL` apontando para um banco **vazio e só para teste**.
4. Abra um pull request explicando o que mudou, por quê e como testou.

O GitHub roda as mesmas checagens a cada envio e a cada pull request.

## Regras do código

- **Nunca registre no log** conteúdo de mensagem, chaves ou telefones além do que já existe.
- SQL sempre com parâmetros, nunca juntando texto.
- Nenhum evento pode se perder: se o destino falhar, o evento espera na fila de saída, na ordem.
- Rota ou evento novo entra em [docs/api.md](docs/api.md) e na [versão pt-BR](docs/pt-BR/api.md), na **Referência** do
  painel e em `web/scripts/gen-openapi.mjs`.
- Textos do painel em português e inglês: `tr("português", "English")`.
- Mudou `web/`? Envie também o resultado do `npm run build` (`internal/panel/web`): ele vai embutido no binário.
- Dependências sempre em versões exatas.
- Mantenha o crédito no topo dos arquivos e no painel (veja o [NOTICE](NOTICE)).

## Licença

Toda contribuição é feita sob a licença do projeto, **GPL-3.0-only**, com os termos adicionais do [NOTICE](NOTICE).
