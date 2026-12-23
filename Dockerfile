# Versões fixas e exatas (atualizar de propósito, nunca "a mais nova do dia").

# Etapa 1: painel web (React + Vite) -> internal/panel/web
FROM --platform=$BUILDPLATFORM node:26.15.0-alpine3.25 AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json web/.npmrc ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# Etapa 2: compilar o binário (com o painel embutido)
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine3.25 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/internal/panel/web ./internal/panel/web
ARG VERSION=dev
# Compila para o processador de destino (amd64 ou arm64) sem emulação.
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/inova-conecta-go ./cmd/inova-conecta-go

# Etapa 3: imagem final pequena, sem compilador, usuário sem privilégios
FROM alpine:3.25.0
# ffmpeg: áudio de voz (ogg/opus), figurinha (WebP) e prévia de vídeo.
RUN apk add --no-cache ca-certificates tzdata ffmpeg && adduser -D -H -u 10001 conecta \
  && install -d -o conecta -g conecta -m 700 /backups
COPY --from=build /out/inova-conecta-go /usr/local/bin/inova-conecta-go
COPY LICENSE NOTICE THIRD_PARTY_LICENSES.md /usr/share/doc/inova-conecta-go/
USER conecta
ENV PORT=8095 BACKUP_DIR=/backups
EXPOSE 8095
# /health responde 503 se o banco não responder; o Docker marca "unhealthy".
HEALTHCHECK --interval=15s --timeout=5s --start-period=30s --retries=3 \
  CMD wget -q -O /dev/null "http://127.0.0.1:${PORT}/health" || exit 1
# O próprio programa trata o SIGTERM: fecha a API e desliga as conexões sem
# perder a sessão (elas voltam sozinhas na próxima subida).
STOPSIGNAL SIGTERM
ENTRYPOINT ["/usr/local/bin/inova-conecta-go"]
