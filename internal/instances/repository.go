// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package instances guarda o cadastro das conexões (instâncias) no Postgres.
package instances

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"inova-conecta-go/internal/secret"
)

type Status string

const (
	StatusCreated      Status = "created"      // criada, nunca conectou
	StatusConnecting   Status = "connecting"   // abrindo a conexão
	StatusQR           Status = "qr"           // esperando a leitura do QR ou do código
	StatusConnected    Status = "connected"    // conectada e pronta
	StatusReconnecting Status = "reconnecting" // caiu; a biblioteca está tentando voltar
	StatusDisconnected Status = "disconnected" // parada (pedido da API ou motor desligado)
	StatusLoggedOut    Status = "logged_out"   // saiu do aparelho; precisa parear de novo
	StatusQRExpired    Status = "qr_expired"   // limite de QR sem leitura; sessão apagada
	StatusBanned       Status = "banned"       // bloqueio temporário da conta
	StatusReplaced     Status = "replaced"     // outra conexão abriu com a mesma sessão
)

// ReasonAPILogout é o motivo gravado quando a própria API (ou o painel) sai do
// aparelho: não é um problema, então não gera alerta.
const ReasonAPILogout = "saída pedida pela API"

var (
	ErrNotFound   = errors.New("conexão não encontrada")
	ErrTokenTaken = errors.New("essa chave já é usada por outra conexão")
)

// Settings é a configuração de eventos e de comportamento da conexão.
type Settings struct {
	WebhookURL   string   `json:"webhookUrl"`
	Events       []string `json:"events"`
	RabbitMQ     bool     `json:"rabbitmq"`
	AlwaysOnline bool     `json:"alwaysOnline"`
	RejectCall   bool     `json:"rejectCall"`
	ReadMessages bool     `json:"readMessages"`
	IgnoreGroups bool     `json:"ignoreGroups"`
	IgnoreStatus bool     `json:"ignoreStatus"`
	// Texto enviado a quem ligou, quando RejectCall recusa a chamada.
	MsgRejectCall string `json:"msgRejectCall"`
}

type Instance struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Tenant       string   `json:"tenant"`
	JID          string   `json:"jid,omitempty"`
	Status       Status   `json:"status"`
	StatusReason string   `json:"statusReason,omitempty"`
	AutoConnect  bool     `json:"autoConnect"`
	QRCount      int      `json:"qrCount"`
	Settings     Settings `json:"settings"`
	Proxy        *Proxy   `json:"proxy,omitempty"`
	// Importação de conversas pedida para o próximo pareamento (nil = nenhuma).
	HistoryImport *HistoryImport `json:"historyImport,omitempty"`
	CreatedAt     time.Time      `json:"createdAt"`
	UpdatedAt     time.Time      `json:"updatedAt"`
}

type Repository struct {
	db  *sql.DB
	box *secret.Box
	// changed avisa (em tempo real, para o painel) que a conexão mudou.
	changed func(id string)
	// tokenRepaired avisa que a chave guardada foi regravada (ver FindByToken).
	tokenRepaired func(id, name string)
}

// OnTokenRepaired liga o aviso de chave regravada: a sessão aberta precisa
// recarregar a chave para voltar a mandar o instanceToken nos eventos.
func (r *Repository) OnTokenRepaired(fn func(id, name string)) { r.tokenRepaired = fn }

// OnChange liga o aviso de mudança (criar, apagar, status, configuração, proxy).
func (r *Repository) OnChange(fn func(id string)) { r.changed = fn }

func (r *Repository) notify(id string) {
	if r.changed != nil && id != "" {
		r.changed(id)
	}
}

func NewRepository(db *sql.DB, box *secret.Box) *Repository {
	return &Repository{db: db, box: box}
}

const columns = `id, name, tenant, COALESCE(jid, ''), status, status_reason, auto_connect, qr_count,
	webhook_url, events, rabbitmq_enabled, always_online, reject_call, read_messages, ignore_groups, ignore_status,
	msg_reject_call, created_at, updated_at, proxy_protocol, proxy_host, proxy_port, proxy_user, proxy_pass_enc <> '',
	history_from, history_to, history_groups`

