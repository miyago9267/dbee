package db

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/miyago9267/dbee/internal/config"
	"github.com/miyago9267/dbee/internal/sqlparse"
)

func str(s string) *string { return &s }

func TestConvert(t *testing.T) {
	ts := time.Date(2026, 11, 30, 9, 8, 7, 123456789, time.UTC)
	tests := []struct {
		name string
		in   any
		want *string
	}{
		{"nil is NULL", nil, nil},
		{"utf8 bytes", []byte("中文 ok"), str("中文 ok")},
		{"empty bytes", []byte{}, str("")},
		{"binary bytes", []byte{0xff, 0x00, 0xab}, str("0xff00ab")},
		{"invalid utf8", []byte("a\xc3"), str("0x61c3")},
		{"time", ts, str("2026-11-30 09:08:07")},
		{"string", "x", str("x")},
		{"int", int64(-5), str("-5")},
		{"float", 1.5, str("1.5")},
		{"bool", true, str("true")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := convert(tt.in)
			if (got == nil) != (tt.want == nil) || got != nil && *got != *tt.want {
				t.Errorf("convert(%v) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestSanitize(t *testing.T) {
	tests := []struct {
		name string
		c    config.Connection
		msg  string
		want string
	}{
		{
			"mysql full dsn",
			config.Connection{Type: "mysql", URL: "root:S3cr3t@tcp(db.example:3306)/app?parseTime=true"},
			"dial failed for root:S3cr3t@tcp(db.example:3306)/app?parseTime=true",
			"dial failed for ***",
		},
		{
			"mysql password alone",
			config.Connection{Type: "mysql", URL: "root:S3cr3t@tcp(db.example:3306)/app"},
			"access denied (using password: S3cr3t) S3cr3t",
			"access denied (using password: ***) ***",
		},
		{
			"postgres encoded password",
			config.Connection{Type: "postgres", URL: "postgres://u:p%40ss%2Fw%3Ard@h:5432/d"},
			"raw p@ss/w:rd, query p%40ss%2Fw%3Ard, url postgres://u:p%40ss%2Fw%3Ard@h:5432/d",
			"raw ***, query ***, url ***",
		},
		{
			"postgres query-escaped plus",
			config.Connection{Type: "postgres", URL: "postgres://u:a%20b@h/d"},
			"pw a b / a+b / a%20b",
			"pw *** / *** / ***",
		},
		{
			"postgres keyword dsn",
			config.Connection{Type: "postgres", URL: "host=h user=u password=hunter2 dbname=d"},
			"bad: host=h user=u password=hunter2 dbname=d; hunter2",
			"bad: ***; ***",
		},
		{
			"no password keeps message",
			config.Connection{Type: "postgres", URL: "postgres://u@h/d"},
			"plain message",
			"plain message",
		},
		{
			"empty connection",
			config.Connection{},
			"plain message",
			"plain message",
		},
		{
			"postgres unparsable url hides pgx message",
			config.Connection{Type: "postgres", URL: "postgres://tester:Fk@Pw:1x@127.0.0.1:1/testdb"},
			"cannot parse `postgres://tester:xxxxx@Pw:xxxxxx@127.0.0.1:1/testdb`: invalid port",
			badPostgresURL,
		},
		{
			"unparsable url still replaced whole",
			config.Connection{Type: "mysql", URL: "not a dsn"},
			"error near not a dsn",
			"error near ***",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Sanitize(tt.msg, tt.c); got != tt.want {
				t.Errorf("Sanitize = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestOpenErrors(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := Open(ctx, config.Connection{Type: "mongo", URL: "x"}); err == nil {
		t.Error("unsupported type should fail")
	}
	// 連到關閉的 port：錯誤訊息不可含 url 與密碼
	for _, c := range []config.Connection{
		{Type: "mysql", URL: "root:Sup3rSecret@tcp(127.0.0.1:1)/app"},
		{Type: "postgres", URL: "postgres://root:Sup3rSecret@127.0.0.1:1/app?sslmode=disable"},
		{Type: "mysql", URL: "garbage Sup3rSecret"},
	} {
		_, err := Open(ctx, c)
		if err == nil {
			t.Fatalf("%s: expected failure", c.Type)
		}
		if strings.Contains(err.Error(), "Sup3rSecret") || strings.Contains(err.Error(), c.URL) {
			t.Errorf("%s: error leaks secret: %v", c.Type, err)
		}
	}
}

func TestWithDBName(t *testing.T) {
	tests := []struct{ raw, name, want string }{
		{"postgres://u:p%40@h:5432/a?sslmode=disable", "b", "postgres://u:p%40@h:5432/b?sslmode=disable"},
		{"postgresql://u@h", "my db", "postgresql://u@h/my%20db"},
		{"host=h user=u", "it's", `host=h user=u dbname='it\'s'`},
	}
	for _, tt := range tests {
		if got := withDBName(tt.raw, tt.name); got != tt.want {
			t.Errorf("withDBName(%q, %q) = %q, want %q", tt.raw, tt.name, got, tt.want)
		}
	}
	if got := quoteIdent("a`b"); got != "`a``b`" {
		t.Errorf("quoteIdent = %q", got)
	}
}

func TestNilConnReturnsErrorNotPanic(t *testing.T) {
	for _, d := range []sqlparse.Dialect{sqlparse.MySQL, sqlparse.Postgres} {
		s := &session{d: d}
		if _, err := s.Schema(context.Background()); err == nil {
			t.Errorf("%v Schema 在 conn 為 nil 時應回傳錯誤", d)
		}
		if err := s.UseDatabase(context.Background(), "x"); err == nil {
			t.Errorf("%v UseDatabase 在 conn 為 nil 時應回傳錯誤", d)
		}
	}
}
