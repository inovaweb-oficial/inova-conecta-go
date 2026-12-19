// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package compat

import (
	"net/http"
	"testing"
)

// As rotas da Evolution Go não podem conflitar no roteador (o Go entra em pânico na subida).
func TestRegisterDoesNotPanic(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("conflito de rotas: %v", r)
		}
	}()
	(&Handler{}).Register(http.NewServeMux())
}