type scanner interface {
	Scan(dest ...any) error
}

func scan(row scanner) (Instance, error) {
	var i Instance
	var events string
	var px Proxy
	var hFrom, hTo sql.NullTime
	var hGroups bool
	s := &i.Settings
	err := row.Scan(&i.ID, &i.Name, &i.Tenant, &i.JID, &i.Status, &i.StatusReason, &i.AutoConnect, &i.QRCount,
		&s.WebhookURL, &events, &s.RabbitMQ, &s.AlwaysOnline, &s.RejectCall, &s.ReadMessages, &s.IgnoreGroups, &s.IgnoreStatus,
		&s.MsgRejectCall, &i.CreatedAt, &i.UpdatedAt, &px.Protocol, &px.Host, &px.Port, &px.Username, &px.HasPassword,
		&hFrom, &hTo, &hGroups)
	if errors.Is(err, sql.ErrNoRows) {
		return i, ErrNotFound
	}
	s.Events = splitEvents(events)
	if px.Host != "" {
		i.Proxy = &px
	}
	if hFrom.Valid {
		i.HistoryImport = &HistoryImport{From: hFrom.Time, Groups: hGroups}
		if hTo.Valid {
			t := hTo.Time
			i.HistoryImport.To = &t
		}
	}
	return i, err
}

// CreateParams são os dados de uma conexão nova.
type CreateParams struct {
	Name     string
	Tenant   string
	Token    string // vazio: gera uma chave aleatória
	Settings Settings
}

// Create cadastra a conexão e devolve a chave dela em texto. No banco ficam o
// hash (para conferir) e uma cópia criptografada (para mandar no webhook).
func (r *Repository) Create(ctx context.Context, p CreateParams) (Instance, string, error) {
	token := p.Token
	if token == "" {
		var err error
		if token, err = NewToken(); err != nil {
			return Instance{}, "", err
		}
	}
	sealed, err := r.box.Seal(token)
	if err != nil {
		return Instance{}, "", err
	}
	s := p.Settings
	row := r.db.QueryRowContext(ctx,
		`INSERT INTO ic_instances (id, name, tenant, token_hash, token_enc, webhook_url, events, rabbitmq_enabled,
			always_online, reject_call, read_messages, ignore_groups, ignore_status, msg_reject_call)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14) RETURNING `+columns,
		newID(), p.Name, p.Tenant, HashToken(token), sealed, s.WebhookURL, joinEvents(s.Events), s.RabbitMQ,
		s.AlwaysOnline, s.RejectCall, s.ReadMessages, s.IgnoreGroups, s.IgnoreStatus, s.MsgRejectCall)
	inst, err := scan(row)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Instance{}, "", ErrTokenTaken
		}
		return Instance{}, "", err
	}
	r.notify(inst.ID)
	return inst, token, nil
}

// UpdateSettings troca a empresa e a configuração de eventos.
func (r *Repository) UpdateSettings(ctx context.Context, id, tenant string, s Settings) error {
	return r.exec(ctx, `UPDATE ic_instances SET tenant = $2, webhook_url = $3, events = $4, rabbitmq_enabled = $5,
		always_online = $6, reject_call = $7, read_messages = $8, ignore_groups = $9, ignore_status = $10, msg_reject_call = $11, updated_at = now()
		WHERE id = $1`,
		id, tenant, s.WebhookURL, joinEvents(s.Events), s.RabbitMQ, s.AlwaysOnline, s.RejectCall, s.ReadMessages, s.IgnoreGroups, s.IgnoreStatus, s.MsgRejectCall)
}

// Rename troca o nome da conexão. A ID, a chave e a sessão continuam as mesmas.
func (r *Repository) Rename(ctx context.Context, id, name string) error {
	return r.exec(ctx, `UPDATE ic_instances SET name = $2, updated_at = now() WHERE id = $1`, id, name)
}

