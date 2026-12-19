// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package serverconf

import (
	"crypto/sha256"
	"strings"
	"testing"
	"time"
)

// A conferência da chave do MCP não precisa do banco (fica em memória).
func TestCheckMCPKey(t *testing.T) {
	f := &Flags{}
	key := MCPKeyPrefix + strings.Repeat("ab", 32)
	if f.CheckMCPKey(key) || f.MCPKey().Configured {
		t.Fatal("sem chave gerada, nada vale")
	}
	f.mcpKey.Store(&mcpKey{hash: sha256.Sum256([]byte(key)), created: time.Now(), hint: key[len(key)-4:]})
	if !f.CheckMCPKey(key) {
		t.Fatal("a chave certa deveria valer")
	}
	for _, bad := range []string{"", key + "x", strings.TrimPrefix(key, MCPKeyPrefix), MCPKeyPrefix + strings.Repeat("cd", 32)} {
		if f.CheckMCPKey(bad) {
			t.Errorf("chave %q não deveria valer", bad)
		}
	}
	if info := f.MCPKey(); !info.Configured || info.Hint != "abab" || info.CreatedAt == nil {
		t.Fatalf("info errada: %+v", info)
	}
	f.mcpKey.Store(nil) // revogar
	if f.CheckMCPKey(key) {
		t.Fatal("chave revogada não pode valer")
	}
}
