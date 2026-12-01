package sqlparse

import (
	"fmt"
	"reflect"
	"testing"
)

func texts(text string, d Dialect) []string {
	var out []string
	for _, s := range Split(text, d) {
		out = append(out, text[s.Start:s.End])
	}
	return out
}

func TestSplit(t *testing.T) {
	tests := []struct {
		name string
		text string
		d    Dialect
		want []string
	}{
		{"empty", "", MySQL, nil},
		{"whitespace only", " \n\t ", MySQL, nil},
		{"lone semicolons", ";;  ;", MySQL, nil},
		{"single no semicolon", "SELECT 1", MySQL, []string{"SELECT 1"}},
		{"trim and keep semicolon", "  SELECT 1 ;  \n", MySQL, []string{"SELECT 1 ;"}},
		{"two statements", "SELECT 1; SELECT 2", MySQL, []string{"SELECT 1;", "SELECT 2"}},
		{"adjacent", "SELECT 1;SELECT 2;", MySQL, []string{"SELECT 1;", "SELECT 2;"}},
		{"empty statements skipped", "SELECT 1;;\n;SELECT 2;", MySQL, []string{"SELECT 1;", "SELECT 2;"}},
		{"single quote semicolon", "SELECT 'a;b'; SELECT 2", MySQL, []string{"SELECT 'a;b';", "SELECT 2"}},
		{"double quote semicolon", `SELECT "a;b"; SELECT 2`, MySQL, []string{`SELECT "a;b";`, "SELECT 2"}},
		{"backtick semicolon", "SELECT `a;b` FROM t; SELECT 2", MySQL, []string{"SELECT `a;b` FROM t;", "SELECT 2"}},
		{"doubled quote escape", "SELECT 'it''s;'; SELECT 2", MySQL, []string{"SELECT 'it''s;';", "SELECT 2"}},
		{"backslash escape mysql", `SELECT 'it\'s;'; SELECT 2`, MySQL, []string{`SELECT 'it\'s;';`, "SELECT 2"}},
		{"backslash plain string postgres", `SELECT 'a\'; SELECT 2`, Postgres, []string{`SELECT 'a\';`, "SELECT 2"}},
		{"backslash E string postgres", `SELECT E'it\'s;'; SELECT 2`, Postgres, []string{`SELECT E'it\'s;';`, "SELECT 2"}},
		{"dash comment semicolon", "SELECT 1 -- a;b\n; SELECT 2", MySQL, []string{"SELECT 1 -- a;b\n;", "SELECT 2"}},
		{"hash comment mysql", "SELECT 1 # a;b\n; SELECT 2", MySQL, []string{"SELECT 1 # a;b\n;", "SELECT 2"}},
		{"hash not comment postgres", "SELECT 1 # 2; SELECT 3", Postgres, []string{"SELECT 1 # 2;", "SELECT 3"}},
		{"mysql dash without space is not comment", "SELECT 1--1; SELECT 2", MySQL, []string{"SELECT 1--1;", "SELECT 2"}},
		{"postgres dash without space is comment", "SELECT 1--1; SELECT 2\n;", Postgres, []string{"SELECT 1--1; SELECT 2\n;"}},
		{"block comment semicolon", "SELECT /* ; */ 1; SELECT 2", MySQL, []string{"SELECT /* ; */ 1;", "SELECT 2"}},
		{"nested block comment postgres", "SELECT /* a /* ; */ ; */ 1; SELECT 2", Postgres, []string{"SELECT /* a /* ; */ ; */ 1;", "SELECT 2"}},
		{"leading and trailing comments excluded", "-- hi\nSELECT 1; -- bye\n/* x */", MySQL, []string{"SELECT 1;"}},
		{"comment only", "-- nothing\n/* none */", MySQL, nil},
		{"dollar quote", "DO $$ BEGIN x; END $$; SELECT 2", Postgres, []string{"DO $$ BEGIN x; END $$;", "SELECT 2"}},
		{"dollar tag", "SELECT $f$ a; $$ b; $f$; SELECT 2", Postgres, []string{"SELECT $f$ a; $$ b; $f$;", "SELECT 2"}},
		{"dollar param not quote", "SELECT $1; SELECT $2", Postgres, []string{"SELECT $1;", "SELECT $2"}},
		{"dollar ident char before", "SELECT a$$b; SELECT 2", Postgres, []string{"SELECT a$$b;", "SELECT 2"}},
		{"dollar not special in mysql", "SELECT $$; SELECT 2", MySQL, []string{"SELECT $$;", "SELECT 2"}},
		{"unterminated string", "SELECT 'a; b", MySQL, []string{"SELECT 'a; b"}},
		{"unterminated block comment", "SELECT 1; /* a; b", MySQL, []string{"SELECT 1;"}},
		{"unterminated dollar", "DO $$ a; b", Postgres, []string{"DO $$ a; b"}},
		{"multibyte", "SELECT '中;文'; SELECT 2", MySQL, []string{"SELECT '中;文';", "SELECT 2"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := texts(tt.text, tt.d); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Split(%q) = %q, want %q", tt.text, got, tt.want)
			}
		})
	}
}

