// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"inova-conecta-go/internal/secret"
)

const (
	settingsKey = "backup_settings"
	lastKey     = "backup_last"
	restoredKey = "backup_restored"
	s3SecretKey = SecretPrefix + "backup_s3"

	pendingFile = "restore-pending.icb"
	pendingMeta = "restore-pending.json"

	keepSafety = 3 // cópias feitas antes de restaurar
	retryAfter = 30 * time.Minute
)

// Tipos de backup, no começo do nome do arquivo.
const (
	KindAuto   = "auto"
	KindManual = "manual"
	KindMove   = "mudanca"         // com as conexões paradas, para trocar de servidor
	KindSafety = "antes-restaurar" // feito sozinho antes de restaurar
)

var (
	ErrBusy     = errors.New("já há um backup em andamento")
	ErrNotFound = errors.New("backup não encontrado")
	ErrNoUpload = errors.New("nenhuma restauração esperando confirmação")

	nameRe = regexp.MustCompile(`^(auto|manual|mudanca|antes-restaurar)-(\d{8}-\d{6})\.icb$`)
	timeRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
)

type S3Settings struct {
	Enabled   bool   `json:"enabled"`
	Endpoint  string `json:"endpoint"`
	Region    string `json:"region"`
	Bucket    string `json:"bucket"`
	Folder    string `json:"folder"`
	AccessKey string `json:"accessKey"`
	// HasSecret: já há chave secreta salva (ela nunca é devolvida).
	HasSecret bool `json:"hasSecret"`
}

type Settings struct {
	Enabled bool       `json:"enabled"`
	Time    string     `json:"time"`   // HH:MM, no fuso do servidor (TZ)
	Daily   int        `json:"daily"`  // quantos diários guardar
	Weekly  int        `json:"weekly"` // quantos semanais guardar
	S3      S3Settings `json:"s3"`
}

func defaults() Settings { return Settings{Enabled: true, Time: "03:00", Daily: 7, Weekly: 4} }

// Item é um backup guardado (no servidor, no S3 ou nos dois).
type Item struct {
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`
	CreatedAt time.Time `json:"createdAt"`
	Size      int64     `json:"size"`
	Local     bool      `json:"local"`
	Remote    bool      `json:"remote"`
}

// Result é como terminou o último backup.
type Result struct {
	At      time.Time `json:"at"`
	Name    string    `json:"name,omitempty"`
	OK      bool      `json:"ok"`
	Error   string    `json:"error,omitempty"`
	S3Error string    `json:"s3Error,omitempty"` // feito no servidor, mas não chegou ao S3
}

// Restored é como terminou a última restauração.
type Restored struct {
	At       time.Time `json:"at"`
	OK       bool      `json:"ok"`
	Error    string    `json:"error,omitempty"`
	Manifest Manifest  `json:"backup"`
}

type pending struct {
	Confirmed bool     `json:"confirmed"`
	Manifest  Manifest `json:"manifest"`
	// OldKey: a TOKEN_ENCRYPTION_KEY de quem fez o backup, criptografada com a daqui.
	OldKey string `json:"oldKey"`
}

type Options struct {
	Dir     string
	Key     string // TOKEN_ENCRYPTION_KEY
	Version string
	HTTP    *http.Client
}

type Service struct {
	db   *sql.DB
	log  *slog.Logger
	box  *secret.Box
	opts Options

	run sync.Mutex // um backup (ou envio de restauração) por vez
	// failedAt: última tentativa automática que falhou (só tenta de novo depois).
	failedAt time.Time
	onResult func(Result)
}

func New(db *sql.DB, box *secret.Box, log *slog.Logger, opts Options) *Service {
	return &Service{db: db, box: box, log: log, opts: opts}
}

// OnResult recebe o resultado de cada backup (alertas).
func (s *Service) OnResult(fn func(Result)) { s.onResult = fn }

func (s *Service) path(name string) string { return filepath.Join(s.opts.Dir, name) }

// ---------- configuração ----------

func (s *Service) load(ctx context.Context, key string, v any) (bool, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM ic_settings WHERE key = $1`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal([]byte(raw), v)
}

func (s *Service) saveRaw(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO ic_settings (key, value, updated_at) VALUES ($1, $2, now())
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, key, value)
	return err
}

func (s *Service) save(ctx context.Context, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.saveRaw(ctx, key, string(b))
}

func (s *Service) Settings(ctx context.Context) (Settings, error) {
	c := defaults()
	if _, err := s.load(ctx, settingsKey, &c); err != nil {
		return c, err
	}
	key, err := s.s3Secret(ctx)
	c.S3.HasSecret = key != ""
	return c, err
}