// RotateToken troca a chave da conexão e devolve a nova.
func (r *Repository) RotateToken(ctx context.Context, id string) (string, error) {
	token, err := NewToken()
	if err != nil {
		return "", err
	}
	sealed, err := r.box.Seal(token)
	if err != nil {
		return "", err
	}
	return token, r.exec(ctx, `UPDATE ic_instances SET token_hash = $2, token_enc = $3, updated_at = now() WHERE id = $1`, id, HashToken(token), sealed)
}

// Token devolve a chave da conexão em texto ("" se for de antes da criptografia).
func (r *Repository) Token(ctx context.Context, id string) (string, error) {
	var sealed string
	err := r.db.QueryRowContext(ctx, `SELECT token_enc FROM ic_instances WHERE id = $1`, id).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil || sealed == "" {
		return "", err
	}
	return r.box.Open(sealed)
}

// CheckToken diz se a chave informada é a da conexão.
func (r *Repository) CheckToken(ctx context.Context, id, token string) (bool, error) {
	var stored string
	err := r.db.QueryRowContext(ctx, `SELECT token_hash FROM ic_instances WHERE id = $1`, id).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare([]byte(stored), []byte(HashToken(token))) == 1, nil
}

// FindByToken acha a conexão pela chave (rotas compatíveis com a Evolution Go,
// que identificam a conexão só pela chave no cabeçalho apikey).
//
// Se a cópia cifrada da chave não abre mais (TOKEN_ENCRYPTION_KEY trocada, ou
// conexão de antes da criptografia), ela é regravada com a chave atual: a chave
// acabou de conferir pelo hash, então é a certa. Sem isso os eventos saíam sem
// instanceToken e o InovaWeb descartava o QR e o status.
func (r *Repository) FindByToken(ctx context.Context, token string) (Instance, error) {
	var sealed string
	hash := HashToken(token)
	inst, err := scan(withExtra{r.db.QueryRowContext(ctx, `SELECT `+columns+`, token_enc FROM ic_instances WHERE token_hash = $1`, hash), []any{&sealed}})
	if err != nil {
		return inst, err
	}
	if sealed != "" {
		if plain, openErr := r.box.Open(sealed); openErr == nil && plain == token {
			return inst, nil
		}
	}
	resealed, err := r.box.Seal(token)
	if err != nil {
		return inst, nil // segue autenticada; só não regravou
	}
	if err := r.exec(ctx, `UPDATE ic_instances SET token_enc = $3, updated_at = now() WHERE id = $1 AND token_hash = $2`, inst.ID, hash, resealed); err == nil && r.tokenRepaired != nil {
		r.tokenRepaired(inst.ID, inst.Name)
	}
	return inst, nil
}

// withExtra lê colunas a mais no fim da linha, depois das de scan.
type withExtra struct {
	row   scanner
	extra []any
}

func (w withExtra) Scan(dest ...any) error { return w.row.Scan(append(dest, w.extra...)...) }