func TestSplitByteOffsets(t *testing.T) {
	got := Split("中; SELECT 1", MySQL)
	want := []Span{{0, 4}, {5, 13}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestStatementAt(t *testing.T) {
	const text = "SELECT 1;\n\n  SELECT 2  ;   SELECT 3 \n\n"
	// [0,9) "SELECT 1;"  [13,24) "SELECT 2  ;"  [27,35) "SELECT 3"
	tests := []struct {
		name   string
		text   string
		offset int
		want   string // 空字串表示 ok=false
	}{
		{"inside statement", text, 3, "SELECT 1;"},
		{"cursor at statement start", text, 0, "SELECT 1;"},
		{"cursor right after semicolon returns that statement", text, 9, "SELECT 1;"},
		{"blank line equidistant from both statements picks previous", text, 10, "SELECT 1;"},
		{"blank line before next statement goes to next statement", text, 11, "SELECT 2  ;"},
		{"gap on same line as previous end returns previous statement", text, 26, "SELECT 2  ;"},
		{"cursor right after semicolon of second statement returns it", text, 24, "SELECT 2  ;"},
		{"cursor at start of third statement returns it", text, 27, "SELECT 3"},
		{"cursor inside whitespace before semicolon is inside the statement", text, 22, "SELECT 2  ;"},
		{"last statement without semicolon end", text, 36, "SELECT 3"},
		{"only previous statement and no next picks previous", text, len(text), "SELECT 3"},
		{"blank line after last statement picks previous", text, 37, "SELECT 3"},
		{"same line after last statement without semicolon returns it", "SELECT 1;   ", 11, "SELECT 1;"},
		{"no statements", "  -- hi\n", 3, ""},
		{"empty text", "", 0, ""},
		{"negative offset clamps", "SELECT 1", -5, "SELECT 1"},
		{"beyond end clamps", "SELECT 1", 99, "SELECT 1"},
		{"inside quoted semicolon", "SELECT 'a;b'; SELECT 2", 10, "SELECT 'a;b';"},
		{"trailing comment same line returns previous", "SELECT 1; -- note\nSELECT 2", 14, "SELECT 1;"},
		{"comment line equidistant picks previous", "SELECT 1;\n-- note\nSELECT 2", 12, "SELECT 1;"},
		{"enter after statement then blank line picks that statement", "SELECT 1;\n", 10, "SELECT 1;"},
		{"closer to next statement line picks next", "SELECT 1;\n\n\nSELECT 2", 11, "SELECT 2"},
		{"closer to previous statement line picks previous", "SELECT 1;\n\n\n\nSELECT 2", 11, "SELECT 1;"},
		{"before first statement picks next", "\n\nSELECT 2", 0, "SELECT 2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, ok := StatementAt(tt.text, tt.offset, MySQL)
			got := ""
			if ok {
				got = tt.text[s.Start:s.End]
			}
			if got != tt.want || ok != (tt.want != "") {
				t.Errorf("StatementAt(%d) = %q ok=%v, want %q", tt.offset, got, ok, tt.want)
			}
		})
	}
}

func TestIsReadOnly(t *testing.T) {
	tests := []struct {
		sql  string
		want bool
	}{
		{"SELECT 1", true},
		{"select * from t;", true},
		{"  \n-- c\n/* c */ SELECT 1", true},
		{"(SELECT 1) UNION (SELECT 2)", true},
		{"((SELECT 1))", true},
		{"SHOW TABLES", true},
		{"SHOW CREATE TABLE t", true},
		{"DESCRIBE t", true},
		{"DESC t", true},
		{"EXPLAIN SELECT 1", true},
		{"USE mydb", true},
		{"WITH a AS (SELECT 1) SELECT * FROM a", true},
		{"WITH RECURSIVE a(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM a WHERE n<3) SELECT * FROM a", true},
		{"WITH a AS (SELECT 1), b AS (SELECT 2) SELECT * FROM a, b", true},
		{"SELECT 'DROP TABLE t'", true},
		{"SELECT \"delete\" FROM `update`", true},
		{"SELECT update_time, created FROM t -- DROP", true},
		{"SELECT 1 /* DELETE */", true},
		{"SELECT $$ drop $$", false}, // MySQL 詞法下 $$ 後的 drop 是關鍵字
		{"SELECT 1 FROM t WHERE a = 'x' # note", true},
		{"SELECT * FROM t FOR SHARE", false},
		{"SELECT * FROM t FOR UPDATE", false},
		{"SELECT * FROM t FOR NO KEY UPDATE", false},
		{"SELECT * FROM t FOR KEY SHARE", false},
		{"SELECT * FROM t LOCK IN SHARE MODE", false},
		{"SELECT * INTO OUTFILE '/tmp/x' FROM t", false},
		{"SELECT a INTO x FROM t", false},
		{"EXPLAIN ANALYZE SELECT 1", false},
		{"EXPLAIN (ANALYZE) SELECT 1", false},
		{"explain analyse select 1", false},
		{"WITH a AS (SELECT 1) DELETE FROM t", false},
		{"WITH a AS (DELETE FROM t RETURNING 1) SELECT * FROM a", false},
		{"WITH a AS (SELECT 1) INSERT INTO t SELECT * FROM a", false},
		{"WITH a AS (SELECT 1) UPDATE t SET x=1", false},
		{"WITH a AS (SELECT 1)", false},
		{"INSERT INTO t VALUES (1)", false},
		{"UPDATE t SET a=1", false},
		{"DELETE FROM t", false},
		{"MERGE INTO t USING s ON 1=1", false},
		{"TRUNCATE t", false},
		{"DROP TABLE t", false},
		{"ALTER TABLE t ADD c INT", false},
		{"CREATE TABLE t (a int)", false},
		{"GRANT ALL ON *.* TO x", false},
		{"REVOKE ALL ON *.* FROM x", false},
		{"REPLACE INTO t VALUES (1)", false},
		{"CALL p()", false},
		{"DO SLEEP(1)", false},
		{"LOAD DATA INFILE 'x' INTO TABLE t", false},
		{"HANDLER t OPEN", false},
		{"LOCK TABLES t WRITE", false},
		{"SET @a = 1", false},
		{"SELECT 1; DROP TABLE t", false},
		{"SELECT 1; SELECT 2", false},
		{"SELECT /*! DROP TABLE t */ 1", false},
		{"SELECT /*!50000 DELETE FROM t */ 1", false},
		{"SELECT /*+ INSERT */ 1", false},
		{"SELECT /*+ NO_INDEX(t) */ 1", true},
		{"/*! DROP TABLE t */", false},
		{"SELECT '", false},
		{"SELECT 1 /* open", false},
		{"SELECT (1", false},
		{"SELECT 1)", false},
		{"", false},
		{"   ", false},
		{"-- only comment", false},
		{";", false},
		{"VACUUM", false},
		{"BEGIN", false},
		{"COMMIT", false},
		{"ANALYZE t", false},
		{"SELECT 1 # x'\n FOR UPDATE", false},
		{"WITH a AS (SELECT 1 # 2), d AS (DELETE FROM t RETURNING 1) SELECT * FROM d", false},
		{"SELECT 'a\\' ; DROP TABLE t; --'", false},
	}
	for _, tt := range tests {
		t.Run(tt.sql, func(t *testing.T) {
			if got := IsReadOnly(tt.sql); got != tt.want {
				t.Errorf("IsReadOnly(%q) = %v, want %v", tt.sql, got, tt.want)
			}
		})
	}
}

func TestFirstKeywordAndReturnsRows(t *testing.T) {
	tests := []struct {
		sql   string
		first string
		rows  bool
	}{
		{"SELECT 1", "SELECT", true},
		{"  -- c\n (select 1)", "SELECT", true},
		{"show tables", "SHOW", true},
		{"VALUES (1)", "VALUES", true},
		{"TABLE t", "TABLE", true},
		{"WITH a AS (SELECT 1) SELECT 1", "WITH", true},
		{"INSERT INTO t VALUES (1) RETURNING id", "INSERT", true},
		{"INSERT INTO t VALUES (1)", "INSERT", false},
		{"UPDATE t SET a = 'RETURNING'", "UPDATE", false},
		{"USE x", "USE", false},
		{"", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.sql, func(t *testing.T) {
			if got := FirstKeyword(tt.sql, Postgres); got != tt.first {
				t.Errorf("FirstKeyword = %q, want %q", got, tt.first)
			}
			if got := ReturnsRows(tt.sql, Postgres); got != tt.rows {
				t.Errorf("ReturnsRows = %v, want %v", got, tt.rows)
			}
		})
	}
}

func TestCursorable(t *testing.T) {
	tests := []struct {
		sql  string
		want bool
	}{
		{"SELECT 1", true},
		{"select * from t;", true},
		{"(SELECT 1) UNION (SELECT 2)", true},
		{"VALUES (1), (2)", true},
		{"TABLE t", true},
		{"-- c\nWITH a AS (SELECT 1) SELECT * FROM a", true},
		{"SELECT 'INTO', \"update\" FROM t", true},
		{"SELECT * FROM t FOR UPDATE", true},
		{"WITH a AS (DELETE FROM t RETURNING *) SELECT * FROM a", false},
		{"WITH a AS (SELECT 1) INSERT INTO t SELECT * FROM a RETURNING *", false},
		{"INSERT INTO t VALUES (1) RETURNING id", false},
		{"SELECT * INTO n FROM t", false},
		{"EXPLAIN SELECT 1", false},
		{"SHOW search_path", false},
		{"SELECT 1; SELECT 2", false},
		{"SELECT 'oops", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := Cursorable(tt.sql, Postgres); got != tt.want {
			t.Errorf("Cursorable(%q) = %v, want %v", tt.sql, got, tt.want)
		}
	}
}

func TestIsReadOnlyCommentLexing(t *testing.T) {
	wrap := func(cond string) string { return "SELECT * FROM t WHERE (\n" + cond + "\n) ORDER BY id LIMIT 1" }
	bad := []struct{ name, stmt string }{
		{"exec comment hides quote", wrap("1=1 /*! ' */ ) ; %[1]s TABLE other; SELECT 1 AS id WHERE (true -- '")},
		{"pg nested comment hides quote", wrap("1=1 /* a /* ' */ b */ ) ; %[1]s TABLE other; SELECT 1 AS id WHERE (true -- '")},
		{"pg cr ends line comment", wrap("1=1 -- x\r) ; %[1]s TABLE t; --")},
		{"mysql cr counterexample", "SELECT 1 -- \r' \n INTO OUTFILE '/tmp/x' -- '"},
	}
	for _, c := range bad {
		stmt := fmt.Sprintf(c.stmt, "DROP")
		if IsReadOnly(stmt) {
			t.Errorf("%s: 應判為非唯讀：%q", c.name, stmt)
		}
	}
	if !IsReadOnly(wrap("name = 'a;b' -- x")) {
		t.Error("行註解在換行結束，後面的 ORDER BY 與 LIMIT 仍在，應為唯讀")
	}
}

func TestPgLineCommentEndsAtCR(t *testing.T) {
	toks, ok := words("SELECT 1 -- a\rFROM t", pgProfile)
	if !ok || len(toks) != 4 || toks[2] != "FROM" {
		t.Errorf("PG 的 \\r 應結束行註解：%v %v", toks, ok)
	}
	toks, _ = words("SELECT 1 -- a\rFROM t", mysqlProfile)
	if len(toks) != 2 {
		t.Errorf("MySQL 只在 \\n 結束行註解：%v", toks)
	}
	toks, _ = words("SELECT /*! 1 */ 2", pgProfile)
	if len(toks) != 2 {
		t.Errorf("PG 的 /*! 是一般註解：%v", toks)
	}
}
