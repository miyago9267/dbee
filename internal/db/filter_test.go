package db

import (
	"errors"
	"strings"
	"testing"

	"github.com/miyago9267/dbee/internal/sqlparse"
)

var dialects = []struct {
	name string
	d    sqlparse.Dialect
}{{"mysql", sqlparse.MySQL}, {"postgres", sqlparse.Postgres}}

func sp(s string) *string { return &s }

func TestQuoteIdentAndLiteral(t *testing.T) {
	if got := QuoteIdent(sqlparse.MySQL, "a`b"); got != "`a``b`" {
		t.Errorf("mysql ident %q", got)
	}
	if got := QuoteIdent(sqlparse.Postgres, `a"b`); got != `"a""b"` {
		t.Errorf("pg ident %q", got)
	}
	if got := QuoteLiteral(sqlparse.MySQL, `a'b\c`); got != `'a''b\\c'` {
		t.Errorf("mysql literal %q", got)
	}
	cases := map[string]string{`a'b`: `'a''b'`, `a\b`: `E'a\\b'`, `a'\b`: `E'a''\\b'`, `a\`: `E'a\\'`}
	for in, want := range cases {
		if got := QuoteLiteral(sqlparse.Postgres, in); got != want {
			t.Errorf("pg literal %q = %q, want %q", in, got, want)
		}
	}
}

func TestEqualCond(t *testing.T) {
	c, err := EqualCond(sqlparse.Postgres, "col", sp(`a\b`))
	if err != nil || c != `"col" = E'a\\b'` {
		t.Errorf("%q %v", c, err)
	}
	if !strings.Contains(c, " E'") {
		t.Error("E 前面要是非識別字字元")
	}
	if c, _ := EqualCond(sqlparse.MySQL, "n", nil); c != "`n` IS NULL" {
		t.Errorf("%q", c)
	}
	if _, err := EqualCond(sqlparse.MySQL, "n", sp("a\x00b")); err == nil {
		t.Error("NUL 要拒絕")
	}
	// 值以反斜線結尾：兩種詞法都不能誤拒整句
	for _, dl := range dialects {
		cond, _ := EqualCond(dl.d, "c", sp(`a\`))
		if _, err := PageSQL(dl.d, "t", cond, nil, nil, 1, 1000); err != nil {
			t.Errorf("%s 值以 \\ 結尾被誤拒：%v", dl.name, err)
		}
	}
}

func TestAndCond(t *testing.T) {
	for old, want := range map[string]string{
		"a=1":         "a=1 AND n=2",
		"a=1 or b=2":  "(a=1 or b=2) AND n=2",
		"a=1 || b=2":  "(a=1 || b=2) AND n=2",
		"a xor b":     "(a xor b) AND n=2",
		"color = 'x'": "color = 'x' AND n=2",
		"":            "n=2",
	} {
		if got, err := AndCond(old, "n=2"); err != nil || got != want {
			t.Errorf("AndCond(%q) = %q, %v; want %q", old, got, err, want)
		}
	}
	for _, old := range []string{"a=1 -- x", "a=1 # x", "a=1 /* x"} {
		if _, err := AndCond(old, "n=2"); err == nil {
			t.Errorf("%q 含註解記號，應拒絕合併", old)
		}
	}
}

func TestPageSQLShape(t *testing.T) {
	for _, dl := range dialects {
		q, err := PageSQL(dl.d, "t", "a = 1", []string{"id", "b"}, &Sort{Col: "name", Desc: true}, 3, 1000)
		if err != nil {
			t.Fatal(dl.name, err)
		}
		qi := func(s string) string { return QuoteIdent(dl.d, s) }
		want := "SELECT * FROM " + qi("t") + " WHERE (\na = 1\n) ORDER BY " + qi("name") + " DESC, " + qi("id") + ", " + qi("b") + " LIMIT 1001 OFFSET 2000"
		if q != want {
			t.Errorf("%s:\n got %q\nwant %q", dl.name, q, want)
		}
		// 排序欄是主鍵時不重複
		q, _ = PageSQL(dl.d, "t", "", []string{"id"}, &Sort{Col: "id"}, 1, 1000)
		if strings.Count(q, qi("id")) != 1 || strings.Contains(q, "WHERE") {
			t.Errorf("%s: %q", dl.name, q)
		}
		// 沒有主鍵也沒有排序：不加 ORDER BY
		if q, _ = PageSQL(dl.d, "t", "", nil, nil, 1, 1000); strings.Contains(q, "ORDER BY") {
			t.Errorf("%s: %q", dl.name, q)
		}
	}
}

func TestPageSQLRejectsUnsafeConditions(t *testing.T) {
	dr := "DR" + "OP"
	bad := map[string]string{
		"semicolon":        "1=1; " + dr + " TABLE t",
		"newline comment":  "1=1 --\n; DELETE FROM t",
		"unclosed block":   "1=1 /* x",
		"exec comment":     "1=1 /*! ' */ ) ; " + dr + " TABLE other; SELECT 1 AS id WHERE (true -- '",
		"into outfile":     "1) INTO OUTFILE '/tmp/x' (",
		"for update":       "1=1 FOR UPDATE",
		"unbalanced open":  "(1=1",
		"unbalanced close": "1=1)",
		"dml cte":          "id IN (WITH d AS (DELETE FROM t RETURNING id) SELECT id FROM d)",
		"cr comment":       "1=1 -- x\r) ; " + dr + " TABLE t; --",
		"nul":              "1=1\x00",
	}
	for name, cond := range bad {
		for _, dl := range dialects {
			if q, err := PageSQL(dl.d, "t", cond, []string{"id"}, nil, 1, 1000); err == nil {
				t.Errorf("%s/%s 應拒絕，卻組出 %q", dl.name, name, q)
			}
			if q, err := countSQL(dl.d, "t", cond); err == nil {
				t.Errorf("%s/%s COUNT 應拒絕，卻組出 %q", dl.name, name, q)
			}
		}
	}
	for _, c := range []string{"/*! x */", "/*+ x */", "/* /* a */ */"} {
		if _, err := PageSQL(sqlparse.Postgres, "t", "1=1 "+c, nil, nil, 1, 10); !errors.Is(err, ErrCondComment) {
			t.Errorf("%q 應回 ErrCondComment：%v", c, err)
		}
	}
}

func TestPageSQLAcceptsSafeConditions(t *testing.T) {
	for _, cond := range []string{
		"name = 'a;b'", "name = 'x -- y'", "`a;b` = 1", "created_at >= '2026-11-01' AND stars IN (1,2,3)",
		"note LIKE '%#%'", "1=1 -- x", "1=1 # x", "a\r\n= 1",
	} {
		for _, dl := range dialects {
			if dl.d == sqlparse.Postgres && strings.Contains(cond, "`") {
				continue
			}
			q, err := PageSQL(dl.d, "t", cond, []string{"id"}, nil, 1, 1000)
			if err != nil {
				t.Errorf("%s: %q 不該被拒：%v", dl.name, cond, err)
				continue
			}
			if !strings.Contains(q, "\n) ORDER BY") || !strings.HasSuffix(q, "LIMIT 1001 OFFSET 0") || strings.Contains(q, "\r") {
				t.Errorf("%s: %q", dl.name, q)
			}
		}
	}
}
