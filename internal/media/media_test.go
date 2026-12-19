// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package media

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"math"
	"os"
	"strings"
	"testing"
)

// oggPage monta uma página Ogg mínima (sem CRC: a leitura não confere).
func oggPage(granule uint64, payload []byte) []byte {
	h := make([]byte, 27)
	copy(h, "OggS")
	binary.LittleEndian.PutUint64(h[6:], granule)
	var segs []byte
	n := len(payload)
	for n >= 255 {
		segs = append(segs, 255)
		n -= 255
	}
	segs = append(segs, byte(n))
	h[26] = byte(len(segs))
	return append(append(h, segs...), payload...)
}

func fakeOpus(preSkip uint16, lastGranule uint64) []byte {
	head := make([]byte, 19)
	copy(head, "OpusHead")
	head[8], head[9] = 1, 1
	binary.LittleEndian.PutUint16(head[10:], preSkip)
	var b []byte
	b = append(b, oggPage(0, head)...)
	b = append(b, oggPage(0, []byte("OpusTags"))...)
	b = append(b, oggPage(48000, make([]byte, 40))...)
	b = append(b, oggPage(lastGranule, make([]byte, 40))...)
	return b
}

func TestOpusSeconds(t *testing.T) {
	data := fakeOpus(312, 312+48000*7+100)
	if !IsOggOpus(data) {
		t.Fatal("deveria reconhecer ogg/opus")
	}
	if s, ok := OpusSeconds(data); !ok || s != 8 { // 7 s e um pouco: arredonda para cima
		t.Fatalf("duração = %d (%v), esperado 8", s, ok)
	}
	if _, ok := OpusSeconds([]byte("não é ogg")); ok {
		t.Fatal("conteúdo qualquer não tem duração")
	}
}

func TestSniffAndFlags(t *testing.T) {
	webp := append([]byte("RIFF\x00\x00\x00\x00WEBPVP8X"), make([]byte, 10)...)
	if !IsWebP(webp) || IsAnimatedWebP(webp) {
		t.Fatal("WebP estático")
	}
	webp[20] = 0x02
	if !IsAnimatedWebP(webp) {
		t.Fatal("WebP animado")
	}
	mp4 := append([]byte{0, 0, 0, 0x18}, []byte("ftypisom")...)
	if Sniff(append(mp4, 0, 0, 0, 0)) != "video/mp4" {
		t.Fatal("mp4 pela caixa ftyp")
	}
	if Sniff([]byte("%PDF-1.7\n")) != "application/pdf" {
		t.Fatal("pdf")
	}
}

func TestDocumentMime(t *testing.T) {
	pdf := []byte("%PDF-1.7\n")
	cases := []struct{ declared, name, want string }{
		{"application/pdf", "x.bin", "application/pdf"},
		{"application/octet-stream", "nota.pdf", "application/pdf"},
		{"", "", "application/pdf"},
		{"text/csv; charset=utf-8", "", "text/csv"},
	}
	for _, c := range cases {
		if got := DocumentMime(c.declared, c.name, pdf); got != c.want {
			t.Errorf("DocumentMime(%q,%q) = %q, esperado %q", c.declared, c.name, got, c.want)
		}
	}
}

func TestLoadInline(t *testing.T) {
	l := NewLoader(10)
	raw := []byte("olá mundo")[:9]
	enc := base64.StdEncoding.EncodeToString(raw)
	for _, src := range []string{enc, "data:text/plain;base64," + enc, strings.TrimRight(enc, "=")} {
		got, _, err := l.Load(context.Background(), src)
		if err != nil || !bytes.Equal(got, raw) {
			t.Fatalf("Load(%q) = %q, %v", src, got, err)
		}
	}
	if _, typ, _ := l.Load(context.Background(), "data:image/png;base64,"+enc); typ != "image/png" {
		t.Fatalf("tipo do data URI = %q", typ)
	}
	if _, _, err := l.Load(context.Background(), base64.StdEncoding.EncodeToString(make([]byte, 50))); err != ErrTooLarge {
		t.Fatalf("esperado ErrTooLarge, veio %v", err)
	}
	if _, _, err := l.Load(context.Background(), "%%%"); err == nil {
		t.Fatal("lixo deveria falhar")
	}
}

func testImage(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 200, 255})
		}
	}
	return img
}

