// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package database abre a conexão com o Postgres e cria as tabelas do Inova Conecta Go.
//
// As tabelas de sessão da whatsmeow (prefixo whatsmeow_) são criadas pela própria
// biblioteca, no mesmo banco.
package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func Open(ctx context.Context, url string) (*sql.DB, error) {
	db, err := sql.Open("pgx", url)
	if err != nil {
		return nil, fmt.Errorf("abrir banco: %w", err)
	}
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(5)
	db.SetConnMaxIdleTime(5 * time.Minute)

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		db.Close()
		return nil, fmt.Errorf("conectar ao banco: %w", err)
	}
	return db, nil
}

// Cada passo é idempotente: pode rodar em toda subida.
var migrations = []string{
	`CREATE TABLE IF NOT EXISTS ic_instances (
		id            TEXT PRIMARY KEY,
		name          TEXT NOT NULL UNIQUE,
		token_hash    TEXT NOT NULL,
		jid           TEXT,
		status        TEXT NOT NULL DEFAULT 'created',
		status_reason TEXT NOT NULL DEFAULT '',
		auto_connect  BOOLEAN NOT NULL DEFAULT FALSE,
		qr_count      INTEGER NOT NULL DEFAULT 0,
		created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
		updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
	)`,
	`CREATE INDEX IF NOT EXISTS ic_instances_auto_connect_idx
		ON ic_instances (created_at) WHERE auto_connect AND jid IS NOT NULL`,

	// Fase 2: chave criptografada, empresa e configuração de eventos.
	`ALTER TABLE ic_instances
		ADD COLUMN IF NOT EXISTS token_enc        TEXT    NOT NULL DEFAULT '',
		ADD COLUMN IF NOT EXISTS tenant           TEXT    NOT NULL DEFAULT '',
		ADD COLUMN IF NOT EXISTS webhook_url      TEXT    NOT NULL DEFAULT '',
		ADD COLUMN IF NOT EXISTS events           TEXT    NOT NULL DEFAULT '',
		ADD COLUMN IF NOT EXISTS rabbitmq_enabled BOOLEAN NOT NULL DEFAULT FALSE,
		ADD COLUMN IF NOT EXISTS always_online    BOOLEAN NOT NULL DEFAULT FALSE,
		ADD COLUMN IF NOT EXISTS reject_call      BOOLEAN NOT NULL DEFAULT FALSE,
		ADD COLUMN IF NOT EXISTS read_messages    BOOLEAN NOT NULL DEFAULT FALSE,
		ADD COLUMN IF NOT EXISTS ignore_groups    BOOLEAN NOT NULL DEFAULT FALSE,
		ADD COLUMN IF NOT EXISTS ignore_status    BOOLEAN NOT NULL DEFAULT FALSE`,

	// Fila de saída: eventos que não puderam ser entregues na hora (RabbitMQ ou
	// webhook fora). Um entregador manda depois, na ordem, por destino.
	`CREATE TABLE IF NOT EXISTS ic_outbox (
		id              BIGSERIAL PRIMARY KEY,
		instance_id     TEXT        NOT NULL,
		target          TEXT        NOT NULL,
		destination     TEXT        NOT NULL,
		payload         BYTEA       NOT NULL,
		attempts        INTEGER     NOT NULL DEFAULT 0,
		next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
		last_error      TEXT        NOT NULL DEFAULT '',
		created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
	)`,
	// Cada destino de cada conexão lê só a sua parte, na ordem.
	`CREATE INDEX IF NOT EXISTS ic_outbox_lane_idx ON ic_outbox (instance_id, target, id)`,

	// Fase 3 (compatibilidade com a Evolution Go): nome pode repetir (várias
	// empresas com uma "Comercial"); quem identifica é a ID e a chave (única).
	`ALTER TABLE ic_instances DROP CONSTRAINT IF EXISTS ic_instances_name_key`,
	`CREATE UNIQUE INDEX IF NOT EXISTS ic_instances_token_hash_idx ON ic_instances (token_hash)`,
	`ALTER TABLE ic_instances ADD COLUMN IF NOT EXISTS msg_reject_call TEXT NOT NULL DEFAULT ''`,

	// Status das mensagens enviadas pela API (rota /message/status), atualizado
	// pelos recibos. Guardado por 30 dias.
	`CREATE TABLE IF NOT EXISTS ic_message_status (
		instance_id TEXT        NOT NULL,
		message_id  TEXT        NOT NULL,
		chat        TEXT        NOT NULL DEFAULT '',
		status      TEXT        NOT NULL,
		source      TEXT        NOT NULL DEFAULT '',
		created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
		updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
		PRIMARY KEY (instance_id, message_id)
	)`,
	`CREATE INDEX IF NOT EXISTS ic_message_status_updated_idx ON ic_message_status (updated_at)`,

	// Proxy por conexão (Fase 4). A senha fica criptografada como a chave.
	`ALTER TABLE ic_instances
		ADD COLUMN IF NOT EXISTS proxy_protocol TEXT NOT NULL DEFAULT '',
		ADD COLUMN IF NOT EXISTS proxy_host     TEXT NOT NULL DEFAULT '',
		ADD COLUMN IF NOT EXISTS proxy_port     TEXT NOT NULL DEFAULT '',
		ADD COLUMN IF NOT EXISTS proxy_user     TEXT NOT NULL DEFAULT '',
		ADD COLUMN IF NOT EXISTS proxy_pass_enc TEXT NOT NULL DEFAULT ''`,

	// Histórico de status de cada conexão (diagnóstico), guardado por 7 dias.
	`CREATE TABLE IF NOT EXISTS ic_instance_events (
		id          BIGSERIAL   PRIMARY KEY,
		instance_id TEXT        NOT NULL,
		status      TEXT        NOT NULL,
		reason      TEXT        NOT NULL DEFAULT '',
		at          TIMESTAMPTZ NOT NULL DEFAULT now()
	)`,
	`CREATE INDEX IF NOT EXISTS ic_instance_events_instance_idx ON ic_instance_events (instance_id, id DESC)`,
	`CREATE INDEX IF NOT EXISTS ic_instance_events_at_idx ON ic_instance_events (at)`,

	// Tudo o que uma IA fez pelo MCP (auditoria, 90 dias).
	`CREATE TABLE IF NOT EXISTS ic_mcp_audit (
		id       BIGSERIAL PRIMARY KEY,
		at       TIMESTAMPTZ NOT NULL DEFAULT now(),
		tool     TEXT        NOT NULL,
		instance TEXT        NOT NULL DEFAULT '',
		caller   TEXT        NOT NULL DEFAULT '',
		outcome  TEXT        NOT NULL DEFAULT '',
		detail   TEXT        NOT NULL DEFAULT ''
	)`,
	`CREATE INDEX IF NOT EXISTS ic_mcp_audit_at_idx ON ic_mcp_audit (at)`,

	// Configurações do servidor trocadas pelo painel (ex.: ligar o MCP).
	`CREATE TABLE IF NOT EXISTS ic_settings (
		key        TEXT PRIMARY KEY,
		value      TEXT        NOT NULL,
		updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`,

	// Filas do RabbitMQ que o serviço criou para cada conexão. Ao apagar a
	// conexão, as filas dela são apagadas também (e, se o RabbitMQ estiver fora,
	// a limpeza tenta de novo depois). Guarda também nomes antigos (conexão ou
	// empresa renomeada).
	`CREATE TABLE IF NOT EXISTS ic_instance_queues (
		instance_id TEXT        NOT NULL,
		queue       TEXT        NOT NULL,
		created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
		PRIMARY KEY (instance_id, queue)
	)`,

	// Importação de conversas (histórico) no próximo pareamento: período e se
	// inclui grupos. Limpo quando a importação termina.
	`ALTER TABLE ic_instances
		ADD COLUMN IF NOT EXISTS history_from   TIMESTAMPTZ,
		ADD COLUMN IF NOT EXISTS history_to     TIMESTAMPTZ,
		ADD COLUMN IF NOT EXISTS history_groups BOOLEAN NOT NULL DEFAULT FALSE`,

	// Mensagens temporárias: o tempo de cada conversa (em segundos), para as
	// mensagens enviadas pela API saírem com o mesmo tempo. Sem isso, quem recebe
	// vê "esta mensagem não vai desaparecer". Só guarda conversas com tempo ligado.
	`CREATE TABLE IF NOT EXISTS ic_chat_ephemeral (
		instance_id TEXT        NOT NULL,
		chat        TEXT        NOT NULL,
		seconds     INTEGER     NOT NULL,
		updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
		PRIMARY KEY (instance_id, chat)
	)`,

	// Opções de cada enquete (enviada ou recebida), para traduzir o voto: o voto
	// decifrado traz só o SHA-256 de cada opção escolhida. Guardado por 30 dias.
	`CREATE TABLE IF NOT EXISTS ic_polls (
		instance_id TEXT        NOT NULL,
		message_id  TEXT        NOT NULL,
		name        TEXT        NOT NULL DEFAULT '',
		options     JSONB       NOT NULL,
		created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
		PRIMARY KEY (instance_id, message_id)
	)`,
	`CREATE INDEX IF NOT EXISTS ic_polls_created_idx ON ic_polls (created_at)`,

	// Alertas: situação de cada conexão (o que já foi avisado) e avisos que
	// esperam para sair (Telegram, webhook, e-mail), guardados por 24 horas.
	`CREATE TABLE IF NOT EXISTS ic_alert_state (
		instance_id TEXT        PRIMARY KEY,
		kind        TEXT        NOT NULL,
		since       TIMESTAMPTZ NOT NULL,
		alerted     TEXT        NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS ic_alert_queue (
		id              BIGSERIAL   PRIMARY KEY,
		channel         TEXT        NOT NULL,
		payload         TEXT        NOT NULL,
		attempts        INTEGER     NOT NULL DEFAULT 0,
		next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
		created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
	)`,

	// Saúde do número: hora real da entrega e quais envios contam (conteúdo novo
	// para uma pessoa; edição, apagada, reação, grupo e status não contam).
	`ALTER TABLE ic_message_status
		ADD COLUMN IF NOT EXISTS delivered_at TIMESTAMPTZ,
		ADD COLUMN IF NOT EXISTS counted      BOOLEAN NOT NULL DEFAULT FALSE`,
	`CREATE INDEX IF NOT EXISTS ic_message_status_counted_idx ON ic_message_status (created_at) WHERE counted`,
	// Contatos já conhecidos de cada conexão, com o número embaralhado: cold_at =
	// a primeira mensagem partiu da API; replied_at = primeira resposta.
	`CREATE TABLE IF NOT EXISTS ic_health_contacts (
		instance_id TEXT        NOT NULL,
		contact     BYTEA       NOT NULL,
		cold_at     TIMESTAMPTZ,
		replied_at  TIMESTAMPTZ,
		in_at       TIMESTAMPTZ,
		seen_at     TIMESTAMPTZ NOT NULL,
		PRIMARY KEY (instance_id, contact)
	)`,
	`CREATE INDEX IF NOT EXISTS ic_health_contacts_cold_idx ON ic_health_contacts (cold_at) WHERE cold_at IS NOT NULL`,
	// Contagens por dia (90 dias) e situação atual de cada conexão.
	`CREATE TABLE IF NOT EXISTS ic_health_days (
		instance_id  TEXT    NOT NULL,
		day          DATE    NOT NULL,
		sent         INTEGER NOT NULL DEFAULT 0,
		checked      INTEGER NOT NULL DEFAULT 0,
		undelivered  INTEGER NOT NULL DEFAULT 0,
		new_contacts INTEGER NOT NULL DEFAULT 0,
		replied      INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (instance_id, day)
	)`,
	`CREATE TABLE IF NOT EXISTS ic_health_state (
		instance_id TEXT PRIMARY KEY,
		data        TEXT NOT NULL
	)`,
}

func Migrate(ctx context.Context, db *sql.DB) error {
	for i, stmt := range migrations {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migração %d: %w", i+1, err)
		}
	}
	return nil
}
