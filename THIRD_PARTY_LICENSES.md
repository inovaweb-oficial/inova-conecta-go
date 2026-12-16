# Third-party licenses

**English** · **[Português (Brasil)](docs/pt-BR/THIRD_PARTY_LICENSES.md)**

Inova Conecta Go is **GPL-3.0** (GPL-3.0-only, with the additional terms in `NOTICE`). All the licenses below are compatible with it (MIT, BSD, ISC, 0BSD, BlueOak, Apache-2.0 and MPL-2.0; whatsmeow and util do not declare "Incompatible With Secondary Licenses"). It uses the libraries below **as `go.mod` dependencies**: none of their files is copied into this repository. List generated from `go list -deps ./...` (dependencies that go into the binary).

## Note: copyleft

| Module | License | What it means |
|---|---|---|
| `go.mau.fi/whatsmeow` | **MPL-2.0** | File-level copyleft. Using it as a dependency does not change the license of our code. If we ever change a file **of whatsmeow itself**, that file stays MPL-2.0 and the change must be published. |
| `go.mau.fi/util` | **MPL-2.0** | Same rule as whatsmeow. |
| `go.mau.fi/libsignal` | **GPL-3.0** | Used by whatsmeow for encryption. That is why the whole of Inova Conecta Go is **GPL-3.0**: code, binary and Docker image. Anyone who receives the program is entitled to the corresponding source code. Running it only on your own servers is not distribution. |

## Permissive

| Module | License |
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
| `github.com/modelcontextprotocol/go-sdk` (MCP server) | Apache-2.0 (older parts still MIT, in transition) |
| `github.com/google/jsonschema-go` | MIT |
| `github.com/segmentio/encoding`, `github.com/segmentio/asm` | MIT |
| `github.com/yosida95/uritemplate/v3` | BSD-3-Clause |
| `golang.org/x/oauth2`, `golang.org/x/time` | BSD-3-Clause |

## Web panel (`web/`, compiled and embedded in the binary)

| Package | License |
|---|---|
| `react`, `react-dom`, `scheduler` | MIT |
| `framer-motion` (and `motion-dom`, `motion-utils`) | MIT |
| `lucide-react` (icons) | ISC |
| `clsx` | MIT |
| `tailwind-merge` | MIT |
| `tailwindcss` (build only) | MIT |
| **Magic UI** — components `blur-fade`, `border-beam`, `magic-card`, `number-ticker`, `shimmer-button`, `shine-border` copied into `web/src/components/magicui/` | MIT (Copyright (c) 2023 Dillion Verma, https://magicui.design) |

Build-only tools (not in the binary): `vite`, `@vitejs/plugin-react-swc`, `@tailwindcss/vite`, `typescript` (MIT / Apache-2.0).

## External program (not a code dependency)

| Program | License | Use |
|---|---|---|
| **ffmpeg** (Alpine `ffmpeg` package in the Docker image) | LGPL-2.1+/GPL (the Alpine build includes GPL parts) | run as a separate program to convert audio to voice notes (ogg/opus), images to stickers (WebP) and read video previews. It is not linked into the Inova Conecta Go binary. Optional: without it, audio only as ogg/opus, stickers only as WebP and videos without preview. |

## How to update this list

When adding or updating a dependency, run `go list -deps -f '{{with .Module}}{{.Path}}@{{.Version}}{{end}}' ./... | sort -u` and check the LICENSE file of each new module in `$(go env GOMODCACHE)`.
