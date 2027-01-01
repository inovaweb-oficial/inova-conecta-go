// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/types"
)

// Story e lista de transmissão chegam marcados como grupo, mas não têm dados de
// grupo: consultar parava a conexão por 30 s a cada story.
func TestGroupInfoOnlyForGroups(t *testing.T) {
	s := &Session{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	calls := 0
	fetch := func(context.Context, types.JID) (*types.GroupInfo, error) {
		calls++
		return &types.GroupInfo{}, nil
	}
	for _, jid := range []types.JID{types.StatusBroadcastJID, types.NewJID("123", types.BroadcastServer), types.NewJID("5545", types.DefaultUserServer)} {
		if s.groupInfoFrom(context.Background(), jid, fetch) != nil || calls != 0 {
			t.Fatalf("%s não é grupo e não pode ser consultado (consultas: %d)", jid, calls)
		}
	}
	group := types.NewJID("123", types.GroupServer)
	for range 3 {
		if s.groupInfoFrom(context.Background(), group, fetch) == nil {
			t.Fatal("grupo de verdade deveria trazer os dados")
		}
	}
	if calls != 1 {
		t.Fatalf("grupo consultado %d vezes, queria 1", calls)
	}
}

func TestGroupInfoRemembersOnlyTimeout(t *testing.T) {
	group := types.NewJID("123", types.GroupServer)
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"sem resposta", fmt.Errorf("consulta: %w", context.DeadlineExceeded), 1},
		{"falha imediata", errors.New("sem conexão"), 3},
	}
	for _, c := range cases {
		s := &Session{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
		calls := 0
		fetch := func(context.Context, types.JID) (*types.GroupInfo, error) {
			calls++
			return nil, c.err
		}
		for range 3 {
			if s.groupInfoFrom(context.Background(), group, fetch) != nil {
				t.Fatalf("%s: não deveria ter dados", c.name)
			}
		}
		if calls != c.want {
			t.Errorf("%s: %d consultas, queria %d", c.name, calls, c.want)
		}
		// Mudança no grupo libera a consulta na hora.
		s.invalidateGroup(group)
		s.groupInfoFrom(context.Background(), group, fetch)
		if calls != c.want+1 {
			t.Errorf("%s: deveria consultar de novo depois da mudança no grupo", c.name)
		}
	}
	now := time.Now()
	if !(groupEntry{at: now.Add(-groupInfoRetry / 2)}).valid(now) || (groupEntry{at: now.Add(-groupInfoRetry)}).valid(now) {
		t.Error("a falta de resposta deveria valer por groupInfoRetry")
	}
}
