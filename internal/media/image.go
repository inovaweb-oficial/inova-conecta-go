// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package media

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"

	// Formatos que sabemos ler.
	_ "image/gif"
	_ "image/png"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Image é uma foto pronta para envio.
type Image struct {
	Data      []byte
	Mimetype  string
	Width     int
	Height    int
	Thumbnail []byte // JPEG pequeno para a prévia (pode faltar)
}

// ErrImageFormat: o conteúdo não é uma imagem que saibamos ler.
var ErrImageFormat = errors.New("invalid image format: only jpeg, png, webp and gif are accepted")

// PrepareImage deixa a foto no formato que o WhatsApp mostra: JPEG e PNG vão
// como vieram; WebP e GIF viram JPEG (primeiro quadro). Junta largura, altura
// e miniatura.
func PrepareImage(data []byte) (Image, error) {
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return Image{}, ErrImageFormat
	}
	b := img.Bounds()
	out := Image{Width: b.Dx(), Height: b.Dy(), Thumbnail: Thumbnail(img, 72)}
	switch format {
	case "jpeg":
		out.Data, out.Mimetype = data, "image/jpeg"
	case "png":
		out.Data, out.Mimetype = data, "image/png"
	default:
		out.Data, out.Mimetype = EncodeJPEG(img, 90), "image/jpeg"
	}
	return out, nil
}

// DecodeImage lê uma imagem de qualquer formato suportado.
func DecodeImage(data []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrImageFormat
	}
	return img, nil
}

// Thumbnail reduz a imagem para que o maior lado tenha no máximo maxSide
// pixels e devolve em JPEG (fundo branco onde houver transparência).
func Thumbnail(img image.Image, maxSide int) []byte {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	if w > maxSide || h > maxSide {
		if w >= h {
			h = max(1, h*maxSide/w)
			w = maxSide
		} else {
			w = max(1, w*maxSide/h)
			h = maxSide
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
	return EncodeJPEG(dst, 75)
}

// EncodeJPEG grava em JPEG (fundo branco onde houver transparência).
func EncodeJPEG(img image.Image, quality int) []byte {
	b := img.Bounds()
	flat := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(flat, flat.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.Draw(flat, flat.Bounds(), img, b.Min, draw.Over)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, flat, &jpeg.Options{Quality: quality}); err != nil {
		return nil
	}
	return buf.Bytes()
}