func (s *Service) s3Secret(ctx context.Context) (string, error) {
	var sealed string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM ic_settings WHERE key = $1`, s3SecretKey).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	plain, err := s.box.Open(sealed)
	if err != nil {
		return "", nil // TOKEN_ENCRYPTION_KEY trocada: precisa digitar de novo
	}
	return plain, nil
}

// InvalidError é um erro de preenchimento (vira 400).
type InvalidError string

func (e InvalidError) Error() string { return string(e) }

// SaveSettings grava a configuração. secretKey vazio mantém a chave secreta
// salva. Com o S3 ligado, confere o acesso antes de gravar.
func (s *Service) SaveSettings(ctx context.Context, c Settings, secretKey string) error {
	if !timeRe.MatchString(c.Time) {
		return InvalidError("horário inválido (use HH:MM)")
	}
	if c.Daily < 1 || c.Daily > 60 || c.Weekly < 0 || c.Weekly > 52 {
		return InvalidError("guarde de 1 a 60 diários e de 0 a 52 semanais")
	}
	c.S3.HasSecret = false
	if c.S3.Enabled {
		key := secretKey
		if key == "" {
			var err error
			if key, err = s.s3Secret(ctx); err != nil {
				return err
			}
		}
		if err := s.checkS3(ctx, c.S3, key); err != nil {
			return InvalidError(err.Error())
		}
	}
	if secretKey != "" {
		sealed, err := s.box.Seal(secretKey)
		if err != nil {
			return err
		}
		if err := s.saveRaw(ctx, s3SecretKey, sealed); err != nil {
			return err
		}
	}
	return s.save(ctx, settingsKey, c)
}

// checkS3 grava, lista e apaga um arquivo pequeno: prova que o acesso serve.
func (s *Service) checkS3(ctx context.Context, c S3Settings, key string) error {
	client, err := newS3(c, key, s.opts.HTTP)
	if err != nil {
		return err
	}
	const probe = "teste-inova-conecta.txt"
	if err := client.put(ctx, probe, strings.NewReader("ok"), 2); err != nil {
		return err
	}
	if _, err := client.list(ctx); err != nil {
		return err
	}
	return client.remove(ctx, probe)
}

// remote devolve o cliente do S3, ou nil se estiver desligado.
func (s *Service) remote(ctx context.Context) (*s3Client, error) {
	c, err := s.Settings(ctx)
	if err != nil || !c.S3.Enabled {
		return nil, err
	}
	key, err := s.s3Secret(ctx)
	if err != nil {
		return nil, err
	}
	return newS3(c.S3, key, s.opts.HTTP)
}

// ---------- fazer ----------

// Create faz um backup agora, confere e manda ao S3 (se ligado).
func (s *Service) Create(ctx context.Context, kind string) (Item, error) {
	if !s.run.TryLock() {
		return Item{}, ErrBusy
	}
	defer s.run.Unlock()
	res := Result{At: time.Now().UTC().Truncate(time.Second)}
	item, err := s.createLocal(ctx, kind)
	if err != nil {
		res.Error = err.Error()
		s.log.Error("falha no backup", "erro", err)
	} else {
		res.OK, res.Name = true, item.Name
		if err := s.upload(ctx, &item); err != nil {
			res.S3Error = err.Error()
			s.log.Error("backup feito no servidor, mas não chegou ao S3", "arquivo", item.Name, "erro", err)
		}
		s.log.Info("backup pronto", "arquivo", item.Name, "bytes", item.Size, "s3", item.Remote)
		s.prune(ctx)
	}
	if e := s.save(context.WithoutCancel(ctx), lastKey, res); e != nil {
		s.log.Warn("não foi possível gravar o resultado do backup", "erro", e)
	}
	if s.onResult != nil {
		s.onResult(res)
	}
	return item, err
}

func (s *Service) createLocal(ctx context.Context, kind string) (Item, error) {
	if err := os.MkdirAll(s.opts.Dir, 0o700); err != nil {
		return Item{}, fmt.Errorf("pasta dos backups: %w", err)
	}
	now := time.Now()
	name := kind + "-" + now.Format("20060102-150405") + ".icb"
	tmp := s.path(name + ".tmp")
	defer os.Remove(tmp) // depois de renomeado não faz nada
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return Item{}, fmt.Errorf("gravar o backup: %w", err)
	}
	_, err = dump(ctx, s.db, f, s.opts.Key, s.opts.Version)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return Item{}, err
	}
	// Relê do disco: backup que não abre não vale nada.
	if err := s.verifyFile(tmp); err != nil {
		return Item{}, fmt.Errorf("o backup não passou na conferência: %w", err)
	}
	if err := os.Rename(tmp, s.path(name)); err != nil {
		return Item{}, err
	}
	st, err := os.Stat(s.path(name))
	if err != nil {
		return Item{}, err
	}
	return Item{Name: name, Kind: kind, CreatedAt: now.Truncate(time.Second), Size: st.Size(), Local: true}, nil
}

func (s *Service) verifyFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = verify(f, s.opts.Key)
	return err
}

func (s *Service) upload(ctx context.Context, item *Item) error {
	client, err := s.remote(ctx)
	if err != nil || client == nil {
		return err
	}
	f, err := os.Open(s.path(item.Name))
	if err != nil {
		return err
	}
	defer f.Close()
	if err := client.put(ctx, item.Name, f, item.Size); err != nil {
		return err
	}
	item.Remote = true
	return nil
}

// ---------- listar, baixar e apagar ----------

func parseName(name string) (Item, bool) {
	m := nameRe.FindStringSubmatch(name)
	if m == nil {
		return Item{}, false
	}
	at, err := time.ParseInLocation("20060102-150405", m[2], time.Local)
	return Item{Name: name, Kind: m[1], CreatedAt: at}, err == nil
}

// List junta os backups do servidor e, se withS3, os do S3, o mais novo primeiro.
// Falha no S3 vem à parte: os do servidor aparecem do mesmo jeito.
func (s *Service) List(ctx context.Context, withS3 bool) (list []Item, s3Err error, err error) {
	byName := map[string]*Item{}
	entries, err := os.ReadDir(s.opts.Dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	for _, e := range entries {
		it, ok := parseName(e.Name())
		info, err := e.Info()
		if !ok || err != nil {
			continue
		}
		it.Size, it.Local = info.Size(), true
		byName[it.Name] = &it
	}
	var client *s3Client
	if withS3 {
		client, s3Err = s.remote(ctx)
	}
	if s3Err == nil && client != nil {
		var objects []s3Object
		// A lista não segura a página: S3 lento ou fora do ar avisa em 8 s.
		lctx, stop := context.WithTimeout(ctx, 8*time.Second)
		objects, s3Err = client.list(lctx)
		stop()
		for _, o := range objects {
			if it, ok := byName[o.Name]; ok {
				it.Remote = true
			} else if it, ok := parseName(o.Name); ok {
				it.Size, it.Remote = o.Size, true
				byName[o.Name] = &it
			}
		}
	}
	list = make([]Item, 0, len(byName))
	for _, it := range byName {
		list = append(list, *it)
	}
	slices.SortFunc(list, func(a, b Item) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return list, s3Err, nil
}

// Open abre um backup para baixar (do servidor ou, se só estiver lá, do S3).
func (s *Service) Open(ctx context.Context, name string) (io.ReadCloser, int64, error) {
	if _, ok := parseName(name); !ok {
		return nil, 0, ErrNotFound
	}
	f, err := os.Open(s.path(name))
	if err == nil {
		st, err := f.Stat()
		if err != nil {
			f.Close()
			return nil, 0, err
		}
		return f, st.Size(), nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, 0, err
	}
	client, err := s.remote(ctx)
	if err != nil {
		return nil, 0, err
	}
	if client == nil {
		return nil, 0, ErrNotFound
	}
	return client.get(ctx, name)
}

// Delete apaga o backup do servidor e do S3.
func (s *Service) Delete(ctx context.Context, name string) error {
	if _, ok := parseName(name); !ok {
		return ErrNotFound
	}
	errLocal := os.Remove(s.path(name))
	if errLocal != nil && !errors.Is(errLocal, fs.ErrNotExist) {
		return errLocal
	}
	client, err := s.remote(ctx)
	if err != nil {
		return err
	}
	if client != nil {
		return client.remove(ctx, name)
	}
	if errLocal != nil {
		return ErrNotFound
	}
	return nil
}

// expired escolhe o que a retenção apaga. Só mexe nos automáticos (os N mais
// novos e um por semana) e nas cópias feitas antes de restaurar; manual e
// mudança ficam até alguém apagar.
func expired(list []Item, daily, weekly int) []string {
	var out []string
	autos, safety := 0, 0
	weeks := map[string]bool{}
	for _, it := range list { // do mais novo para o mais antigo
		switch it.Kind {
		case KindSafety:
			if safety++; safety > keepSafety {
				out = append(out, it.Name)
			}
		case KindAuto:
			y, w := it.CreatedAt.ISOWeek()
			week := fmt.Sprintf("%d-%d", y, w)
			if autos++; autos <= daily {
				continue
			}
			if !weeks[week] && len(weeks) < weekly {
				weeks[week] = true
				continue
			}
			out = append(out, it.Name)
		}
	}
	return out
}

func (s *Service) prune(ctx context.Context) {
	c, err := s.Settings(ctx)
	if err != nil {
		return
	}
	list, _, err := s.List(ctx, true)
	if err != nil {
		return
	}
	for _, name := range expired(list, c.Daily, c.Weekly) {
		if err := s.Delete(ctx, name); err != nil {
			s.log.Warn("não foi possível apagar o backup antigo", "arquivo", name, "erro", err)
		}
	}
}

// ---------- agenda ----------

// due diz se já passou da hora do backup de hoje e ele ainda não foi feito.
// Serviço desligado no horário: faz assim que voltar.
func due(now time.Time, hhmm string, lastAuto time.Time) bool {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return false
	}
	at := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
	if now.Before(at) {
		at = at.AddDate(0, 0, -1)
	}
	return lastAuto.Before(at)
}

// Run faz o backup automático de todo dia, até ctx acabar.
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.tick(ctx, time.Now())
		}
	}
}

func (s *Service) tick(ctx context.Context, now time.Time) {
	c, err := s.Settings(ctx)
	if err != nil || !c.Enabled || now.Sub(s.failedAt) < retryAfter {
		return
	}
	var last time.Time
	entries, _ := os.ReadDir(s.opts.Dir)
	for _, e := range entries {
		if it, ok := parseName(e.Name()); ok && it.Kind == KindAuto && it.CreatedAt.After(last) {
			last = it.CreatedAt
		}
	}
	if !due(now, c.Time, last) {
		return
	}
	runCtx, cancel := context.WithTimeout(ctx, time.Hour)
	defer cancel()
	if _, err := s.Create(runCtx, KindAuto); err != nil && !errors.Is(err, ErrBusy) {
		s.failedAt = now
	}
}

// Status resume o backup para o painel.
type Status struct {
	Settings Settings  `json:"settings"`
	Last     *Result   `json:"last,omitempty"`
	Restored *Restored `json:"restored,omitempty"`
	Items    []Item    `json:"items"`
	S3Error  string    `json:"s3Error,omitempty"`
	// Persistent: a pasta é um volume; sem isso, recriar o contêiner apaga os backups.
	Persistent bool      `json:"persistent"`
	Timezone   string    `json:"timezone"`
	Now        time.Time `json:"now"`
}

// Status não espera o S3, a não ser que withS3 peça: a página abre na hora e
// busca o S3 depois.
func (s *Service) Status(ctx context.Context, withS3 bool) (Status, error) {
	st := Status{Persistent: persistent(s.opts.Dir), Now: time.Now()}
	st.Timezone, _ = st.Now.Zone()
	var err error
	if st.Settings, err = s.Settings(ctx); err != nil {
		return st, err
	}
	var last Result
	if ok, _ := s.load(ctx, lastKey, &last); ok {
		st.Last = &last
	}
	var back Restored
	if ok, _ := s.load(ctx, restoredKey, &back); ok {
		st.Restored = &back
	}
	var s3Err error
	if st.Items, s3Err, err = s.List(ctx, withS3); s3Err != nil {
		st.S3Error = s3Err.Error()
	}
	return st, err
}

// persistent confere se a pasta (ou uma acima dela, fora a raiz) é um volume.
// Fora do Linux ou de contêiner, vale como guardada.
func persistent(dir string) bool {
	if _, err := os.Stat("/.dockerenv"); err != nil {
		return true
	}
	raw, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return true
	}
	dir = filepath.Clean(dir)
	for _, line := range strings.Split(string(raw), "\n") {
		if f := strings.Fields(line); len(f) > 4 && f[4] != "/" && (dir == f[4] || strings.HasPrefix(dir, f[4]+"/")) {
			return true
		}
	}
	return false
}

// ---------- restaurar ----------
//
// Em dois passos: Stage recebe e confere o arquivo; Confirm marca para valer.
// A troca do banco acontece na próxima subida (ApplyPending), antes de qualquer
// conexão abrir.

// Stage guarda o backup recebido e devolve o que há nele. key é a
// TOKEN_ENCRYPTION_KEY de origem; vazia = a deste servidor.
func (s *Service) Stage(ctx context.Context, body io.Reader, key string) (Manifest, error) {
	if !s.run.TryLock() {
		return Manifest{}, ErrBusy
	}
	defer s.run.Unlock()
	s.discard()
	if key == "" {
		key = s.opts.Key
	}
	if _, err := secret.New(key); err != nil {
		return Manifest{}, ErrWrongKey
	}
	if err := os.MkdirAll(s.opts.Dir, 0o700); err != nil {
		return Manifest{}, fmt.Errorf("pasta dos backups: %w", err)
	}
	path := s.path(pendingFile)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_RDWR, 0o600)
	if err != nil {
		return Manifest{}, err
	}
	defer f.Close()
	fail := func(err error) (Manifest, error) {
		f.Close()
		s.discard()
		return Manifest{}, err
	}
	if _, err := io.Copy(f, body); err != nil {
		return fail(fmt.Errorf("receber o arquivo: %w", err))
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return fail(err)
	}
	m, err := verify(f, key)
	if err != nil {
		return fail(err)
	}
	schema := 0
	if err := s.db.QueryRowContext(ctx, "SELECT version FROM "+storeVersionTable+" LIMIT 1").Scan(&schema); err != nil {
		return fail(err)
	}
	if schema != m.StoreSchema {
		return fail(fmt.Errorf("%w (backup: %s)", ErrSchema, m.Version))
	}
	sealed, err := s.box.Seal(key)
	if err != nil {
		return fail(err)
	}
	if err := s.writePending(pending{Manifest: m, OldKey: sealed}); err != nil {
		return fail(err)
	}
	return m, nil
}

// StageSaved prepara a restauração de um backup guardado aqui (ou no S3).
func (s *Service) StageSaved(ctx context.Context, name, key string) (Manifest, error) {
	body, _, err := s.Open(ctx, name)
	if err != nil {
		return Manifest{}, err
	}
	defer body.Close()
	return s.Stage(ctx, body, key)
}

func (s *Service) writePending(p pending) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return os.WriteFile(s.path(pendingMeta), b, 0o600)
}

func (s *Service) readPending() (p pending, err error) {
	b, err := os.ReadFile(s.path(pendingMeta))
	if err != nil {
		return p, err
	}
	return p, json.Unmarshal(b, &p)
}

func (s *Service) discard() {
	_ = os.Remove(s.path(pendingFile))
	_ = os.Remove(s.path(pendingMeta))
}

// Confirm marca a restauração para a próxima subida (quem chama reinicia).
func (s *Service) Confirm() (Manifest, error) {
	if !s.run.TryLock() {
		return Manifest{}, ErrBusy
	}
	defer s.run.Unlock()
	p, err := s.readPending()
	if err != nil {
		return Manifest{}, ErrNoUpload
	}
	p.Confirmed = true
	return p.Manifest, s.writePending(p)
}

// Cancel desiste da restauração enviada.
func (s *Service) Cancel() error {
	if !s.run.TryLock() {
		return ErrBusy
	}
	defer s.run.Unlock()
	s.discard()
	return nil
}

// ApplyPending restaura o backup confirmado, se houver. Chamado na subida, com
// as tabelas prontas e nada aberto. Se falhar, o banco fica como estava.
func (s *Service) ApplyPending(ctx context.Context) {
	p, err := s.readPending()
	if err != nil {
		return
	}
	defer s.discard() // tenta uma vez só: nunca fica preso reiniciando
	if !p.Confirmed {
		return
	}
	s.log.Warn("restaurando o backup confirmado", "feito_em", p.Manifest.CreatedAt, "versao", p.Manifest.Version, "conexoes", p.Manifest.Connections)
	res := Restored{At: time.Now().UTC().Truncate(time.Second), Manifest: p.Manifest}
	if err := s.apply(ctx, p); err != nil {
		res.Error = err.Error()
		s.log.Error("a restauração falhou; o banco ficou como estava", "erro", err)
	} else {
		res.OK = true
		s.log.Info("backup restaurado", "conexoes", p.Manifest.Connections, "pareadas", p.Manifest.Paired)
	}
	if err := s.save(ctx, restoredKey, res); err != nil {
		s.log.Warn("não foi possível gravar o resultado da restauração", "erro", err)
	}
}

func (s *Service) apply(ctx context.Context, p pending) error {
	key, err := s.box.Open(p.OldKey)
	if err != nil {
		return ErrWrongKey
	}
	old, err := secret.New(key)
	if err != nil {
		return err
	}
	if _, err := s.createLocal(ctx, KindSafety); err != nil {
		return fmt.Errorf("cópia de segurança antes de restaurar: %w", err)
	}
	f, err := os.Open(s.path(pendingFile))
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = restore(ctx, s.db, f, key, old, s.box)
	return err
}

func unmarshalTable(kind byte, data []byte, t *tableInfo) error {
	if kind != frameTable || json.Unmarshal(data, t) != nil {
		return ErrCorrupt
	}
	return nil
}
