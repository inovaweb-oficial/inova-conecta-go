# Licenças de terceiros

**[English](../../THIRD_PARTY_LICENSES.md)** · **Português (Brasil)**

O Inova Conecta Go é **GPL-3.0** (GPL-3.0-only). Todas as licenças abaixo são compatíveis com ela (MIT, BSD, ISC, 0BSD, BlueOak, Apache-2.0 e MPL-2.0; a whatsmeow e a util não declaram "Incompatible With Secondary Licenses"). Ele usa as bibliotecas abaixo **como dependências do `go.mod`**: nenhum arquivo delas é copiado para dentro deste repositório. Lista gerada a partir de `go list -deps ./...` (dependências que entram no binário).

## Atenção: copyleft

| Módulo | Licença | O que significa |
|---|---|---|
| `go.mau.fi/whatsmeow` | **MPL-2.0** | Copyleft por arquivo. Usar como dependência não muda a licença do nosso código. Se algum dia alterarmos um arquivo **da própria whatsmeow**, esse arquivo continua MPL-2.0 e a alteração precisa ser publicada. |
| `go.mau.fi/util` | **MPL-2.0** | Mesma regra da whatsmeow. |
| `go.mau.fi/libsignal` | **GPL-3.0** | Usada pela whatsmeow para a criptografia. Por isso o Inova Conecta Go inteiro é **GPL-3.0** (desde 15/12/2026; antes Apache 2.0): código, binário e imagem Docker. Quem receber o programa tem direito ao código-fonte correspondente. Usar só nos nossos próprios servidores não é distribuição. |

## Permissivas

| Módulo | Licença |
|---|---|
| `github.com/jackc/pgx/v5` | MIT |
| `github.com/jackc/pgpassfile` | MIT |
| `github.com/jackc/pgservicefile` | MIT |
| `github.com/jackc/puddle/v2` | MIT |
| `github.com/skip2/go-qrcode` | MIT |
| `github.com/beeper/argo-go` | MIT |
| `github.com/elliotchance/orderedmap/v3` | MIT |
| `github.com/mattn/go-colorable` | MIT |
| `github.com/mattn/go-isatty` | MIT |
| `github.com/rs/zerolog` | MIT |
| `github.com/vektah/gqlparser/v2` | MIT |
| `github.com/rabbitmq/amqp091-go` | BSD-2-Clause |
| `github.com/coder/websocket` | ISC |
| `github.com/petermattis/goid` | Apache-2.0 |
| `github.com/google/uuid` | BSD-3-Clause |
| `filippo.io/edwards25519` | BSD-3-Clause |
| `golang.org/x/crypto`, `x/exp`, `x/image`, `x/net`, `x/sync`, `x/sys`, `x/text` | BSD-3-Clause |
| `google.golang.org/protobuf` | BSD-3-Clause |
| `github.com/modelcontextprotocol/go-sdk` (servidor MCP) | Apache-2.0 (partes antigas ainda MIT, em transição) |
| `github.com/google/jsonschema-go` | MIT |
| `github.com/segmentio/encoding`, `github.com/segmentio/asm` | MIT |
| `github.com/yosida95/uritemplate/v3` | BSD-3-Clause |
| `golang.org/x/oauth2`, `golang.org/x/time` | BSD-3-Clause |

## Painel web (`web/`, compilado e embutido no binário)

| Pacote | Licença |
|---|---|
| `react`, `react-dom`, `scheduler` | MIT |
| `framer-motion` (e `motion-dom`, `motion-utils`) | MIT |
| `lucide-react` (ícones) | ISC |
| `clsx` | MIT |
| `tailwind-merge` | MIT |
| `tailwindcss` (só no build) | MIT |
| **Magic UI** — componentes `blur-fade`, `border-beam`, `magic-card`, `number-ticker`, `shimmer-button`, `shine-border` copiados para `web/src/components/magicui/` | MIT (Copyright (c) 2023 Dillion Verma, https://magicui.design) |

Ferramentas só de build (não vão para o binário): `vite`, `@vitejs/plugin-react-swc`, `@tailwindcss/vite`, `typescript` (MIT / Apache-2.0).

## Programa externo (não é dependência do código)

| Programa | Licença | Uso |
|---|---|---|
| **ffmpeg** (pacote `ffmpeg` do Alpine na imagem Docker) | LGPL-2.1+/GPL (a compilação do Alpine inclui partes GPL) | chamado como programa separado para converter áudio em voz (ogg/opus), imagem em figurinha (WebP) e ler a prévia de vídeo. Não é ligado ao binário do Inova Conecta Go. Opcional: sem ele, áudio só em ogg/opus, figurinha só em WebP e vídeo sem prévia. |

## Como atualizar esta lista

Ao adicionar ou atualizar dependência, rode `go list -deps -f '{{with .Module}}{{.Path}}@{{.Version}}{{end}}' ./... | sort -u` e confira o arquivo LICENSE de cada módulo novo em `$(go env GOMODCACHE)`.
