package db

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/miyago9267/dbee/internal/config"
	"github.com/miyago9267/dbee/internal/sqlparse"
)

// structDB 建一個乾淨的資料庫並切過去，避免各測試的表名互撞。
func structDB(t *testing.T, s Session) {
	t.Helper()
	name := uniq("st", t)
	must(t, s, "CREATE DATABASE "+name)
	if err := s.UseDatabase(context.Background(), name); err != nil {
		t.Fatal(err)
	}
}

func structOf(t *testing.T, s Session, table string) *TableStructure {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	st, err := s.Structure(ctx, table)
	if err != nil {
		t.Fatalf("Structure(%q): %v", table, err)
	}
	return st
}

func colByName(t *testing.T, st *TableStructure, name string) ColumnInfo {
	t.Helper()
	for _, c := range st.Columns {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no column %q in %+v", name, st.Columns)
	return ColumnInfo{}
}

func idxByName(t *testing.T, st *TableStructure, name string) IndexInfo {
	t.Helper()
	for _, i := range st.Indexes {
		if i.Name == name {
			return i
		}
	}
	t.Fatalf("no index %q in %+v", name, st.Indexes)
	return IndexInfo{}
}

func ptr(s string) *string { return &s }

// createStructTables 建 parent（複合主鍵）與 child（複合主鍵、唯一索引、複合索引、複合外鍵、預設值、註解）。
func createStructTables(t *testing.T, e engine, s Session) {
	t.Helper()
	must(t, s, "CREATE TABLE parent (id INT NOT NULL, ver INT NOT NULL, PRIMARY KEY (id, ver))")
	must(t, s, "CREATE INDEX idx_parent_id_ver ON parent (id, ver)") // go-mysql-server 要求被參照欄位有明確索引
	cm := func(c string) string {
		if e.name == "mysql" {
			return " COMMENT '" + c + "'"
		}
		return ""
	}
	must(t, s, `CREATE TABLE child (
		a INT NOT NULL, b INT NOT NULL, pid INT, pver INT,
		email VARCHAR(50) DEFAULT 'x@y',
		note VARCHAR(20) DEFAULT 'NULL'`+cm("備註欄")+`,
		nothing VARCHAR(20) DEFAULT NULL,
		PRIMARY KEY (a, b),
		CONSTRAINT fk_child_parent FOREIGN KEY (pid, pver) REFERENCES parent (id, ver) ON DELETE CASCADE ON UPDATE RESTRICT)`)
	must(t, s, "CREATE UNIQUE INDEX uq_child_email ON child (email)")
	must(t, s, "CREATE INDEX idx_child_pid_a ON child (pid, a)")
	if e.name == "postgres" {
		must(t, s, "COMMENT ON COLUMN child.note IS '備註欄'")
	}
}

func TestIntegrationStructureThreeSections(t *testing.T) {
	forEachEngine(t, func(t *testing.T, e engine, s Session) {
		structDB(t, s)
		createStructTables(t, e, s)
		st := structOf(t, s, "child")

		if got := len(st.Columns); got != 7 {
			t.Fatalf("columns = %d, want 7: %+v", got, st.Columns)
		}
		for i, n := range []string{"a", "b", "pid", "pver", "email", "note", "nothing"} {
			if st.Columns[i].Name != n {
				t.Errorf("column[%d] = %s, want %s", i, st.Columns[i].Name, n)
			}
		}
		a := colByName(t, st, "a")
		if a.Nullable || a.Key != "PRI" || a.Default != nil {
			t.Errorf("a = %+v", a)
		}
		if k := colByName(t, st, "b").Key; k != "PRI" {
			t.Errorf("b key = %q", k)
		}
		if k := colByName(t, st, "email").Key; k != "UNI" {
			t.Errorf("email key = %q", k)
		}
		if k := colByName(t, st, "pid").Key; k != "MUL" {
			t.Errorf("pid key = %q", k)
		}
		// go-mysql-server 會為外鍵自動建索引並把第二欄也標成 MUL，真的 MySQL 只標第一欄，所以只在 PostgreSQL 斷言
		if k := colByName(t, st, "pver").Key; e.name == "postgres" && k != "" {
			t.Errorf("pver key = %q", k)
		}
		pid := colByName(t, st, "pid")
		if !pid.Nullable {
			t.Errorf("pid should be nullable: %+v", pid)
		}
		wantInt, wantVar := "int", "varchar(50)"
		if e.name == "postgres" {
			wantInt, wantVar = "integer", "character varying(50)"
		}
		if !strings.HasPrefix(strings.ToLower(a.Type), wantInt) {
			t.Errorf("a type = %q, want %q", a.Type, wantInt)
		}
		email := colByName(t, st, "email")
		if strings.ToLower(email.Type) != wantVar {
			t.Errorf("email type = %q, want %q", email.Type, wantVar)
		}
		if email.Default == nil || !strings.Contains(*email.Default, "x@y") {
			t.Errorf("email default = %v", email.Default)
		}
		note := colByName(t, st, "note")
		if note.Default == nil || !strings.Contains(*note.Default, "NULL") {
			t.Errorf("字串 NULL 預設要原文保留: %v", note.Default)
		}
		if note.Comment != "備註欄" {
			t.Errorf("note comment = %q", note.Comment)
		}
		if d := colByName(t, st, "nothing").Default; d != nil {
			t.Errorf("DEFAULT NULL 應為 nil: %q", *d)
		}

		wantType := "BTREE"
		if e.name == "postgres" {
			wantType = "btree"
		}
		// go-mysql-server 的 information_schema.statistics 不含 PRIMARY，且會為外鍵多建一個索引；
		// 主鍵索引與索引總數只在 PostgreSQL（與真的 MySQL）上成立。
		if e.name == "postgres" {
			if len(st.Indexes) != 3 {
				t.Fatalf("indexes = %+v", st.Indexes)
			}
			pk := st.Indexes[0]
			if !pk.Unique || strings.Join(pk.Columns, ",") != "a,b" || pk.Type != wantType {
				t.Errorf("primary index = %+v", pk)
			}
		}
		uq := idxByName(t, st, "uq_child_email")
		if !uq.Unique || strings.Join(uq.Columns, ",") != "email" {
			t.Errorf("uq = %+v", uq)
		}
		mul := idxByName(t, st, "idx_child_pid_a")
		if mul.Unique || strings.Join(mul.Columns, ",") != "pid,a" || !strings.EqualFold(mul.Type, wantType) {
			t.Errorf("composite idx = %+v", mul)
		}

		if len(st.ForeignKeys) != 1 {
			t.Fatalf("fks = %+v", st.ForeignKeys)
		}
		fk := st.ForeignKeys[0]
		if fk.Name != "fk_child_parent" || strings.Join(fk.Columns, ",") != "pid,pver" ||
			fk.RefTable != "parent" || strings.Join(fk.RefColumns, ",") != "id,ver" ||
			fk.OnDelete != "CASCADE" || fk.OnUpdate != "RESTRICT" {
			t.Errorf("fk = %+v", fk)
		}
	})
}

func TestIntegrationStructureEmptySections(t *testing.T) {
	forEachEngine(t, func(t *testing.T, e engine, s Session) {
		structDB(t, s)
		must(t, s, "CREATE TABLE plain (x INT)")
		st := structOf(t, s, "plain")
		if len(st.Columns) != 1 || len(st.Indexes) != 0 || len(st.ForeignKeys) != 0 {
			t.Errorf("st = %+v", st)
		}
		if !st.Columns[0].Nullable || st.Columns[0].Key != "" {
			t.Errorf("x = %+v", st.Columns[0])
		}
	})
}

func TestIntegrationStructureQuotedNames(t *testing.T) {
	forEachEngine(t, func(t *testing.T, e engine, s Session) {
		structDB(t, s)
		q := func(n string) string {
			if e.name == "mysql" {
				return "`" + n + "`"
			}
			return `"` + n + `"`
		}
		must(t, s, "CREATE TABLE "+q("order")+" ("+q("Group")+" INT PRIMARY KEY, "+q("MixedCol")+" INT)")
		must(t, s, "CREATE TABLE "+q("MixedCase")+" (id INT)")
		st := structOf(t, s, "order")
		if len(st.Columns) != 2 || st.Columns[0].Name != "Group" || st.Columns[1].Name != "MixedCol" {
			t.Errorf("order = %+v", st.Columns)
		}
		if got := structOf(t, s, "MixedCase"); len(got.Columns) != 1 {
			t.Errorf("MixedCase = %+v", got)
		}
		if _, err := s.Structure(context.Background(), "mixedcase"); err == nil && e.name == "postgres" {
			t.Error("PostgreSQL 的 mixedcase 與 MixedCase 是不同的表")
		}
	})
}

func TestIntegrationStructureNotFoundAndInjection(t *testing.T) {
	forEachEngine(t, func(t *testing.T, e engine, s Session) {
		structDB(t, s)
		must(t, s, "CREATE TABLE x (id INT)")
		st, err := s.Structure(context.Background(), "no_such_zz")
		if err == nil || st != nil || !strings.Contains(err.Error(), "找不到資料表") || !strings.Contains(err.Error(), "no_such_zz") {
			t.Errorf("not found: st=%v err=%v", st, err)
		}
		evil := "a'; DROP TABLE x;--"
		if st, err = s.Structure(context.Background(), evil); err == nil || st != nil || !strings.Contains(err.Error(), "找不到資料表") {
			t.Errorf("injection: st=%v err=%v", st, err)
		}
		if r := must(t, s, "SELECT COUNT(*) FROM x"); cell(t, r, 0, 0) != "0" {
			t.Errorf("x 被動到了: %v", r.Rows)
		}
	})
}

func TestIntegrationStructureWhileQueryRunning(t *testing.T) {
	forEachEngine(t, func(t *testing.T, e engine, s Session) {
		structDB(t, s)
		must(t, s, "CREATE TABLE busy (id INT PRIMARY KEY)")
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			defer close(done)
			s.Exec(ctx, e.sleep, 10)
		}()
		time.Sleep(500 * time.Millisecond)
		start := time.Now()
		st, err := s.Structure(context.Background(), "busy")
		took := time.Since(start)
		cancel()
		<-done
		if err != nil || len(st.Columns) != 1 {
			t.Fatalf("st=%v err=%v", st, err)
		}
		if took > time.Second {
			t.Errorf("查詢執行中取結構花了 %v", took)
		}
	})
}

