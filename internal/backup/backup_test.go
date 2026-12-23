// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package backup

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/xml"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/store/sqlstore"
	waLog "go.mau.fi/whatsmeow/util/log"

	"inova-conecta-go/internal/database"
	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/secret"
)

const (
	keyA = "chave-do-servidor-antigo-123"
	keyB = "chave-do-servidor-novo-45678"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestSealedFile(t *testing.T) {
	data := bytes.Repeat([]byte("0123456789"), 30_000) // vários pedaços
	var file bytes.Buffer
	w, err := newSealWriter(&file, keyA)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	read := func(raw []byte, key string) ([]byte, error) {
		r, err := newOpenReader(bytes.NewReader(raw), key)
		if err != nil {
			return nil, err
		}
		return io.ReadAll(r)
	}
	if got, err := read(file.Bytes(), keyA); err != nil || !bytes.Equal(got, data) {
		t.Fatalf("não voltou igual: %d bytes, %v", len(got), err)
	}
	if _, err := read(file.Bytes(), keyB); !errors.Is(err, ErrWrongKey) {
		t.Errorf("chave errada: %v", err)
	}
	if _, err := read([]byte("PK qualquer coisa que não é backup"), keyA); !errors.Is(err, ErrNotBackup) {
		t.Errorf("outro arquivo: %v", err)
	}
	head, chunk := len(magic)+saltSize, 4+chunkSize+16
	flipped := slices.Clone(file.Bytes())
	flipped[head+chunk+100] ^= 1
	noLast := file.Bytes()[:head+4*chunk] // cortado bem na divisa dos pedaços
	for name, raw := range map[string][]byte{"alterado": flipped, "cortado": file.Bytes()[:file.Len()-5], "sem o último pedaço": noLast} {
		if _, err := read(raw, keyA); !errors.Is(err, ErrCorrupt) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestExpired(t *testing.T) {
	now := time.Date(2026, 12, 22, 3, 0, 0, 0, time.Local)
	var list []Item
	for i := range 60 {
		at := now.AddDate(0, 0, -i)
		list = append(list, Item{Kind: KindAuto, CreatedAt: at, Name: at.Format("2006-01-02")})
	}
	manual := Item{Kind: KindManual, CreatedAt: now.AddDate(-1, 0, 0), Name: "manual"}
	gone := expired(append(list, manual), 7, 4)
	if len(gone) != 60-7-4 {
		t.Errorf("sobraram %d automáticos, queria 11", 60-len(gone))
	}
	if slices.Contains(gone, "manual") || slices.Contains(gone, "2026-12-16") {
		t.Error("apagou o que devia guardar")
	}
}

func TestDue(t *testing.T) {
	day := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, time.Local) }
	for _, c := range []struct {
		now, last time.Time
		want      bool
	}{
		{day(22, 3, 0), day(21, 3, 0), true},
		{day(22, 2, 59), day(21, 3, 0), false},
		{day(22, 9, 0), day(22, 3, 0), false},
		{day(22, 9, 0), day(20, 3, 0), true}, // serviço estava desligado às 3 h
		{day(22, 9, 0), time.Time{}, true},   // nunca fez
	} {
		if got := due(c.now, "03:00", c.last); got != c.want {
			t.Errorf("agora %s, último %s: %v", c.now, c.last, got)
		}
	}
}

// fakeS3 guarda os objetos na memória, com a lista em páginas de um item.
func fakeS3(t *testing.T) *httptest.Server {
	var mu sync.Mutex
	files := map[string][]byte{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if !strings.Contains(r.Header.Get("Authorization"), "Credential=AK/") {
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `<Error><Code>AccessDenied</Code><Message>nao</Message></Error>`)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/balde/")
		switch {
		case r.Method == http.MethodPut:
			files[name], _ = io.ReadAll(r.Body)
		case r.Method == http.MethodDelete:
			delete(files, name)
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Query().Get("list-type") == "2":
			keys := []string{}
			for k := range files {
				if strings.HasPrefix(k, r.URL.Query().Get("prefix")) && k > r.URL.Query().Get("continuation-token") {
					keys = append(keys, k)
				}
			}
			slices.Sort(keys)
			type content struct {
				Key  string
				Size int
			}
			var out struct {
				XMLName               xml.Name `xml:"ListBucketResult"`
				Contents              []content
				NextContinuationToken string `xml:",omitempty"`
			}
			if len(keys) > 0 {
				out.Contents = []content{{keys[0], len(files[keys[0]])}}
			}
			if len(keys) > 1 {
				out.NextContinuationToken = keys[0]
			}
			_ = xml.NewEncoder(w).Encode(out)
		default:
			b, ok := files[name]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(b)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// openDB cria um banco novo no servidor de testes, com as tabelas prontas.
func openDB(t *testing.T, name string) *sql.DB {
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("TEST_DATABASE_URL vazio")
	}
	ctx := context.Background()
	admin, err := database.Open(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	drop := func() { _, _ = admin.ExecContext(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)") }
	drop()
	if _, err := admin.ExecContext(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(raw)
	u.Path = "/" + name
	db, err := database.Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close(); drop(); admin.Close() })
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := sqlstore.NewWithDB(db, "postgres", waLog.Noop).Upgrade(ctx); err != nil {
		t.Fatal(err)
	}
	return db
}

func service(t *testing.T, db *sql.DB, key string) (*Service, *secret.Box) {
	box, err := secret.New(key)
	if err != nil {
		t.Fatal(err)
	}
	return New(db, box, quiet(), Options{Dir: t.TempDir(), Key: key, Version: "teste", HTTP: http.DefaultClient}), box
}

func exec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

// Troca de servidor: banco, chave de criptografia e pasta diferentes.
func TestMoveServer(t *testing.T) {
	ctx := context.Background()
	oldDB, newDB := openDB(t, "icbk_velho"), openDB(t, "icbk_novo")
	from, boxA := service(t, oldDB, keyA)
	to, boxB := service(t, newDB, keyB)

	repo := instances.NewRepository(oldDB, boxA)
	inst, token, err := repo.Create(ctx, instances.CreateParams{Name: "loja", Tenant: "empresa"})
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.SetPaired(ctx, inst.ID, "5545999999999:7@s.whatsapp.net"); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetPaused(ctx, true); err != nil {
		t.Fatal(err)
	}
	payload := []byte("linha 1\nlinha\t2\\N\x00\xff")
	exec(t, oldDB, `INSERT INTO ic_outbox (instance_id, target, destination, payload) SELECT $1, 'webhook', 'x', $2 FROM generate_series(1, 5)`, inst.ID, payload)
	exec(t, oldDB, `INSERT INTO whatsmeow_device (jid, registration_id, noise_key, identity_key, signed_pre_key, signed_pre_key_id, signed_pre_key_sig, adv_key, adv_details, adv_account_sig, adv_account_sig_key, adv_device_sig)
		VALUES ('5545999999999:7@s.whatsapp.net', 1, decode(repeat('01', 32), 'hex'), decode(repeat('02', 32), 'hex'), decode(repeat('03', 32), 'hex'), 1, decode(repeat('04', 64), 'hex'), '\x05', '\x06', decode(repeat('07', 64), 'hex'), decode(repeat('08', 32), 'hex'), decode(repeat('09', 64), 'hex'))`)
	exec(t, oldDB, `INSERT INTO whatsmeow_sessions (our_jid, their_id, session) VALUES ('5545999999999:7@s.whatsapp.net', 'outro', $1)`, payload)

	s3 := fakeS3(t)
	cfg := defaults()
	cfg.S3 = S3Settings{Enabled: true, Endpoint: s3.URL, Bucket: "balde", Folder: "/loja açaí/", AccessKey: "AK"}
	if err := from.SaveSettings(ctx, cfg, ""); err == nil {
		t.Error("S3 sem chave secreta devia ser recusado")
	}
	if err := from.SaveSettings(ctx, cfg, "segredo-do-s3"); err != nil {
		t.Fatal(err)
	}
	item, err := from.Create(ctx, KindMove)
	if err != nil || !item.Local || !item.Remote {
		t.Fatalf("backup: %+v, %v", item, err)
	}
	if raw, _ := os.ReadFile(from.path(item.Name)); bytes.Contains(raw, []byte("loja")) {
		t.Error("o arquivo tem dados sem criptografia")
	}

	// Sumiu do servidor: baixa do S3.
	if err := os.Remove(from.path(item.Name)); err != nil {
		t.Fatal(err)
	}
	body, _, err := from.Open(ctx, item.Name)
	if err != nil {
		t.Fatal(err)
	}
	file, err := io.ReadAll(body)
	body.Close()
	if err != nil {
		t.Fatal(err)
	}

	// Servidor novo, já com uma conexão que vai ser trocada.
	after := instances.NewRepository(newDB, boxB)
	if _, _, err := after.Create(ctx, instances.CreateParams{Name: "some", Tenant: "x"}); err != nil {
		t.Fatal(err)
	}
	if _, err := to.Stage(ctx, bytes.NewReader(file), ""); !errors.Is(err, ErrWrongKey) {
		t.Errorf("sem a chave de origem: %v", err)
	}
	if _, err := to.Stage(ctx, bytes.NewReader(file[:len(file)-9]), keyA); !errors.Is(err, ErrCorrupt) {
		t.Errorf("arquivo cortado: %v", err)
	}
	m, err := to.Stage(ctx, bytes.NewReader(file), keyA)
	if err != nil || m.Connections != 1 || m.Paired != 1 {
		t.Fatalf("conferência: %+v, %v", m, err)
	}
	// Sem confirmar, reiniciar não muda nada e descarta o arquivo.
	to.ApplyPending(ctx)
	if list, _ := after.List(ctx); len(list) != 1 || list[0].Name != "some" {
		t.Fatalf("restaurou sem confirmação: %+v", list)
	}
	if _, err := to.Confirm(); !errors.Is(err, ErrNoUpload) {
		t.Errorf("nada para confirmar: %v", err)
	}
	if _, err := to.Stage(ctx, bytes.NewReader(file), keyA); err != nil {
		t.Fatal(err)
	}
	if _, err := to.Confirm(); err != nil {
		t.Fatal(err)
	}
	to.ApplyPending(ctx)

	st, err := to.Status(ctx, true)
	if err != nil || st.Restored == nil || !st.Restored.OK {
		t.Fatalf("resultado: %+v, %v", st.Restored, err)
	}
	if !slices.ContainsFunc(st.Items, func(i Item) bool { return i.Kind == KindSafety }) {
		t.Error("faltou a cópia de segurança do que havia antes")
	}
	list, err := after.List(ctx)
	if err != nil || len(list) != 1 || list[0].Name != "loja" || !list[0].AutoConnect {
		t.Fatalf("conexões: %+v, %v", list, err)
	}
	if got, err := after.Token(ctx, inst.ID); err != nil || got != token {
		t.Errorf("a chave da conexão não abre com a TOKEN_ENCRYPTION_KEY nova: %v", err)
	}
	if yes, _ := after.Paused(ctx); yes {
		t.Error("o servidor novo não pode nascer pausado")
	}
	if key, _ := to.s3Secret(ctx); key != "segredo-do-s3" {
		t.Error("a chave do S3 não foi regravada")
	}
	var got, session []byte
	var next int64
	if err := newDB.QueryRow(`SELECT payload FROM ic_outbox LIMIT 1`).Scan(&got); err != nil || !bytes.Equal(got, payload) {
		t.Errorf("fila de saída: %q, %v", got, err)
	}
	if err := newDB.QueryRow(`SELECT session FROM whatsmeow_sessions`).Scan(&session); err != nil || !bytes.Equal(session, payload) {
		t.Errorf("sessão: %q, %v", session, err)
	}
	if err := newDB.QueryRow(`INSERT INTO ic_outbox (instance_id, target, destination, payload) VALUES ('a', 'b', 'c', '') RETURNING id`).Scan(&next); err != nil || next != 6 {
		t.Errorf("contador de ids: %d, %v", next, err)
	}
}

// Backup que quebra no meio da restauração não muda nada no banco.
func TestRestoreFailureKeepsDatabase(t *testing.T) {
	ctx := context.Background()
	db := openDB(t, "icbk_falha")
	s, box := service(t, db, keyA)
	repo := instances.NewRepository(db, box)
	if _, _, err := repo.Create(ctx, instances.CreateParams{Name: "fica", Tenant: "x"}); err != nil {
		t.Fatal(err)
	}
	item, err := s.Create(ctx, KindManual)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.StageSaved(ctx, item.Name, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Confirm(); err != nil {
		t.Fatal(err)
	}
	// Estraga o arquivo depois de conferido.
	raw, _ := os.ReadFile(s.path(pendingFile))
	if err := os.WriteFile(s.path(pendingFile), raw[:len(raw)-20], 0o600); err != nil {
		t.Fatal(err)
	}
	s.ApplyPending(ctx)
	st, _ := s.Status(ctx, true)
	if st.Restored == nil || st.Restored.OK || st.Restored.Error == "" {
		t.Errorf("devia registrar a falha: %+v", st.Restored)
	}
	if list, _ := repo.List(ctx); len(list) != 1 || list[0].Name != "fica" {
		t.Errorf("o banco mudou: %+v", list)
	}
	if _, err := os.Stat(s.path(pendingMeta)); err == nil {
		t.Error("a restauração não pode ficar tentando a cada subida")
	}
	for _, bad := range []string{"../x.icb", "auto-20261222-030000.icb/../../x", filepath.Join("a", item.Name)} {
		if _, _, err := s.Open(ctx, bad); !errors.Is(err, ErrNotFound) {
			t.Errorf("nome %q: %v", bad, err)
		}
	}
}
