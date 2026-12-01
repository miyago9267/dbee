package db

import (
	"context"
	"database/sql"
	"net/url"
	"strings"

	"github.com/miyago9267/dbee/internal/sqlparse"
)

func (s *session) Schema(ctx context.Context) (*Schema, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn == nil {
		return nil, errNoConn
	}
	sc := &Schema{Tables: map[string][]string{}}
	var err error
	if s.d == sqlparse.MySQL {
		err = s.mysqlSchema(ctx, sc)
	} else {
		err = s.pgSchema(ctx, sc)
	}
	if err != nil {
		return nil, s.finish(ctx, err)
	}
	return sc, nil
}

func (s *session) mysqlSchema(ctx context.Context, sc *Schema) error {
	if err := s.scan(ctx, "SHOW DATABASES", func(r *sql.Rows) error {
		var n string
		err := r.Scan(&n)
		sc.Databases = append(sc.Databases, n)
		return err
	}); err != nil {
		return err
	}
	var cur sql.NullString
	if err := s.conn.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&cur); err != nil {
		return err
	}
	if sc.Current = cur.String; sc.Current == "" {
		return nil
	}
	return s.scan(ctx, `SELECT table_name, column_name FROM information_schema.columns
		WHERE table_schema = DATABASE() ORDER BY table_name, ordinal_position`, func(r *sql.Rows) error {
		var t, c string
		err := r.Scan(&t, &c)
		sc.Tables[t] = append(sc.Tables[t], c)
		return err
	})
}

func (s *session) pgSchema(ctx context.Context, sc *Schema) error {
	if err := s.scan(ctx, "SELECT datname FROM pg_database WHERE NOT datistemplate ORDER BY datname", func(r *sql.Rows) error {
		var n string
		err := r.Scan(&n)
		sc.Databases = append(sc.Databases, n)
		return err
	}); err != nil {
		return err
	}
	if err := s.conn.QueryRowContext(ctx, "SELECT current_database()").Scan(&sc.Current); err != nil {
		return err
	}
	return s.scan(ctx, `SELECT table_schema, table_name, column_name FROM information_schema.columns
		WHERE table_schema NOT IN ('pg_catalog', 'information_schema')
		ORDER BY table_schema, table_name, ordinal_position`, func(r *sql.Rows) error {
		var sch, t, c string
		if err := r.Scan(&sch, &t, &c); err != nil {
			return err
		}
		if sch != "public" {
			t = sch + "." + t
		}
		sc.Tables[t] = append(sc.Tables[t], c)
		return nil
	})
}

func (s *session) scan(ctx context.Context, q string, each func(*sql.Rows) error) error {
	rows, err := s.conn.QueryContext(ctx, q)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := each(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (s *session) UseDatabase(ctx context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn == nil {
		return errNoConn
	}
	if s.d == sqlparse.MySQL {
		if _, err := s.conn.ExecContext(ctx, "USE "+quoteIdent(name)); err != nil {
			return s.finish(ctx, err)
		}
		s.curDB = name
		s.publish()
		return nil
	}
	oldDB, oldConn, oldURL := s.db, s.conn, s.c.URL
	s.c.URL = withDBName(oldURL, name)
	db, err := s.openDB(s.c.URL)
	if err == nil {
		s.db = db
		err = s.connect(ctx)
	}
	if err != nil {
		err = s.wrap(err)
		if db != nil {
			db.Close()
		}
		s.db, s.conn, s.c.URL = oldDB, oldConn, oldURL
		return err
	}
	s.publish()
	oldConn.Close()
	oldDB.Close()
	return nil
}

// withDBName 回傳把 raw 的資料庫名換成 name 的 PostgreSQL 連線字串。
func withDBName(raw, name string) string {
	if u, err := url.Parse(raw); err == nil && (u.Scheme == "postgres" || u.Scheme == "postgresql") {
		u.Path, u.RawPath = "/"+name, ""
		return u.String()
	}
	return raw + " dbname='" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(name) + "'"
}