func TestIntegrationStructureTimeout(t *testing.T) {
	if defaultStructureTimeout != 10*time.Second {
		t.Errorf("預設逾時 = %v", defaultStructureTimeout)
	}
	forEachEngine(t, func(t *testing.T, e engine, s Session) {
		structDB(t, s)
		must(t, s, "CREATE TABLE tmo (id INT)")
		old := structureTimeout
		structureTimeout = time.Nanosecond
		defer func() { structureTimeout = old }()
		st, err := s.Structure(context.Background(), "tmo")
		if err == nil || st != nil || !strings.Contains(err.Error(), "逾時") {
			t.Errorf("st=%v err=%v", st, err)
		}
	})
}

func TestIntegrationStructureAfterUseDatabase(t *testing.T) {
	forEachEngine(t, func(t *testing.T, e engine, s Session) {
		ctx := context.Background()
		structDB(t, s)
		must(t, s, "CREATE TABLE only_first (id INT)")
		structDB(t, s)
		must(t, s, "CREATE TABLE only_second (id INT, extra INT)")
		if st := structOf(t, s, "only_second"); len(st.Columns) != 2 {
			t.Errorf("second = %+v", st)
		}
		if _, err := s.Structure(ctx, "only_first"); err == nil || !strings.Contains(err.Error(), "找不到資料表") {
			t.Errorf("only_first 不在目前資料庫: %v", err)
		}
	})
}

