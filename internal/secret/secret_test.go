// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package secret

import "testing"

func TestSealOpen(t *testing.T) {
	box, err := New("chave-de-teste-com-16+")
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := box.Seal("evo_abc123")
	if err != nil {
		t.Fatal(err)
	}
	if sealed == "evo_abc123" {
		t.Fatal("não criptografou")
	}
	plain, err := box.Open(sealed)
	if err != nil || plain != "evo_abc123" {
		t.Fatalf("abrir: %q %v", plain, err)
	}

	other, _ := New("outra-chave-qualquer-16")
	if _, err := other.Open(sealed); err == nil {
		t.Fatal("outra chave não pode abrir")
	}
	if _, err := New("curta"); err == nil {
		t.Fatal("chave curta deveria falhar")
	}
}
