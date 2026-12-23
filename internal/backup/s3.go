// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package backup

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// s3Client fala com qualquer armazenamento compatível com S3 (AWS, RustFS,
// MinIO, Cloudflare R2...): só o necessário, com assinatura V4.
type s3Client struct {
	http     *http.Client
	endpoint *url.URL
	region   string
	bucket   string
	prefix   string // pasta dentro do bucket ("" ou terminando em "/")
	key      string
	secret   string
}

type s3Object struct {
	Name string
	Size int64
}

func newS3(c S3Settings, secret string, web *http.Client) (*s3Client, error) {
	u, err := url.Parse(strings.TrimRight(c.Endpoint, "/"))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("endereço do S3 inválido (ex.: https://s3.exemplo.com)")
	}
	if c.Bucket == "" || c.AccessKey == "" || secret == "" {
		return nil, errors.New("informe o bucket, a chave de acesso e a chave secreta do S3")
	}
	prefix := strings.Trim(c.Folder, "/")
	if prefix != "" {
		prefix += "/"
	}
	region := c.Region
	if region == "" {
		region = "us-east-1"
	}
	return &s3Client{http: web, endpoint: u, region: region, bucket: c.Bucket, prefix: prefix, key: c.AccessKey, secret: secret}, nil
}

func hmacSum(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(data))
	return h.Sum(nil)
}

// awsEscape codifica como a assinatura V4 exige (tudo menos letras, números e -_.~).
func awsEscape(s string, keepSlash bool) string {
	var b strings.Builder
	for i := range len(s) {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-_.~", c) >= 0 || (keepSlash && c == '/') {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func (s *s3Client) do(ctx context.Context, method, object string, query map[string]string, body io.Reader, size int64) (*http.Response, error) {
	path := strings.TrimRight(s.endpoint.Path, "/") + "/" + s.bucket
	if object != "" {
		path += "/" + s.prefix + object
	}
	params := make([]string, 0, len(query))
	for k, v := range query {
		params = append(params, awsEscape(k, false)+"="+awsEscape(v, false))
	}
	sort.Strings(params)
	u := *s.endpoint
	u.Path, u.RawPath, u.RawQuery = path, awsEscape(path, true), strings.Join(params, "&")
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.ContentLength = size
	}
	now := time.Now().UTC()
	stamp, day := now.Format("20060102T150405Z"), now.Format("20060102")
	const payload = "UNSIGNED-PAYLOAD" // o arquivo já vai criptografado e autenticado
	req.Header.Set("x-amz-date", stamp)
	req.Header.Set("x-amz-content-sha256", payload)
	const signed = "host;x-amz-content-sha256;x-amz-date"
	canonical := strings.Join([]string{method, u.EscapedPath(), u.RawQuery,
		"host:" + u.Host, "x-amz-content-sha256:" + payload, "x-amz-date:" + stamp, "", signed, payload}, "\n")
	scope := day + "/" + s.region + "/s3/aws4_request"
	sum := sha256.Sum256([]byte(canonical))
	toSign := strings.Join([]string{"AWS4-HMAC-SHA256", stamp, scope, hex.EncodeToString(sum[:])}, "\n")
	k := hmacSum(hmacSum(hmacSum(hmacSum([]byte("AWS4"+s.secret), day), s.region), "s3"), "aws4_request")
	req.Header.Set("Authorization", fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.key, scope, signed, hex.EncodeToString(hmacSum(k, toSign))))
	resp, err := s.http.Do(req)
	if err != nil {
		var ue *url.Error // sem o endereço completo na mensagem
		if errors.As(err, &ue) {
			err = ue.Err
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, errors.New("o S3 não respondeu a tempo")
		}
		return nil, fmt.Errorf("S3 não respondeu: %w", err)
	}
	if resp.StatusCode >= 300 {
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		var e struct {
			Code    string `xml:"Code"`
			Message string `xml:"Message"`
		}
		_ = xml.Unmarshal(raw, &e)
		return nil, fmt.Errorf("o S3 recusou (HTTP %d%s)", resp.StatusCode, strings.TrimRight(" "+e.Code+": "+e.Message, ": "))
	}
	return resp, nil
}

func (s *s3Client) put(ctx context.Context, name string, body io.Reader, size int64) error {
	resp, err := s.do(ctx, http.MethodPut, name, nil, body, size)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func (s *s3Client) get(ctx context.Context, name string) (io.ReadCloser, int64, error) {
	resp, err := s.do(ctx, http.MethodGet, name, nil, nil, 0)
	if err != nil {
		return nil, 0, err
	}
	return resp.Body, resp.ContentLength, nil
}

func (s *s3Client) remove(ctx context.Context, name string) error {
	resp, err := s.do(ctx, http.MethodDelete, name, nil, nil, 0)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func (s *s3Client) list(ctx context.Context) ([]s3Object, error) {
	out, token := []s3Object{}, ""
	for {
		q := map[string]string{"list-type": "2", "prefix": s.prefix}
		if token != "" {
			q["continuation-token"] = token
		}
		resp, err := s.do(ctx, http.MethodGet, "", q, nil, 0)
		if err != nil {
			return nil, err
		}
		var page struct {
			Contents []struct {
				Key  string `xml:"Key"`
				Size int64  `xml:"Size"`
			} `xml:"Contents"`
			Next string `xml:"NextContinuationToken"`
		}
		err = xml.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&page)
		resp.Body.Close()
		if err != nil {
			return nil, errors.New("resposta inesperada do S3 ao listar")
		}
		for _, c := range page.Contents {
			out = append(out, s3Object{Name: strings.TrimPrefix(c.Key, s.prefix), Size: c.Size})
		}
		if token = page.Next; token == "" {
			return out, nil
		}
	}
}