func TestPrepareImage(t *testing.T) {
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, testImage(300, 150))
	img, err := PrepareImage(pngBuf.Bytes())
	if err != nil || img.Mimetype != "image/png" || img.Width != 300 || img.Height != 150 || !bytes.Equal(img.Data, pngBuf.Bytes()) {
		t.Fatalf("PNG deve ir como veio: %+v %v", img.Mimetype, err)
	}
	thumb, err := DecodeImage(img.Thumbnail)
	if err != nil || thumb.Bounds().Dx() != 72 || thumb.Bounds().Dy() != 36 {
		t.Fatalf("miniatura 72x36, veio %v %v", thumb.Bounds(), err)
	}

	var gifBuf bytes.Buffer
	_ = gif.Encode(&gifBuf, testImage(40, 40), nil)
	img, err = PrepareImage(gifBuf.Bytes())
	if err != nil || img.Mimetype != "image/jpeg" || Sniff(img.Data) != "image/jpeg" {
		t.Fatalf("GIF vira JPEG: %v %v", img.Mimetype, err)
	}
	if _, err := PrepareImage([]byte("não é imagem")); err != ErrImageFormat {
		t.Fatalf("esperado ErrImageFormat, veio %v", err)
	}
}

func TestWaveformAndDuration(t *testing.T) {
	pcm := make([]byte, 2*6400)
	for i := 0; i < 6400; i++ {
		v := int16(math.Sin(float64(i)/10) * float64(i*5))
		binary.LittleEndian.PutUint16(pcm[i*2:], uint16(v))
	}
	w := waveform(pcm)
	if len(w) != 64 || w[63] != 100 || w[0] >= w[63] {
		t.Fatalf("forma de onda crescente terminando em 100: %v", w)
	}
	if waveform(make([]byte, 10)) != nil {
		t.Fatal("áudio curto demais não tem forma de onda")
	}
	if d := parseDuration("  Duration: 00:01:05.60, start: 0"); d != 66 {
		t.Fatalf("duração = %d, esperado 66", d)
	}
}

func TestPreviewParsing(t *testing.T) {
	page := `<html><head><title>Título da aba</title>
<meta name="description" content="descrição simples">
<meta property="og:description" content="descrição og">
<meta property="og:image" content="/img/capa.jpg"></head><body>x</body></html>`
	p := parsePreview(strings.NewReader(page))
	if p.Title != "Título da aba" || p.Description != "descrição og" || p.Image != "/img/capa.jpg" {
		t.Fatalf("prévia errada: %+v", p)
	}
	if got := FindURL("veja (https://exemplo.com.br/a?b=1)."); got != "https://exemplo.com.br/a?b=1" {
		t.Fatalf("FindURL = %q", got)
	}
}

// Com o ffmpeg instalado: voz, figurinha e vídeo de verdade.
func TestFFmpegConversions(t *testing.T) {
	f := NewFFmpeg(os.Getenv("FFMPEG_PATH"))
	if !f.Available() {
		t.Skip("ffmpeg não encontrado")
	}
	ctx := context.Background()
	// 2 s de tom em WAV gerado à mão.
	wav := makeWAV(8000, 2)
	voice, err := f.VoiceNote(ctx, wav)
	if err != nil {
		t.Fatal(err)
	}
	if s, ok := OpusSeconds(voice); !ok || s != 2 {
		t.Fatalf("voz com 2 s, veio %d %v", s, ok)
	}
	if w, err := f.Waveform(ctx, voice); err != nil || len(w) != 64 {
		t.Fatalf("forma de onda: %v %v", len(w), err)
	}
	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, testImage(300, 120))
	st, err := f.Sticker(ctx, pngBuf.Bytes(), false)
	if err != nil || !IsWebP(st) || IsAnimatedWebP(st) {
		t.Fatalf("figurinha: %v", err)
	}
	if cfg, err := DecodeImage(st); err != nil || cfg.Bounds().Dx() != 512 || cfg.Bounds().Dy() != 512 {
		t.Fatalf("figurinha 512x512: %v", err)
	}
	anim := &gif.GIF{}
	for i := 0; i < 3; i++ {
		pal := image.NewPaletted(image.Rect(0, 0, 32, 32), []color.Color{color.White, color.RGBA{uint8(i * 80), 0, 0, 255}})
		pal.SetColorIndex(i*5, i*5, 1)
		anim.Image = append(anim.Image, pal)
		anim.Delay = append(anim.Delay, 20)
	}
	var gifBuf bytes.Buffer
	_ = gif.EncodeAll(&gifBuf, anim)
	st, err = f.Sticker(ctx, gifBuf.Bytes(), true)
	if err != nil || !IsAnimatedWebP(st) {
		t.Fatalf("figurinha animada: %v", err)
	}
}

func makeWAV(rate, seconds int) []byte {
	n := rate * seconds
	data := make([]byte, n*2)
	for i := 0; i < n; i++ {
		binary.LittleEndian.PutUint16(data[i*2:], uint16(int16(math.Sin(float64(i)*2*math.Pi*440/float64(rate))*8000)))
	}
	var b bytes.Buffer
	b.WriteString("RIFF")
	_ = binary.Write(&b, binary.LittleEndian, uint32(36+len(data)))
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(rate), uint32(rate * 2), uint16(2), uint16(16)} {
		_ = binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	_ = binary.Write(&b, binary.LittleEndian, uint32(len(data)))
	b.Write(data)
	return b.Bytes()
}
