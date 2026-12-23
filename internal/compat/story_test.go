// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package compat

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/media"
)

func TestParseColor(t *testing.T) {
	if n, err := parseColor("#1E88E5", ""); err != nil || n != 0xFF1E88E5 {
		t.Fatalf("cor = %x, %v", n, err)
	}
	if n, err := parseColor("", "#075E54"); err != nil || n != 0xFF075E54 {
		t.Fatalf("cor padrão = %x, %v", n, err)
	}
	for _, bad := range []string{"azul", "#12", "#1234567", "#GGGGGG", "+12345"} {
		if _, err := parseColor(bad, ""); err == nil {
			t.Errorf("%q deveria ser recusada", bad)
		}
	}
}

func TestStoryText(t *testing.T) {
	msg, err := storyText(storyBody{Text: " Olá ", BackgroundColor: "#112233", Font: "Bold"})
	if err != nil {
		t.Fatal(err)
	}
	e := msg.ExtendedTextMessage
	if e.GetText() != "Olá" || e.GetBackgroundArgb() != 0xFF112233 || e.GetTextArgb() != 0xFFFFFFFF || e.GetFont() != storyFonts["bold"] {
		t.Fatalf("story montado errado: %v", e)
	}
	if _, err := storyText(storyBody{Text: strings.Repeat("ç", storyTextMax)}); err != nil {
		t.Errorf("texto no limite recusado: %v", err)
	}
	if _, err := storyText(storyBody{Text: strings.Repeat("ç", storyTextMax+1)}); err == nil {
		t.Error("texto acima do limite aceito")
	}
	if _, err := storyText(storyBody{Text: "x", Font: "comic"}); err == nil {
		t.Error("fonte desconhecida aceita")
	}
}

// Pedido errado é recusado antes de falar com o WhatsApp.
func TestSendStoryValidation(t *testing.T) {
	h := &Handler{loader: media.NewLoader(1 << 20)}
	for body, want := range map[string]string{
		`{}`:                            "type must be",
		`{"type":"document","url":"x"}`: "type must be",
		`{"type":"text"}`:               "text is required",
		`{"type":"image"}`:              "url is required",
		`{"type":"audio","url":"x","backgroundColor":"verde"}`: "invalid color",
	} {
		w := httptest.NewRecorder()
		h.sendStory(w, httptest.NewRequest(http.MethodPost, "/send/story", strings.NewReader(body)), instances.Instance{})
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s: %d %s", body, w.Code, w.Body.String())
		}
	}
}
