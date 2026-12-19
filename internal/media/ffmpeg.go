// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ErrNoFFmpeg: a conversão pedida precisa do ffmpeg, que não foi encontrado.
var ErrNoFFmpeg = errors.New("ffmpeg not available (set FFMPEG_PATH)")

// FFmpeg roda o programa ffmpeg para as conversões que o Go puro não faz.
type FFmpeg struct {
	path string
}

// NewFFmpeg procura o executável (nome no PATH ou caminho completo). Se não
// achar, Available() fica falso e as conversões devolvem ErrNoFFmpeg.
func NewFFmpeg(path string) *FFmpeg {
	if strings.TrimSpace(path) == "" {
		path = "ffmpeg"
	}
	resolved, err := exec.LookPath(path)
	if err != nil {
		return &FFmpeg{}
	}
	return &FFmpeg{path: resolved}
}

func (f *FFmpeg) Available() bool { return f != nil && f.path != "" }

// Path é o executável em uso (vazio se não houver).
func (f *FFmpeg) Path() string {
	if f == nil {
		return ""
	}
	return f.path
}

// run grava a entrada num arquivo temporário (MP4/M4A com o índice no fim não
// abrem por pipe) e devolve a saída padrão e a de erro.
func (f *FFmpeg) run(ctx context.Context, input []byte, args ...string) ([]byte, []byte, error) {
	if !f.Available() {
		return nil, nil, ErrNoFFmpeg
	}
	tmp, err := os.CreateTemp("", "inova-conecta-*")
	if err != nil {
		return nil, nil, err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(input); err != nil {
		tmp.Close()
		return nil, nil, err
	}
	tmp.Close()

	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	full := append([]string{"-hide_banner", "-nostdin", "-i", tmp.Name()}, args...)
	cmd := exec.CommandContext(ctx, f.path, full...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return nil, errOut.Bytes(), fmt.Errorf("ffmpeg: %v: %s", err, lastLine(errOut.String()))
	}
	return out.Bytes(), errOut.Bytes(), nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// VoiceNote converte qualquer áudio para mensagem de voz: ogg/opus, mono,
// 48 kHz, sem metadados.
func (f *FFmpeg) VoiceNote(ctx context.Context, data []byte) ([]byte, error) {
	out, _, err := f.run(ctx, data,
		"-vn", "-map_metadata", "-1", "-ac", "1", "-ar", "48000",
		"-c:a", "libopus", "-b:a", "48k", "-application", "voip",
		"-f", "ogg", "pipe:1")
	if err != nil {
		return nil, err
	}
	if !IsOggOpus(out) {
		return nil, errors.New("ffmpeg: audio conversion produced no output")
	}
	return out, nil
}

// Waveform devolve as 64 barras (0 a 100) que o WhatsApp desenha na mensagem
// de voz, pelo pico de cada trecho do áudio.
func (f *FFmpeg) Waveform(ctx context.Context, data []byte) ([]byte, error) {
	out, _, err := f.run(ctx, data, "-vn", "-ac", "1", "-ar", "8000", "-f", "s16le", "pipe:1")
	if err != nil {
		return nil, err
	}
	return waveform(out), nil
}

func waveform(pcm []byte) []byte {
	const bars = 64
	n := len(pcm) / 2
	if n < bars {
		return nil
	}
	peaks := make([]int, bars)
	top := 1
	for i := 0; i < n; i++ {
		v := int(int16(binary.LittleEndian.Uint16(pcm[i*2:])))
		if v < 0 {
			v = -v
		}
		b := i * bars / n
		if v > peaks[b] {
			peaks[b] = v
		}
		if v > top {
			top = v
		}
	}
	wave := make([]byte, bars)
	for i, p := range peaks {
		wave[i] = byte(p * 100 / top)
	}
	return wave
}

// stickerFilter cabe a imagem em 512x512 mantendo a proporção, com borda
// transparente.
const stickerFilter = "scale=512:512:force_original_aspect_ratio=decrease,format=rgba," +
	"pad=512:512:(ow-iw)/2:(oh-ih)/2:color=0x00000000"

// Sticker converte uma imagem em figurinha WebP 512x512. GIF animado vira
// figurinha animada (até 6 s, 15 quadros por segundo).
func (f *FFmpeg) Sticker(ctx context.Context, data []byte, animated bool) ([]byte, error) {
	var args []string
	if animated {
		args = []string{"-t", "6", "-an", "-vf", "fps=15," + stickerFilter,
			"-c:v", "libwebp_anim", "-loop", "0", "-lossless", "0", "-q:v", "60", "-f", "webp", "pipe:1"}
	} else {
		args = []string{"-frames:v", "1", "-an", "-vf", stickerFilter,
			"-c:v", "libwebp", "-lossless", "0", "-q:v", "80", "-f", "webp", "pipe:1"}
	}
	out, _, err := f.run(ctx, data, args...)
	if err != nil {
		return nil, err
	}
	if !IsWebP(out) {
		return nil, errors.New("ffmpeg: sticker conversion produced no output")
	}
	return out, nil
}

// VideoInfo são os dados que deixam o vídeo com prévia no celular.
type VideoInfo struct {
	Seconds   int
	Width     int
	Height    int
	Thumbnail []byte
}

var durationRe = regexp.MustCompile(`Duration: (\d+):(\d+):(\d+(?:\.\d+)?)`)

// Video lê duração, tamanho (já girado como aparece) e uma miniatura do
// primeiro quadro.
func (f *FFmpeg) Video(ctx context.Context, data []byte) (VideoInfo, error) {
	out, stderr, err := f.run(ctx, data, "-frames:v", "1", "-an", "-f", "image2", "-c:v", "png", "pipe:1")
	if err != nil {
		return VideoInfo{}, err
	}
	info := VideoInfo{Seconds: parseDuration(string(stderr))}
	if img, err := DecodeImage(out); err == nil {
		b := img.Bounds()
		info.Width, info.Height = b.Dx(), b.Dy()
		info.Thumbnail = Thumbnail(img, 100)
	}
	return info, nil
}

func parseDuration(stderr string) int {
	m := durationRe.FindStringSubmatch(stderr)
	if len(m) != 4 {
		return 0
	}
	h, _ := strconv.Atoi(m[1])
	mi, _ := strconv.Atoi(m[2])
	s, _ := strconv.ParseFloat(m[3], 64)
	total := float64(h*3600+mi*60) + s
	return int(total + 0.5)
}