// JIDInUse diz se outra conexão já usa esse número pareado.
func (r *Repository) JIDInUse(ctx context.Context, jid, exceptID string) (bool, error) {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM ic_instances WHERE jid = $1 AND id <> $2`, jid, exceptID).Scan(&n)
	return n > 0, err
}

func (r *Repository) Get(ctx context.Context, id string) (Instance, error) {
	return scan(r.db.QueryRowContext(ctx, `SELECT `+columns+` FROM ic_instances WHERE id = $1`, id))
}

func (r *Repository) List(ctx context.Context) ([]Instance, error) {
	return r.query(ctx, `SELECT `+columns+` FROM ic_instances ORDER BY created_at`)
}

// ListAutoConnect devolve as conexões pareadas que devem voltar sozinhas na subida.
func (r *Repository) ListAutoConnect(ctx context.Context) ([]Instance, error) {
	return r.query(ctx, `SELECT `+columns+` FROM ic_instances WHERE auto_connect AND jid IS NOT NULL ORDER BY created_at`)
}

func (r *Repository) SetStatus(ctx context.Context, id string, status Status, reason string) error {
	return r.recorded(ctx, id, status, reason, r.exec(ctx, `UPDATE ic_instances SET status = $2, status_reason = $3, updated_at = now() WHERE id = $1`, id, status, reason))
}

// SetQR grava que um QR novo foi gerado e quantos já foram.
func (r *Repository) SetQR(ctx context.Context, id string, count int) error {
	if count == 1 {
		r.record(ctx, id, StatusQR, "aguardando leitura do QR")
	}
	return r.exec(ctx, `UPDATE ic_instances SET status = 'qr', status_reason = '', qr_count = $2, updated_at = now() WHERE id = $1`, id, count)
}

// SetPaired grava o número pareado e marca para reconectar sozinha.
func (r *Repository) SetPaired(ctx context.Context, id, jid string) error {
	r.record(ctx, id, "paired", "pareada com "+jid)
	return r.exec(ctx, `UPDATE ic_instances SET jid = $2, auto_connect = TRUE, qr_count = 0, status = 'connecting', status_reason = '', updated_at = now() WHERE id = $1`, id, jid)
}

// SetStopped para a conexão sem apagar a sessão: não volta sozinha na subida.
func (r *Repository) SetStopped(ctx context.Context, id string, status Status, reason string) error {
	return r.recorded(ctx, id, status, reason, r.exec(ctx, `UPDATE ic_instances SET auto_connect = FALSE, status = $2, status_reason = $3, updated_at = now() WHERE id = $1`, id, status, reason))
}

// ClearSession esquece o número pareado: para voltar, só pareando de novo.
func (r *Repository) ClearSession(ctx context.Context, id string, status Status, reason string) error {
	return r.recorded(ctx, id, status, reason, r.exec(ctx, `UPDATE ic_instances SET jid = NULL, auto_connect = FALSE, qr_count = 0, status = $2, status_reason = $3, updated_at = now() WHERE id = $1`, id, status, reason))
}

// ResetLive marca como desconectadas as conexões que ficaram com status "ao
// vivo" da execução anterior (na subida nada está aberto ainda).
func (r *Repository) ResetLive(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `WITH changed AS (
			UPDATE ic_instances SET status = 'disconnected', status_reason = 'serviço reiniciado', updated_at = now()
			WHERE status IN ('connected', 'connecting', 'reconnecting', 'qr') RETURNING id)
		INSERT INTO ic_instance_events (instance_id, status, reason) SELECT id, 'disconnected', 'serviço reiniciado' FROM changed`)
	return err
}

func (r *Repository) Delete(ctx context.Context, id string) error {
	r.DeleteHistory(ctx, id)
	_, _ = r.db.ExecContext(ctx, `DELETE FROM ic_message_status WHERE instance_id = $1`, id)
	_, _ = r.db.ExecContext(ctx, `DELETE FROM ic_chat_ephemeral WHERE instance_id = $1`, id)
	_, _ = r.db.ExecContext(ctx, `DELETE FROM ic_polls WHERE instance_id = $1`, id)
	for _, table := range []string{"ic_health_contacts", "ic_health_days", "ic_health_state"} {
		_, _ = r.db.ExecContext(ctx, `DELETE FROM `+table+` WHERE instance_id = $1`, id)
	}
	return r.exec(ctx, `DELETE FROM ic_instances WHERE id = $1`, id)
}

func (r *Repository) exec(ctx context.Context, q string, args ...any) error {
	res, err := r.db.ExecContext(ctx, q, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	// Todas as gravações daqui são de uma conexão, com a ID no primeiro parâmetro.
	if len(args) > 0 {
		if id, ok := args[0].(string); ok {
			r.notify(id)
		}
	}
	return nil
}

func (r *Repository) query(ctx context.Context, q string, args ...any) ([]Instance, error) {
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Instance{}
	for rows.Next() {
		i, err := scan(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, i)
	}
	return list, rows.Err()
}

func splitEvents(s string) []string {
	out := []string{}
	for _, e := range strings.Split(s, ",") {
		if e = strings.TrimSpace(e); e != "" {
			out = append(out, e)
		}
	}
	return out
}

func joinEvents(list []string) string {
	return strings.Join(list, ",")
}

// NewToken gera uma chave aleatória de 32 bytes em hexadecimal.
func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("gerar chave: %w", err)
	}
	return hex.EncodeToString(b), nil
}

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// newID gera um UUID v4.
func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
