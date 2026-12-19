// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package media

import (
	"bytes"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
)

// Sniff descobre o tipo pelo conteúdo (sem parâmetros, ex.: "image/png").
func Sniff(data []byte) string {
	switch {
	case IsWebP(data):
		return "image/webp"
	case IsOggOpus(data):
		return "audio/ogg"
	case HasFtyp(data):
		return "video/mp4"
	}
	t, _, _ := mime.ParseMediaType(http.DetectContentType(data))
	return t
}

// IsWebP: contêiner RIFF com a marca WEBP.
func IsWebP(data []byte) bool {
	return len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP"
}

// IsAnimatedWebP: WebP estendido (VP8X) com o bit de animação ligado.
func IsAnimatedWebP(data []byte) bool {
	return IsWebP(data) && len(data) >= 21 && string(data[12:16]) == "VP8X" && data[20]&0x02 != 0
}

// HasFtyp: contêiner da família MP4/MOV (caixa "ftyp" logo no início).
func HasFtyp(data []byte) bool {
	return len(data) >= 12 && string(data[4:8]) == "ftyp"
}

// IsOggOpus: arquivo Ogg cuja primeira página traz o cabeçalho do Opus.
func IsOggOpus(data []byte) bool {
	if len(data) < 36 || string(data[0:4]) != "OggS" {
		return false
	}
	end := 200
	if end > len(data) {
		end = len(data)
	}
	return bytes.Contains(data[:end], []byte("OpusHead"))
}

// DocumentMime escolhe o tipo de um documento: o informado (se não for
// genérico), depois a extensão do nome e por último o conteúdo.
func DocumentMime(declared, filename string, data []byte) string {
	if t := clean(declared); t != "" && t != "application/octet-stream" {
		return t
	}
	if ext := strings.ToLower(filepath.Ext(filename)); ext != "" {
		if t := clean(mime.TypeByExtension(ext)); t != "" {
			return t
		}
	}
	if t := Sniff(data); t != "" && t != "text/plain" {
		return t
	}
	if t := clean(declared); t != "" {
		return t
	}
	return "application/octet-stream"
}

func clean(t string) string {
	t = strings.TrimSpace(t)
	if t == "" {
		return ""
	}
	if parsed, _, err := mime.ParseMediaType(t); err == nil {
		return parsed
	}
	return ""
}