func TestIntegrationStructureMySQLUseStatement(t *testing.T) {
	c := startMySQL(t)
	s, err := Open(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a, b := uniq("ua", t), uniq("ub", t)
	must(t, s, "CREATE DATABASE "+a)
	must(t, s, "CREATE DATABASE "+b)
	must(t, s, "USE "+a)
	must(t, s, "CREATE TABLE t (in_a INT)")
	must(t, s, "USE "+b)
	must(t, s, "CREATE TABLE t (in_b INT)")
	if st := structOf(t, s, "t"); st.Columns[0].Name != "in_b" {
		t.Errorf("USE b 之後 = %+v", st.Columns)
	}
	must(t, s, "USE "+a)
	if st := structOf(t, s, "t"); st.Columns[0].Name != "in_a" {
		t.Errorf("USE a 之後 = %+v", st.Columns)
	}
}

func TestIntegrationStructurePostgresSchemas(t *testing.T) {
	c := startPostgres(t)
	s, err := Open(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	structDB(t, s)
	must(t, s, "CREATE SCHEMA s1")
	must(t, s, "CREATE TABLE s1.t (only_s1 INT PRIMARY KEY)")
	must(t, s, "CREATE TABLE t (only_pub TEXT, sid INT REFERENCES s1.t (only_s1) ON DELETE SET NULL)")
	must(t, s, "CREATE TABLE s1.u (n INT)")
	if st := structOf(t, s, "s1.t"); len(st.Columns) != 1 || st.Columns[0].Name != "only_s1" || st.Columns[0].Key != "PRI" {
		t.Errorf("s1.t = %+v", st.Columns)
	}
	st := structOf(t, s, "t")
	if st.Columns[0].Name != "only_pub" {
		t.Errorf("t = %+v", st.Columns)
	}
	if len(st.ForeignKeys) != 1 || st.ForeignKeys[0].RefTable != "s1.t" || st.ForeignKeys[0].OnDelete != "SET NULL" {
		t.Errorf("fk = %+v", st.ForeignKeys)
	}
	if st := structOf(t, s, "s1.u"); len(st.Columns) != 1 {
		t.Errorf("s1.u = %+v", st.Columns)
	}
	// 表達式索引與 identity、generated
	must(t, s, "CREATE TABLE ex (id INT GENERATED ALWAYS AS IDENTITY, g INT GENERATED ALWAYS AS (id * 2) STORED, name TEXT)")
	must(t, s, "CREATE INDEX ex_lower ON ex (lower(name))")
	ex := structOf(t, s, "ex")
	if colByName(t, ex, "id").Extra != "identity" || colByName(t, ex, "g").Extra != "generated" {
		t.Errorf("extra = %+v", ex.Columns)
	}
	if got := idxByName(t, ex, "ex_lower").Columns; len(got) != 1 || !strings.Contains(got[0], "lower") {
		t.Errorf("expr index = %v", got)
	}
}

func TestStructureNoDatabaseSelected(t *testing.T) {
	db, err := sql.Open("mysql", "u:pw@tcp(127.0.0.1:1)/")
	if err != nil {
		t.Fatal(err)
	}
	s := &session{d: sqlparse.MySQL, db: db}
	s.publish()
	if _, err := s.Structure(context.Background(), "t"); err == nil || !strings.Contains(err.Error(), "尚未選擇資料庫") {
		t.Errorf("err = %v", err)
	}
}

func TestStructureErrorsAreSanitized(t *testing.T) {
	cases := []config.Connection{
		{Type: "mysql", URL: "root:Sup3rSecret@tcp(127.0.0.1:1)/db"},
		{Type: "postgres", URL: "postgres://u:Sup3rSecret@127.0.0.1:1/db?sslmode=disable"},
	}
	for _, c := range cases {
		t.Run(c.Type, func(t *testing.T) {
			s := &session{c: c, d: sqlparse.MySQL}
			if c.Type == "postgres" {
				s.d = sqlparse.Postgres
			}
			db, err := s.openDB(c.URL)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			s.db, s.curDB = db, "db"
			s.publish()
			_, err = s.Structure(context.Background(), "t")
			if err == nil {
				t.Fatal("expected connection error")
			}
			if strings.Contains(err.Error(), "Sup3rSecret") || strings.Contains(err.Error(), c.URL) {
				t.Errorf("錯誤洩漏機敏資訊: %v", err)
			}
		})
	}
}
