// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package logbuf

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestBufferAndRedaction(t *testing.T) {
	buf := New(3)
	var out bytes.Buffer
	log := slog.New(NewHandler(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug}), buf))
	log.Info("conectada", "instancia", "comercial")
	log.Warn("caiu", "modulo", "vendas/Socket")
	log.Info("rabbit", "url", "amqp://user:senha@host:5672/")
	log.Error("chave", "token", "abc", "valor", strings.Repeat("a1", 25))

	all := buf.Query(Filter{})
	if len(all) != 3 || all[0].Message != "caiu" {
		t.Fatalf("anel de 3 deve guardar os 3 últimos: %+v", all)
	}
	if all[0].Instance != "vendas" {
		t.Fatalf("conexão pelo módulo da biblioteca: %q", all[0].Instance)
	}
	if strings.Contains(all[1].Attrs["url"], "senha") || all[2].Attrs["token"] != "***" || all[2].Attrs["valor"] != "***" {
		t.Fatalf("segredos devem sair mascarados: %+v %+v", all[1].Attrs, all[2].Attrs)
	}
	if got := buf.Query(Filter{MinLevel: slog.LevelError}); len(got) != 1 || got[0].Level != "ERROR" {
		t.Fatalf("filtro de nível: %+v", got)
	}
	if got := buf.Query(Filter{Instance: "VENDAS"}); len(got) != 1 {
		t.Fatalf("filtro por conexão: %+v", got)
	}
	if got := buf.Query(Filter{Limit: 1}); len(got) != 1 || got[0].Message != "chave" {
		t.Fatalf("limite pega os mais recentes: %+v", got)
	}
}
