// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

// Package backup faz, guarda, envia (S3) e restaura cópias do banco: conexões,
// chaves das sessões, configurações e a fila de saída.
//
// O arquivo (.icb) é comprimido e criptografado com uma chave derivada da
// TOKEN_ENCRYPTION_KEY. Não usa pg_dump: funciona com qualquer Postgres e entre
// servidores com usuário, banco e chave diferentes.
package backup

import (
	"bufio"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

var (
	// ErrWrongKey: o arquivo é um backup, mas foi feito com outra TOKEN_ENCRYPTION_KEY.
	ErrWrongKey = errors.New("a TOKEN_ENCRYPTION_KEY não é a do servidor que fez este backup")
	// ErrNotBackup: o arquivo não é um backup do Inova Conecta Go.
	ErrNotBackup = errors.New("o arquivo não é um backup do Inova Conecta Go")
	// ErrCorrupt: arquivo cortado ou alterado.
	ErrCorrupt = errors.New("arquivo de backup incompleto ou alterado")
)

const (
	magic     = "ICBK1\n"
	saltSize  = 16
	chunkSize = 64 << 10
	lastChunk = 1 << 31 // marca no tamanho do último pedaço
)

func newAEAD(key string, salt []byte) (cipher.AEAD, error) {
	k, err := hkdf.Key(sha256.New, []byte(key), salt, "inova-conecta-go backup v1", 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// chunkNonce muda a cada pedaço e marca o último: pedaço trocado de lugar,
// repetido ou cortado não abre. A chave é única por arquivo (salt).
func chunkNonce(n uint64, last bool) []byte {
	b := make([]byte, 12)
	binary.BigEndian.PutUint64(b[3:11], n)
	if last {
		b[11] = 1
	}
	return b
}

type sealWriter struct {
	w    io.Writer
	aead cipher.AEAD
	buf  []byte
	n    uint64
}

func newSealWriter(w io.Writer, key string) (*sealWriter, error) {
	salt := make([]byte, saltSize)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	aead, err := newAEAD(key, salt)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(append([]byte(magic), salt...)); err != nil {
		return nil, err
	}
	return &sealWriter{w: w, aead: aead, buf: make([]byte, 0, chunkSize)}, nil
}

func (s *sealWriter) Write(p []byte) (int, error) {
	total := len(p)
	for len(p) > 0 {
		if len(s.buf) == chunkSize {
			if err := s.flush(false); err != nil {
				return 0, err
			}
		}
		n := min(chunkSize-len(s.buf), len(p))
		s.buf = append(s.buf, p[:n]...)
		p = p[n:]
	}
	return total, nil
}

func (s *sealWriter) flush(last bool) error {
	out := s.aead.Seal(nil, chunkNonce(s.n, last), s.buf, nil)
	size := uint32(len(out))
	if last {
		size |= lastChunk
	}
	if err := binary.Write(s.w, binary.BigEndian, size); err != nil {
		return err
	}
	s.n++
	s.buf = s.buf[:0]
	_, err := s.w.Write(out)
	return err
}

func (s *sealWriter) Close() error { return s.flush(true) }

type openReader struct {
	r    io.Reader
	aead cipher.AEAD
	buf  []byte
	n    uint64
	done bool
}

func newOpenReader(r io.Reader, key string) (*openReader, error) {
	head := make([]byte, len(magic)+saltSize)
	if _, err := io.ReadFull(r, head); err != nil || string(head[:len(magic)]) != magic {
		return nil, ErrNotBackup
	}
	aead, err := newAEAD(key, head[len(magic):])
	if err != nil {
		return nil, err
	}
	return &openReader{r: r, aead: aead}, nil
}

func (o *openReader) Read(p []byte) (int, error) {
	for len(o.buf) == 0 {
		if o.done {
			return 0, io.EOF
		}
		if err := o.next(); err != nil {
			return 0, err
		}
	}
	n := copy(p, o.buf)
	o.buf = o.buf[n:]
	return n, nil
}

func (o *openReader) next() error {
	var size uint32
	if err := binary.Read(o.r, binary.BigEndian, &size); err != nil {
		return ErrCorrupt // acabou antes do último pedaço
	}
	last := size&lastChunk != 0
	size &^= lastChunk
	if size > chunkSize+64 {
		return ErrCorrupt
	}
	raw := make([]byte, size)
	if _, err := io.ReadFull(o.r, raw); err != nil {
		return ErrCorrupt
	}
	plain, err := o.aead.Open(raw[:0], chunkNonce(o.n, last), raw, nil)
	if err != nil {
		if o.n == 0 {
			return ErrWrongKey
		}
		return ErrCorrupt
	}
	o.n++
	o.buf, o.done = plain, last
	return nil
}

// Conteúdo, dentro da criptografia e do gzip: uma sequência de quadros
// (tipo, tamanho, dados).
const (
	frameManifest = 'M' // Manifest (JSON)
	frameTable    = 'T' // tableInfo (JSON)
	frameData     = 'D' // linhas no formato texto do COPY
	frameRows     = 'E' // fim da tabela: total de linhas (JSON)
	frameEnd      = 'Z' // fim do backup
	maxFrame      = 256 << 20
)

type fileWriter struct {
	seal *sealWriter
	gz   *gzip.Writer
}

func newFileWriter(w io.Writer, key string) (*fileWriter, error) {
	seal, err := newSealWriter(w, key)
	if err != nil {
		return nil, err
	}
	return &fileWriter{seal: seal, gz: gzip.NewWriter(seal)}, nil
}

func (f *fileWriter) frame(kind byte, data []byte) error {
	head := [5]byte{kind}
	binary.BigEndian.PutUint32(head[1:], uint32(len(data)))
	if _, err := f.gz.Write(head[:]); err != nil {
		return err
	}
	_, err := f.gz.Write(data)
	return err
}

func (f *fileWriter) json(kind byte, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return f.frame(kind, b)
}

// Write recebe as linhas do COPY.
func (f *fileWriter) Write(p []byte) (int, error) { return len(p), f.frame(frameData, p) }

func (f *fileWriter) Close() error {
	if err := f.frame(frameEnd, nil); err != nil {
		return err
	}
	if err := f.gz.Close(); err != nil {
		return err
	}
	return f.seal.Close()
}

type fileReader struct {
	r *bufio.Reader
}

func newFileReader(r io.Reader, key string) (*fileReader, error) {
	open, err := newOpenReader(bufio.NewReaderSize(r, 128<<10), key)
	if err != nil {
		return nil, err
	}
	gz, err := gzip.NewReader(open)
	if err != nil {
		if errors.Is(err, ErrWrongKey) {
			return nil, err
		}
		return nil, ErrCorrupt
	}
	return &fileReader{r: bufio.NewReaderSize(gz, 128<<10)}, nil
}

func (f *fileReader) next() (byte, []byte, error) {
	var head [5]byte
	if _, err := io.ReadFull(f.r, head[:]); err != nil {
		return 0, nil, ErrCorrupt
	}
	size := binary.BigEndian.Uint32(head[1:])
	if size > maxFrame {
		return 0, nil, ErrCorrupt
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(f.r, data); err != nil {
		return 0, nil, ErrCorrupt
	}
	return head[0], data, nil
}

func (f *fileReader) json(kind byte, v any) error {
	k, data, err := f.next()
	if err != nil {
		return err
	}
	if k != kind || json.Unmarshal(data, v) != nil {
		return ErrCorrupt
	}
	return nil
}

// end confere se o arquivo termina mesmo aqui (lê até o último pedaço).
func (f *fileReader) end() error {
	if _, err := f.r.ReadByte(); err != io.EOF {
		return ErrCorrupt
	}
	return nil
}

// rowsReader entrega ao COPY as linhas de uma tabela, até o quadro de fim.
type rowsReader struct {
	f    *fileReader
	buf  []byte
	rows int64
	done bool
}

func (r *rowsReader) Read(p []byte) (int, error) {
	for len(r.buf) == 0 {
		if r.done {
			return 0, io.EOF
		}
		kind, data, err := r.f.next()
		if err != nil {
			return 0, err
		}
		switch kind {
		case frameData:
			r.buf = data
		case frameRows:
			if json.Unmarshal(data, &r.rows) != nil {
				return 0, ErrCorrupt
			}
			r.done = true
		default:
			return 0, fmt.Errorf("%w: quadro %q", ErrCorrupt, kind)
		}
	}
	n := copy(p, r.buf)
	r.buf = r.buf[n:]
	return n, nil
}
