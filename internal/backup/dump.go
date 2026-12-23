// Inova Conecta Go
// Desenvolvido por Inova Web (criador do sistema).
// Instagram: @ddgrique
// Site: https://conectago.inovaweb.com.br

package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"inova-conecta-go/internal/instances"
	"inova-conecta-go/internal/secret"
)

// Manifest descreve o backup (lido antes de restaurar).
type Manifest struct {
	CreatedAt   time.Time `json:"createdAt"`
	Version     string    `json:"version"`     // versão do Inova Conecta Go
	StoreSchema int       `json:"storeSchema"` // versão das tabelas da whatsmeow
	Connections int       `json:"connections"`
	Paired      int       `json:"paired"` // com sessão salva: voltam sem QR
}

type tableInfo struct {
	Name    string   `json:"name"`
	Columns []string `json:"columns"`
}

// ErrSchema: o backup é de uma versão que não encaixa nesta.
var ErrSchema = errors.New("o backup é de outra versão do Inova Conecta Go: instale a mesma versão dele, restaure e depois atualize")

const storeVersionTable = "whatsmeow_version"

// SecretPrefix começa a chave, em ic_settings, de todo valor criptografado com
// a TOKEN_ENCRYPTION_KEY: a restauração os regrava com a chave do servidor novo.
const SecretPrefix = "secret_"

func withConn(ctx context.Context, db *sql.DB, fn func(*pgx.Conn) error) error {
	c, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	return c.Raw(func(driver any) error {
		std, ok := driver.(*stdlib.Conn)
		if !ok {
			return errors.New("driver do banco sem suporte a backup")
		}
		return fn(std.Conn())
	})
}

func rollback(conn *pgx.Conn) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, _ = conn.Exec(ctx, "ROLLBACK")
}

func ident(name string) string { return pgx.Identifier{name}.Sanitize() }

func idents(names []string) string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = ident(n)
	}
	return strings.Join(out, ", ")
}

// tables lista as tabelas do serviço, com as referenciadas antes das que apontam
// para elas (a ordem em que dá para inserir).
func tables(ctx context.Context, conn *pgx.Conn) ([]tableInfo, error) {
	rows, err := conn.Query(ctx, `SELECT c.relname, array_agg(a.attname::text ORDER BY a.attnum)
		FROM pg_class c JOIN pg_attribute a ON a.attrelid = c.oid
		WHERE c.relnamespace = current_schema()::regnamespace AND c.relkind = 'r'
		  AND (c.relname LIKE 'ic\_%' OR c.relname LIKE 'whatsmeow\_%')
		  AND a.attnum > 0 AND NOT a.attisdropped AND a.attgenerated = ''
		GROUP BY c.relname ORDER BY c.relname`)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (t tableInfo, err error) {
		err = r.Scan(&t.Name, &t.Columns)
		return
	})
	if err != nil {
		return nil, err
	}
	rows, err = conn.Query(ctx, `SELECT f.conrelid::regclass::text, f.confrelid::regclass::text FROM pg_constraint f
		WHERE f.contype = 'f' AND f.conrelid <> f.confrelid AND f.connamespace = current_schema()::regnamespace`)
	if err != nil {
		return nil, err
	}
	needs := map[string][]string{}
	var child, parent string
	if _, err := pgx.ForEachRow(rows, []any{&child, &parent}, func() error {
		needs[strings.Trim(child, `"`)] = append(needs[strings.Trim(child, `"`)], strings.Trim(parent, `"`))
		return nil
	}); err != nil {
		return nil, err
	}
	out, placed := make([]tableInfo, 0, len(list)), map[string]bool{}
	for len(list) > 0 {
		before := len(list)
		list = slices.DeleteFunc(list, func(t tableInfo) bool {
			for _, p := range needs[t.Name] {
				if !placed[p] {
					return false
				}
			}
			out, placed[t.Name] = append(out, t), true
			return true
		})
		if len(list) == before {
			return nil, errors.New("tabelas com dependência circular")
		}
	}
	return out, nil
}

func storeSchema(ctx context.Context, conn *pgx.Conn) (v int, err error) {
	err = conn.QueryRow(ctx, "SELECT version FROM "+storeVersionTable+" LIMIT 1").Scan(&v)
	return
}

