// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package config lê a configuração do Inova Conecta Go das variáveis de ambiente.
//
// Para desenvolvimento, um arquivo .env na pasta atual é lido, sem sobrescrever
// variáveis que já existam no ambiente.
package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	// Porta HTTP da API.
	Port string
	// Endereço do Postgres (ex.: postgres://usuario:senha@host:5432/banco?sslmode=disable).
	DatabaseURL string
	// Chave global: acesso total à API. Vem do Docker Compose em produção.
	GlobalAPIKey string
	// Quantos QR codes sem leitura são aceitos antes de encerrar a sessão de vez.
	QRMaxCodes int
	// Valor pedido em QR_MAX_CODES quando passou do teto (para avisar no log).
	QRMaxCodesRequested int
	// Intervalo entre uma sessão e outra ao reconectar tudo na subida.
	RestoreDelay time.Duration
	// Nível de log do Inova Conecta Go (debug, info, warn, error).
	LogLevel string
	// Nível de log da biblioteca whatsmeow (é muito verbosa em debug).
	LibLogLevel string
	// Nome do aparelho mostrado em "Aparelhos conectados" no celular.
	DeviceName string
	// Chave que criptografa a chave de cada conexão no banco.
	TokenEncryptionKey string
	// RabbitMQ (opcional). Vazio: eventos só por webhook.
	AMQPURL string
	// Nome das filas: "descriptive" (padrão: <empresa>.<conexão>.<id>.<evento>) ou
	// "classic" (<id>.<evento>, igual à Evolution Go).
	QueueNaming string
	// Antes de enviar, conferir se o número tem conta (rotas da Evolution Go).
	CheckUserExists bool
	// Tamanho máximo de uma mídia para envio, em MB.
	MediaMaxMB int
	// Executável do ffmpeg (áudio de voz, figurinha, prévia de vídeo).
	FFmpegPath string
	// Painel web em /painel/ (padrão: ligado).
	PanelEnabled bool
	// Servidor MCP em /mcp para IA operar as conexões (padrão: desligado).
	MCPEnabled bool
	// MCP só com ferramentas de leitura.
	MCPReadOnly bool
	// Origens que podem chamar a API pelo navegador (painel hospedado em outro
	// endereço). Vazio: só o próprio servidor.
	CORSOrigins []string
	// Formato do log: "text" (leitura humana) ou "json" (coletores de log).
	LogFormat string
	// Chave só para GET /metrics (Prometheus). Vazia: só a chave global abre.
	MetricsKey string
	// Limite inicial de mensagens por fila do RabbitMQ (0 = sem limite). Depois
	// de trocado pelo painel, vale o gravado no banco.
	QueueMaxLength int
	// API de administração do RabbitMQ (política do limite). Vazio: mesmo host
	// e usuário do AMQP_URL, porta 15672.
	RabbitMQManagementURL string
	// Redes internas que o servidor pode buscar (webhook, mídia por URL, prévia
	// de link, foto): CIDRs ou IPs separados por vírgula. Vazio: só internet pública.
	OutboundAllowNetworks string
	// Valor inicial da proteção de endereços internos (SSRF). Padrão: desligada;
	// depois quem manda é o painel (aba Segurança).
	OutboundProtection bool
	// Proxies de confiança na frente do serviço (HAProxy, Nginx...): CIDRs ou IPs.
	// Só deles o IP real do cliente é lido de X-Forwarded-For / X-Real-IP.
	TrustedProxies string
	// Endereço que recebe o sinal de vida anônimo (código da instalação, versão
	// e o e-mail de contato opcional). Padrão: o servidor de licenças do projeto
	// (DefaultHeartbeatURL). "off" (ou false, 0, none) desliga: nada é enviado.
	HeartbeatURL string
}

// MaxQRCodes é o teto de QR codes por pareamento: depois do 4º sem leitura, a
// conexão para (status qr_expired) e só volta com um novo pedido de conexão.
const MaxQRCodes = 4

// MinGlobalKeyLength é o tamanho mínimo da GLOBAL_API_KEY.
const MinGlobalKeyLength = 32

