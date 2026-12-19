// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package instances

import (
	"context"
	"os"
	"testing"

	"inova-conecta-go/internal/database"
	"inova-conecta-go/internal/secret"
)

// TestFindByTokenRepairsSealedToken: com a TOKEN_ENCRYPTION_KEY trocada, a
// chave guardada não abre; a primeira chamada com a chave certa a regrava.
// Usa TEST_DATABASE_URL (banco só para teste).
func TestFindByTokenRepairsSealedToken(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL vazio")
	}
	ctx := context.Background()
	db, err := database.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}

	oldBox, _ := secret.New("chave-antiga-de-teste-1234")
	newBox, _ := secret.New("chave-nova-de-teste-56789")
	before := NewRepository(db, oldBox)
	inst, token, err := before.Create(ctx, CreateParams{Name: "teste-regrava-chave", Tenant: "teste"})
	if err != nil {
		t.Fatal(err)
	}
	defer before.Delete(ctx, inst.ID)

	after := NewRepository(db, newBox)
	if _, err := after.Token(ctx, inst.ID); err == nil {
		t.Fatal("a chave antiga não deveria abrir com a TOKEN_ENCRYPTION_KEY nova")
	}
	var repaired []string
	after.OnTokenRepaired(func(id, _ string) { repaired = append(repaired, id) })

	if _, err := after.FindByToken(ctx, "chave-errada"); err == nil {
		t.Fatal("chave errada não pode achar conexão")
	}
	if len(repaired) != 0 {
		t.Fatal("chave errada não pode regravar nada")
	}

	got, err := after.FindByToken(ctx, token)
	if err != nil || got.ID != inst.ID {
		t.Fatalf("FindByToken = %v, %v", got.ID, err)
	}
	if len(repaired) != 1 || repaired[0] != inst.ID {
		t.Fatalf("aviso de chave regravada = %v", repaired)
	}
	if plain, err := after.Token(ctx, inst.ID); err != nil || plain != token {
		t.Fatalf("Token depois de regravar = %q, %v", plain, err)
	}

	// Já certa: não regrava de novo.
	if _, err := after.FindByToken(ctx, token); err != nil {
		t.Fatal(err)
	}
	if len(repaired) != 1 {
		t.Fatalf("regravou de novo sem precisar: %v", repaired)
	}
}