// dump grava o banco em w, numa foto única (as conexões seguem funcionando).
func dump(ctx context.Context, db *sql.DB, w io.Writer, key, version string) (m Manifest, err error) {
	err = withConn(ctx, db, func(conn *pgx.Conn) error {
		if _, err := conn.Exec(ctx, "BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY"); err != nil {
			return err
		}
		defer rollback(conn)
		list, err := tables(ctx, conn)
		if err != nil {
			return err
		}
		m = Manifest{CreatedAt: time.Now().UTC().Truncate(time.Second), Version: version}
		if m.StoreSchema, err = storeSchema(ctx, conn); err != nil {
			return err
		}
		if err := conn.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE COALESCE(jid, '') <> '') FROM ic_instances`).Scan(&m.Connections, &m.Paired); err != nil {
			return err
		}
		out, err := newFileWriter(w, key)
		if err != nil {
			return err
		}
		if err := out.json(frameManifest, m); err != nil {
			return err
		}
		for _, t := range list {
			if t.Name == storeVersionTable {
				continue // vai no Manifest
			}
			if err := out.json(frameTable, t); err != nil {
				return err
			}
			tag, err := conn.PgConn().CopyTo(ctx, out, fmt.Sprintf("COPY %s (%s) TO STDOUT", ident(t.Name), idents(t.Columns)))
			if err != nil {
				return fmt.Errorf("copiar %s: %w", t.Name, err)
			}
			if err := out.json(frameRows, tag.RowsAffected()); err != nil {
				return err
			}
		}
		return out.Close()
	})
	return m, err
}

// readManifest lê só a descrição (confere a chave).
func readManifest(r io.Reader, key string) (m Manifest, err error) {
	f, err := newFileReader(r, key)
	if err != nil {
		return m, err
	}
	return m, f.json(frameManifest, &m)
}

// verify lê o arquivo inteiro: criptografia, compressão e linhas de cada tabela.
func verify(r io.Reader, key string) (m Manifest, err error) {
	f, err := newFileReader(r, key)
	if err != nil {
		return m, err
	}
	if err := f.json(frameManifest, &m); err != nil {
		return m, err
	}
	for {
		kind, _, err := f.next()
		if err != nil {
			return m, err
		}
		if kind == frameEnd {
			return m, f.end()
		}
		if kind != frameTable {
			return m, ErrCorrupt
		}
		rows := &rowsReader{f: f}
		var lines int64
		buf := make([]byte, 64<<10)
		for {
			n, err := rows.Read(buf)
			for _, b := range buf[:n] { // no texto do COPY, quebra de linha dentro do valor vem escapada
				if b == '\n' {
					lines++
				}
			}
			if err == io.EOF {
				break
			}
			if err != nil {
				return m, err
			}
		}
		if lines != rows.rows {
			return m, ErrCorrupt
		}
	}
}

// restore troca todo o conteúdo do banco pelo do backup, numa transação só: ou
// entra tudo, ou nada muda. As tabelas já precisam existir (Migrate e whatsmeow).
func restore(ctx context.Context, db *sql.DB, r io.Reader, key string, old, current *secret.Box) (m Manifest, err error) {
	err = withConn(ctx, db, func(conn *pgx.Conn) error {
		f, err := newFileReader(r, key)
		if err != nil {
			return err
		}
		if err := f.json(frameManifest, &m); err != nil {
			return err
		}
		if _, err := conn.Exec(ctx, "BEGIN"); err != nil {
			return err
		}
		defer rollback(conn) // depois do COMMIT não faz nada
		here, err := storeSchema(ctx, conn)
		if err != nil {
			return err
		}
		if here != m.StoreSchema {
			return fmt.Errorf("%w (backup: %s)", ErrSchema, m.Version)
		}
		list, err := tables(ctx, conn)
		if err != nil {
			return err
		}
		have, names := map[string]tableInfo{}, []string{}
		for _, t := range list {
			if t.Name != storeVersionTable {
				have[t.Name] = t
				names = append(names, t.Name)
			}
		}
		if _, err := conn.Exec(ctx, "TRUNCATE "+idents(names)); err != nil {
			return err
		}
		for {
			kind, data, err := f.next()
			if err != nil {
				return err
			}
			if kind == frameEnd {
				if err := f.end(); err != nil {
					return err
				}
				break
			}
			if err := restoreTable(ctx, conn, f, kind, data, have); err != nil {
				return err
			}
		}
		if err := fixSequences(ctx, conn, names); err != nil {
			return err
		}
		if err := reseal(ctx, conn, old, current); err != nil {
			return err
		}
		// O servidor de origem pode ter sido pausado para a mudança: aqui, volta.
		if _, err := conn.Exec(ctx, `DELETE FROM ic_settings WHERE key = $1`, instances.PausedKey); err != nil {
			return err
		}
		// Avisos que esperavam lá não saem de novo por aqui.
		if _, err := conn.Exec(ctx, `TRUNCATE ic_alert_queue, ic_alert_state`); err != nil {
			return err
		}
		_, err = conn.Exec(ctx, "COMMIT")
		return err
	})
	return m, err
}

func restoreTable(ctx context.Context, conn *pgx.Conn, f *fileReader, kind byte, data []byte, have map[string]tableInfo) error {
	var t tableInfo
	if err := unmarshalTable(kind, data, &t); err != nil {
		return err
	}
	dst, ok := have[t.Name]
	if !ok {
		return fmt.Errorf("%w (tabela %s)", ErrSchema, t.Name)
	}
	for _, c := range t.Columns {
		if !slices.Contains(dst.Columns, c) {
			return fmt.Errorf("%w (coluna %s.%s)", ErrSchema, t.Name, c)
		}
	}
	rows := &rowsReader{f: f}
	tag, err := conn.PgConn().CopyFrom(ctx, rows, fmt.Sprintf("COPY %s (%s) FROM STDIN", ident(t.Name), idents(t.Columns)))
	if err != nil {
		return fmt.Errorf("restaurar %s: %w", t.Name, err)
	}
	if !rows.done || tag.RowsAffected() != rows.rows {
		return ErrCorrupt
	}
	return nil
}

// fixSequences deixa os contadores (BIGSERIAL) depois do maior id restaurado.
func fixSequences(ctx context.Context, conn *pgx.Conn, names []string) error {
	rows, err := conn.Query(ctx, `SELECT c.relname, a.attname, pg_get_serial_sequence(quote_ident(c.relname), a.attname)
		FROM pg_class c JOIN pg_attribute a ON a.attrelid = c.oid
		WHERE c.relnamespace = current_schema()::regnamespace AND c.relname = ANY($1) AND a.attnum > 0 AND NOT a.attisdropped
		  AND pg_get_serial_sequence(quote_ident(c.relname), a.attname) IS NOT NULL`, names)
	if err != nil {
		return err
	}
	type seq struct{ table, column, name string }
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (s seq, err error) {
		err = r.Scan(&s.table, &s.column, &s.name)
		return
	})
	if err != nil {
		return err
	}
	for _, s := range list {
		if _, err := conn.Exec(ctx, fmt.Sprintf("SELECT setval($1::regclass, COALESCE((SELECT max(%s) FROM %s), 0) + 1, false)", ident(s.column), ident(s.table)), s.name); err != nil {
			return err
		}
	}
	return nil
}

// reseal regrava, com a chave deste servidor, tudo o que veio criptografado com
// a do servidor de origem. Valor que não abre fica como está (a chave da conexão
// é regravada sozinha no primeiro uso).
func reseal(ctx context.Context, conn *pgx.Conn, old, current *secret.Box) error {
	for _, q := range []struct{ read, write string }{
		{`SELECT id, token_enc FROM ic_instances WHERE token_enc <> ''`, `UPDATE ic_instances SET token_enc = $2 WHERE id = $1`},
		{`SELECT id, proxy_pass_enc FROM ic_instances WHERE proxy_pass_enc <> ''`, `UPDATE ic_instances SET proxy_pass_enc = $2 WHERE id = $1`},
		{`SELECT key, value FROM ic_settings WHERE starts_with(key, '` + SecretPrefix + `')`, `UPDATE ic_settings SET value = $2 WHERE key = $1`},
	} {
		rows, err := conn.Query(ctx, q.read)
		if err != nil {
			return err
		}
		sealed := map[string]string{}
		var id, value string
		if _, err := pgx.ForEachRow(rows, []any{&id, &value}, func() error { sealed[id] = value; return nil }); err != nil {
			return err
		}
		for id, value := range sealed {
			plain, err := old.Open(value)
			if err != nil {
				continue
			}
			again, err := current.Seal(plain)
			if err != nil {
				return err
			}
			if _, err := conn.Exec(ctx, q.write, id, again); err != nil {
				return err
			}
		}
	}
	return nil
}
