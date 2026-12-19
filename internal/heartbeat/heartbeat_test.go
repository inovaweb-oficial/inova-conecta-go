// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package heartbeat

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"inova-conecta-go/internal/database"
)

func TestNormalizeEmail(t *testing.T) {
	ok := map[string]string{"Ana@Exemplo.com.br": "ana@exemplo.com.br", " a.b+c@x.io ": "a.b+c@x.io"}
	for in, want := range ok {
		if got, err := NormalizeEmail(in); err != nil || got != want {
			t.Errorf("NormalizeEmail(%q) = %q, %v; quero %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "ana", "ana@", "ana@local", "Ana <ana@x.com>", "a@b.c d"} {
		if _, err := NormalizeEmail(bad); !errors.Is(err, ErrInvalidEmail) {
			t.Errorf("NormalizeEmail(%q) aceitou", bad)
		}
	}
}

// testDB usa TEST_DATABASE_URL (um banco só para teste: as tabelas são criadas
// e as chaves deste pacote são apagadas).
func testDB(t *testing.T) *sql.DB {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL vazio")
	}
	ctx := context.Background()
	db, err := database.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	clean := func() { db.Exec(`DELETE FROM ic_settings WHERE key IN ($1, $2)`, keyInstallID, keyContact) }
	clean()
	t.Cleanup(func() { clean(); db.Close() })
	return db
}

func TestContactFlowAndHeartbeat(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	var mu sync.Mutex
	var got []Payload
	confirm := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p Payload
		json.NewDecoder(r.Body).Decode(&p)
		mu.Lock()
		got = append(got, p)
		c := confirm
		mu.Unlock()
		json.NewEncoder(w).Encode(Reply{OK: true, EmailReceived: c && p.Email != ""})
	}))
	defer srv.Close()

	s, err := New(ctx, db, srv.URL, "9.9.9", nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if s.State() != StatePending || len(s.installID) != 36 {
		t.Fatalf("começo: estado %q, id %q", s.State(), s.installID)
	}

	// Pulou: a tela não aceita outra resposta.
	if err := s.Welcome(ctx, ""); err != nil || s.State() != StateSkipped {
		t.Fatalf("pular: %v, %q", err, s.State())
	}
	if err := s.Welcome(ctx, "a@b.com"); !errors.Is(err, ErrAlreadyAnswered) {
		t.Fatalf("segunda resposta aceita: %v", err)
	}

	// Sinal sem e-mail.
	if err := s.Beat(ctx); err != nil {
		t.Fatal(err)
	}
	// O rodapé substitui o "pulou".
	if err := s.SetEmail(ctx, "Cliente@Exemplo.com"); err != nil || s.State() != StateSaved {
		t.Fatalf("rodapé: %v, %q", err, s.State())
	}
	if err := s.SetEmail(ctx, "outro@exemplo.com"); !errors.Is(err, ErrAlreadySaved) {
		t.Fatalf("segundo e-mail aceito: %v", err)
	}

	// Servidor não confirma: o e-mail vai de novo no próximo.
	s.Beat(ctx)
	mu.Lock()
	confirm = true
	mu.Unlock()
	s.Beat(ctx)
	s.Beat(ctx)

	mu.Lock()
	defer mu.Unlock()
	if len(got) != 4 {
		t.Fatalf("esperava 4 sinais, veio %d", len(got))
	}
	wantEmail := []string{"", "cliente@exemplo.com", "cliente@exemplo.com", ""}
	for i, p := range got {
		if p.InstallID != s.installID || p.Version != "9.9.9" || p.Email != wantEmail[i] {
			t.Errorf("sinal %d = %+v; e-mail esperado %q", i, p, wantEmail[i])
		}
	}
	if st := s.Status(); !st.Sent || st.SentAt == nil || st.LastOK == nil {
		t.Errorf("status depois da confirmação: %+v", st)
	}

	// Reiniciar: mesmo código, e-mail salvo e marcado como enviado.
	s2, err := New(ctx, db, srv.URL, "9.9.9", nil, log)
	if err != nil {
		t.Fatal(err)
	}
	if s2.installID != s.installID || s2.State() != StateSaved || !s2.Status().Sent {
		t.Errorf("depois de reiniciar: %+v", s2.Status())
	}
}

func TestBeatFailureIsReported(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	s, err := New(ctx, db, srv.URL, "1", nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	s.SetEmail(ctx, "a@b.com")
	if err := s.Beat(ctx); err == nil {
		t.Fatal("falha do servidor não apareceu")
	}
	if st := s.Status(); st.Sent || st.LastError == "" {
		t.Errorf("status depois da falha: %+v", st)
	}

	// Sem URL: Run volta na hora e nada é enviado.
	off, _ := New(ctx, db, "", "1", nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	done := make(chan struct{})
	go func() { off.Run(ctx); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run sem URL não voltou")
	}
}
