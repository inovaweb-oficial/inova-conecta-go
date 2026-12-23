// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Inova Conecta Go: API para gerenciar conexões multiaparelho sobre a biblioteca whatsmeow.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"inova-conecta-go/internal/alerts"
	"inova-conecta-go/internal/authguard"
	"inova-conecta-go/internal/backup"
	"inova-conecta-go/internal/compat"
	"inova-conecta-go/internal/config"
	"inova-conecta-go/internal/database"
	"inova-conecta-go/internal/health"
	"inova-conecta-go/internal/heartbeat"
	"inova-conecta-go/internal/httpapi"
	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/live"
	"inova-conecta-go/internal/logbuf"
	"inova-conecta-go/internal/mcpaudit"
	"inova-conecta-go/internal/mcpsrv"
	"inova-conecta-go/internal/media"
	"inova-conecta-go/internal/netguard"
	"inova-conecta-go/internal/outbound"
	"inova-conecta-go/internal/panel"
	"inova-conecta-go/internal/queuelimit"
	"inova-conecta-go/internal/secret"
	"inova-conecta-go/internal/serverconf"
	"inova-conecta-go/internal/session"
)

// version é preenchida no build: -ldflags "-X main.version=1.0.0".
var version = "dev"

// heartbeatURL é o servidor do projeto que recebe o sinal de vida anônimo. Não há
// configuração para trocar ou desligar; para testar com um receptor local, use
// -ldflags "-X main.heartbeatURL=http://127.0.0.1:8098/heartbeat.php".
var heartbeatURL = "https://telemetria.inovaweb.com.br/heartbeat.php"

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("configuração inválida", "erro", err)
		os.Exit(1)
	}
	// Bloqueio de endereços internos (SSRF) em tudo o que o servidor busca a
	// partir de URLs da API; OUTBOUND_ALLOW_NETWORKS libera redes de confiança.
	netguard.SetEnabled(cfg.OutboundProtection) // padrão: desligada (o painel liga)
	if err := netguard.Configure(cfg.OutboundAllowNetworks); err != nil {
		slog.Error("configuração inválida", "erro", err)
		os.Exit(1)
	}
	// Os últimos 2.000 registros ficam em memória (GET /logs, painel e MCP), sem segredos.
	logs := logbuf.New(2000)
	logOpts := &slog.HandlerOptions{Level: session.ParseLevel(cfg.LogLevel)}
	var out slog.Handler = slog.NewTextHandler(os.Stdout, logOpts)
	if cfg.LogFormat == "json" {
		out = slog.NewJSONHandler(os.Stdout, logOpts)
	}
	log := slog.New(logbuf.NewHandler(out, logs))
	log.Info("iniciando Inova Conecta Go", "versao", version, "porta", cfg.Port)
	if cfg.QRMaxCodesRequested > 0 {
		log.Warn("QR_MAX_CODES acima do máximo; usando o máximo", "pedido", cfg.QRMaxCodesRequested, "usado", cfg.QRMaxCodes)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("banco indisponível", "erro", err)
		os.Exit(1)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db); err != nil {
		log.Error("falha ao preparar o banco", "erro", err)
		os.Exit(1)
	}

	box, err := secret.New(cfg.TokenEncryptionKey)
	if err != nil {
		log.Error("chave de criptografia inválida", "erro", err)
		os.Exit(1)
	}
	// Tabelas das sessões prontas e, se alguém confirmou uma restauração no painel,
	// troca o banco agora: nada leu nem abriu nada ainda.
	if err := session.PrepareStore(ctx, db, log); err != nil {
		log.Error("falha ao preparar as tabelas das sessões", "erro", err)
		os.Exit(1)
	}
	backups := backup.New(db, box, log, backup.Options{
		Dir: cfg.BackupDir, Key: cfg.TokenEncryptionKey, Version: version, HTTP: netguard.Client(30*time.Minute, false),
	})
	backups.ApplyPending(ctx)
	repo := instances.NewRepository(db, box)
	// Avisos em tempo real para o painel (SSE em /server/events).
	hub := live.New()
	repo.OnChange(hub.InstanceChanged)

	// Entregador de eventos: RabbitMQ (se configurado) + webhook + fila de saída.
	var rabbit *outbound.Rabbit
	if cfg.AMQPURL != "" {
		rabbit = outbound.NewRabbit(cfg.AMQPURL, log)
		defer rabbit.Close()
	} else {
		log.Warn("AMQP_URL vazia: eventos só por webhook")
	}
	dispatcher := outbound.NewDispatcher(db, rabbit, log)
	if err := dispatcher.Start(ctx); err != nil {
		log.Error("falha ao iniciar o entregador de eventos", "erro", err)
		os.Exit(1)
	}
	log.Info("nome das filas", "formato", cfg.QueueNaming)

	manager, err := session.NewManager(ctx, db, repo, dispatcher, log, session.Options{
		QRMaxCodes:   cfg.QRMaxCodes,
		RestoreDelay: cfg.RestoreDelay,
		LibLogLevel:  cfg.LibLogLevel,
		DeviceName:   cfg.DeviceName,
		QueueNaming:  cfg.QueueNaming,
	})
	if err != nil {
		log.Error("falha ao iniciar o gerente de sessões", "erro", err)
		os.Exit(1)
	}
	// Chave da conexão regravada (TOKEN_ENCRYPTION_KEY trocada): a sessão aberta
	// recarrega a chave para os eventos voltarem a sair com instanceToken.
	repo.OnTokenRepaired(func(id, name string) {
		log.Warn("chave da conexão regravada com a TOKEN_ENCRYPTION_KEY atual", "instancia", name)
		go func() {
			if err := manager.ApplyProfile(context.Background(), id); err != nil {
				log.Warn("não foi possível recarregar a chave na sessão", "instancia", name, "erro", err)
			}
		}()
	})

	// Saúde do número: acompanha os envios e as respostas de cada conexão.
	numbers, err := health.New(ctx, db, repo, log)
	if err != nil {
		log.Warn("saúde do número desligada", "erro", err)
		numbers = nil
	} else {
		manager.SetActivity(numbers)
	}

	ffmpeg := media.NewFFmpeg(cfg.FFmpegPath)
	if ffmpeg.Available() {
		log.Info("ffmpeg encontrado", "caminho", ffmpeg.Path())
	} else {
		log.Warn("ffmpeg não encontrado: áudio só em ogg/opus, figurinha só em WebP e vídeo sem prévia", "FFMPEG_PATH", cfg.FFmpegPath)
	}

	api := httpapi.New(repo, manager, log, cfg.GlobalAPIKey, version)
	api.AllowOrigins(cfg.CORSOrigins)
	api.SetMetricsKey(cfg.MetricsKey)
	ffmpegPath := ""
	if ffmpeg.Available() {
		ffmpegPath = ffmpeg.Path()
	}
	api.SetObservability(logs, dispatcher, httpapi.Info{
		FFmpeg: ffmpegPath, QueueNaming: cfg.QueueNaming, QRMaxCodes: cfg.QRMaxCodes,
		Panel: cfg.PanelEnabled, MCP: cfg.MCPEnabled, MCPReadOnly: cfg.MCPReadOnly,
	})
	register := []func(*http.ServeMux){
		// Rotas no formato da Evolution Go (o braço do InovaWeb comanda por elas).
		compat.New(repo, manager, log, compat.Options{
			GlobalKey: cfg.GlobalAPIKey, DeviceName: cfg.DeviceName, CheckUserExists: cfg.CheckUserExists,
			MediaMaxBytes: int64(cfg.MediaMaxMB) << 20, FFmpeg: ffmpeg,
		}).Register,
	}
	if cfg.PanelEnabled {
		register = append(register, panel.Register)
		log.Info("painel web em /painel/")
	}

	// MCP: sempre publicado em /mcp, mas só responde quando ligado (no painel,
	// sem reiniciar; MCP_ENABLED/MCP_READONLY valem até alguém mudar por lá).
	flags, err := serverconf.Load(ctx, db, cfg.MCPEnabled, cfg.MCPReadOnly, cfg.QueueMaxLength)
	if err != nil {
		log.Warn("não foi possível ler as configurações salvas do servidor; usando as variáveis de ambiente", "erro", err)
	}
	api.SetFlags(flags)

	// Limite de mensagens por fila do RabbitMQ (política max-length + drop-head),
	// trocado pelo painel. Na subida confere/grava a política; o vigia avisa as
	// filas que chegaram ao limite.
	limiter, err := queuelimit.New(cfg.AMQPURL, cfg.RabbitMQManagementURL, log)
	if err != nil {
		log.Warn("limite das filas desligado", "erro", err)
	} else if limiter != nil {
		if err := limiter.Want(ctx, flags.QueueMaxLength()); err != nil {
			log.Warn("não foi possível aplicar o limite das filas agora; tento de novo a cada minuto", "erro", err)
		}
		go limiter.Run(ctx, time.Minute)
	}
	api.SetQueueLimiter(limiter)

	// Limite de tentativas com chave errada (regras no banco, trocadas pelo painel).
	guard, err := authguard.New(ctx, db, cfg.TrustedProxies, log)
	if err != nil {
		log.Error("configuração inválida", "erro", err)
		os.Exit(1)
	}
	api.SetGuard(guard, strings.TrimSpace(cfg.TrustedProxies) != "")
	api.SetLive(hub)
	api.SetBackups(backups)
	// Alertas (Telegram, webhook, e-mail) de conexão fora do ar e de backup que falhou.
	alert := alerts.New(db, box, repo, netguard.Client(25*time.Second, false), log)
	backups.OnResult(alert.BackupResult)
	api.SetAlerts(alert)
	if numbers != nil {
		numbers.Changed, numbers.Alert = hub.InstanceChanged, alert.HealthChanged
		api.SetHealth(numbers)
		go numbers.Run(ctx)
	}
	go alert.Run(ctx)
	go backups.Run(ctx)

	// E-mail de contato opcional (tela de boas-vindas e rodapé do painel) e sinal
	// de vida anônimo para o servidor do projeto. Falha no envio só vai para o log.
	if hb, err := heartbeat.New(ctx, db, heartbeatURL, version, netguard.Client(15*time.Second, false), log); err != nil {
		log.Warn("e-mail de contato e sinal de vida indisponíveis", "erro", err)
	} else {
		api.SetContact(hb)
		go hb.Run(ctx)
	}

	// Auditoria do MCP (90 dias) e reinício pedido pela API/MCP: encerra com
	// calma (mesmo caminho do SIGTERM); o Docker (restart: unless-stopped) sobe de novo.
	audit := mcpaudit.New(db, log)
	go audit.Cleanup(ctx)
	api.SetOperations(audit, func() {
		log.Warn("reiniciando a pedido da API/MCP")
		stop()
	})
	mcpServer := mcpsrv.New(repo, log, mcpsrv.Options{GlobalKey: cfg.GlobalAPIKey, Version: version, Flags: flags, Audit: audit})
	register = append(register, mcpServer.Register)
	log.Info("servidor MCP em /mcp", "ligado", flags.MCPEnabled(), "somente_leitura", flags.MCPReadOnly())
	handler := api.Handler(register...)
	// As ferramentas do MCP chamam a própria API por dentro.
	mcpServer.SetBackend(handler)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		// Mídia grande (até MEDIA_MAX_MB) sobe e é convertida dentro da requisição;
		// o braço espera até 120 s pela resposta.
		ReadTimeout:  3 * time.Minute,
		WriteTimeout: 4 * time.Minute,
		IdleTimeout:  120 * time.Second,
	}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("servidor HTTP parou", "erro", err)
			stop()
		}
	}()

	// Reconecta as sessões salvas em segundo plano; a API já responde enquanto isso.
	go manager.RestoreAll(ctx)

	// Limpezas de hora em hora (e uma na subida): status de mensagens (30 dias),
	// histórico (7 dias) e filas do RabbitMQ de conexões apagadas que ficaram
	// para trás (RabbitMQ fora na hora de apagar).
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			if n, err := repo.PurgeStatus(ctx); err == nil && n > 0 {
				log.Info("status antigos de mensagens apagados", "total", n)
			}
			if n, err := repo.PurgePolls(ctx); err == nil && n > 0 {
				log.Info("enquetes antigas apagadas", "total", n)
			}
			if n, err := repo.PurgeHistory(ctx); err == nil && n > 0 {
				log.Info("histórico de status antigo apagado", "total", n)
			}
			dispatcher.CleanupQueues(ctx)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()

	<-ctx.Done()
	log.Info("desligando")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	manager.Shutdown()
	if numbers != nil {
		_ = numbers.Flush(shutdownCtx)
	}
}