func Load() (Config, error) {
	loadDotEnv(".env")

	c := Config{
		Port:         env("PORT", "8095"),
		DatabaseURL:  os.Getenv("DATABASE_URL"),
		GlobalAPIKey: os.Getenv("GLOBAL_API_KEY"),
		LogLevel:     strings.ToLower(env("LOG_LEVEL", "info")),
		LibLogLevel:  strings.ToLower(env("LIB_LOG_LEVEL", "warn")),
		DeviceName:   env("DEVICE_NAME", "Inova Conecta"),

		TokenEncryptionKey:    os.Getenv("TOKEN_ENCRYPTION_KEY"),
		AMQPURL:               os.Getenv("AMQP_URL"),
		QueueNaming:           strings.ToLower(env("QUEUE_NAMING", "descriptive")),
		CheckUserExists:       strings.ToLower(env("CHECK_USER_EXISTS", "true")) != "false",
		FFmpegPath:            env("FFMPEG_PATH", "ffmpeg"),
		PanelEnabled:          strings.ToLower(env("PANEL_ENABLED", "true")) != "false",
		MCPEnabled:            strings.ToLower(env("MCP_ENABLED", "false")) == "true",
		MCPReadOnly:           strings.ToLower(env("MCP_READONLY", "false")) == "true",
		CORSOrigins:           strings.Split(os.Getenv("CORS_ORIGINS"), ","),
		LogFormat:             strings.ToLower(env("LOG_FORMAT", "text")),
		MetricsKey:            os.Getenv("METRICS_KEY"),
		RabbitMQManagementURL: os.Getenv("RABBITMQ_MANAGEMENT_URL"),
		OutboundAllowNetworks: os.Getenv("OUTBOUND_ALLOW_NETWORKS"),
		OutboundProtection:    strings.ToLower(env("OUTBOUND_PROTECTION", "false")) == "true",
		TrustedProxies:        os.Getenv("TRUSTED_PROXIES"),
		HeartbeatURL:          heartbeatURL(os.Getenv("HEARTBEAT_URL")),
	}
	if c.QueueNaming != "classic" && c.QueueNaming != "descriptive" {
		return c, errors.New(`QUEUE_NAMING precisa ser "classic" ou "descriptive"`)
	}
	if c.LogFormat != "text" && c.LogFormat != "json" {
		return c, errors.New(`LOG_FORMAT precisa ser "text" ou "json"`)
	}
	if c.MetricsKey != "" && len(c.MetricsKey) < 16 {
		return c, errors.New("METRICS_KEY precisa ter pelo menos 16 caracteres (ou ficar vazia)")
	}
	if len(c.TokenEncryptionKey) < 16 {
		return c, errors.New("TOKEN_ENCRYPTION_KEY é obrigatória e precisa ter pelo menos 16 caracteres")
	}

	var err error
	if c.QRMaxCodes, err = envInt("QR_MAX_CODES", MaxQRCodes); err != nil {
		return c, err
	}
	delayMs, err := envInt("RESTORE_DELAY_MS", 300)
	if err != nil {
		return c, err
	}
	c.RestoreDelay = time.Duration(delayMs) * time.Millisecond
	if c.QueueMaxLength, err = envInt("QUEUE_MAX_LENGTH", 0); err != nil {
		return c, err
	}
	if c.QueueMaxLength < 0 {
		return c, errors.New("QUEUE_MAX_LENGTH precisa ser 0 (sem limite) ou mais")
	}
	if c.MediaMaxMB, err = envInt("MEDIA_MAX_MB", 100); err != nil {
		return c, err
	}
	if c.MediaMaxMB < 1 {
		return c, errors.New("MEDIA_MAX_MB precisa ser 1 ou mais")
	}

	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL é obrigatória")
	}
	// 32 caracteres: a chave que abre tudo precisa resistir a chute (gere com
	// openssl rand -hex 32, que dá 64).
	if len(c.GlobalAPIKey) < MinGlobalKeyLength {
		return c, fmt.Errorf("GLOBAL_API_KEY é obrigatória e precisa ter pelo menos %d caracteres (gere com: openssl rand -hex 32)", MinGlobalKeyLength)
	}
	if c.QRMaxCodes < 1 {
		return c, errors.New("QR_MAX_CODES precisa ser 1 ou mais")
	}
	if c.QRMaxCodes > MaxQRCodes {
		c.QRMaxCodesRequested, c.QRMaxCodes = c.QRMaxCodes, MaxQRCodes
	}
	return c, nil
}

// DefaultHeartbeatURL é o servidor de licenças do projeto (recebe o sinal de vida).
const DefaultHeartbeatURL = "https://telemetria.inovaweb.com.br/heartbeat.php"

// heartbeatURL: vazio = padrão; off/false/0/none/disabled = desligado ("").
func heartbeatURL(v string) string {
	v = strings.TrimSpace(v)
	switch strings.ToLower(v) {
	case "":
		return DefaultHeartbeatURL
	case "off", "false", "0", "none", "disabled":
		return ""
	}
	return v
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) (int, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s precisa ser um número inteiro", key)
	}
	return n, nil
}

// loadDotEnv lê linhas CHAVE=valor. Linhas vazias e comentários (#) são ignorados.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.Trim(strings.TrimSpace(val), `"'`)
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, val)
		}
	}
}
