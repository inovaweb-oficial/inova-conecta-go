# Security Policy

**English** · [Português (Brasil)](#política-de-segurança)

## Supported versions

Only the latest release gets security fixes. Please update before reporting.

## Reporting a vulnerability

**Do not open a public issue, pull request or message in the community group.** A public report exposes
everyone who runs the project before there is a fix. Use one of these private channels:

1. **GitHub:** [report a vulnerability](https://github.com/inovaweb-oficial/inova-conecta-go/security/advisories/new)
   (**Security** tab > **Report a vulnerability**). Only the maintainers can see it.
2. **Email:** [suporte@inovaweb.com.br](mailto:suporte@inovaweb.com.br), subject "Security".

Please include:

- the version (`GET /health`) and how it is installed (Docker Hub image, Compose, binary);
- what an attacker can do, and what access they need first;
- the steps to reproduce it, with a minimal example;
- logs, if they help.

**Remove real data first:** keys, phone numbers, message content and server addresses.

## What happens next

We confirm that we received the report, check it and tell you the result. If it is a vulnerability, we prepare a fix,
publish a new version and credit you in the release notes, unless you prefer to stay anonymous. Please keep the
details private until the fixed version is out.

Test only on your own installation, and never on other people's servers, accounts or data.

## Protecting your installation

The [security guide](docs/security.md) has the production checklist: keys, HTTPS, IP blocking and internal address
protection. If one of your keys leaked, replace it right away.

---

# Política de segurança

## Versões com suporte

Só a versão mais recente recebe correções de segurança. Atualize antes de avisar.

## Como avisar de uma falha

**Não abra issue, pull request nem mensagem no grupo da comunidade.** Um aviso público expõe todo mundo que usa o
projeto antes de existir correção. Use um destes canais privados:

1. **GitHub:** [avisar de uma vulnerabilidade](https://github.com/inovaweb-oficial/inova-conecta-go/security/advisories/new)
   (aba **Security** > **Report a vulnerability**). Só os mantenedores veem.
2. **E-mail:** [suporte@inovaweb.com.br](mailto:suporte@inovaweb.com.br), assunto "Segurança".

Conte, por favor:

- a versão (`GET /health`) e como foi instalado (imagem do Docker Hub, Compose, binário);
- o que um invasor consegue fazer e que acesso ele precisa ter antes;
- o passo a passo para reproduzir, com um exemplo mínimo;
- os logs, se ajudarem.

**Tire os dados reais antes:** chaves, números de telefone, conteúdo de mensagens e endereços de servidor.

## O que acontece depois

Confirmamos o recebimento, conferimos e contamos o resultado. Sendo uma falha, preparamos a correção, publicamos uma
versão nova e damos o crédito a você nas notas da versão, a não ser que prefira ficar anônimo. Guarde os detalhes em
segredo até a versão corrigida sair.

Teste só na sua própria instalação, nunca em servidores, contas ou dados de outras pessoas.

## Como proteger a sua instalação

O [guia de segurança](docs/pt-BR/seguranca.md) traz a lista para produção: chaves, HTTPS, bloqueio de IP e proteção de
endereços internos. Se uma chave sua vazou, troque na hora.
