package db

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// seedRows 建一張 id INT PRIMARY KEY 的表並灌 n 列。
func seedRows(t *testing.T, s Session, name string, n int) {
	t.Helper()
	must(t, s, fmt.Sprintf("CREATE TABLE %s (id INT PRIMARY KEY, label VARCHAR(20))", name))
	for start := 1; start <= n; start += 500 {
		var vals []string
		for i := start; i < start+500 && i <= n; i++ {
			vals = append(vals, fmt.Sprintf("(%d, 'r%d')", i, i))
		}
		must(t, s, "INSERT INTO "+name+" VALUES "+strings.Join(vals, ","))
	}
}

func TestIntegrationCountRowsAndPages(t *testing.T) {
	if defaultCountTimeout != 10*time.Second {
		t.Errorf("預設逾時 = %v", defaultCountTimeout)
	}
	forEachEngine(t, func(t *testing.T, e engine, s Session) {
		structDB(t, s)
		sizes := map[string]int{"rows_1000": 1000, "rows_1001": 1001, "rows_2500": 2500}
		for name, n := range sizes {
			seedRows(t, s, name, n)
		}
		ctx := context.Background()
		for name, n := range sizes {
			got, err := s.CountRows(ctx, name, "")
			if err != nil || got != int64(n) {
				t.Fatalf("%s 總數 = %d, %v", name, got, err)
			}
			pages := (n + 999) / 1000
			for p := 1; p <= pages; p++ {
				q, err := PageSQL(s.Dialect(), name, "", []string{"id"}, nil, p, 1000)
				if err != nil {
					t.Fatal(err)
				}
				r, err := s.Exec(ctx, q, 1001)
				if err != nil {
					t.Fatalf("%s 第 %d 頁：%v", name, p, err)
				}
				want := min(n-(p-1)*1000, 1001)
				if r.Truncated || r.SessionReset || len(r.Rows) != want {
					t.Errorf("%s 第 %d 頁：rows=%d(want %d) truncated=%v reset=%v", name, p, len(r.Rows), want, r.Truncated, r.SessionReset)
				}
				if first := cell(t, r, 0, 0); first != fmt.Sprint((p-1)*1000+1) {
					t.Errorf("%s 第 %d 頁第一列 id=%s", name, p, first)
				}
			}
		}
		// 帶 WHERE 的總數
		if got, err := s.CountRows(ctx, "rows_2500", "id > 2000"); err != nil || got != 500 {
			t.Errorf("篩選總數 = %d, %v", got, err)
		}
		// 子查詢裡的未限定表名要解析到目前資料庫（MySQL 專用連線 USE）
		if got, err := s.CountRows(ctx, "rows_1000", "id IN (SELECT id FROM rows_1001 WHERE id <= 10)"); err != nil || got != 10 {
			t.Errorf("子查詢總數 = %d, %v", got, err)
		}
	})
}

func TestIntegrationCountRowsWhileQueryRunning(t *testing.T) {
	forEachEngine(t, func(t *testing.T, e engine, s Session) {
		structDB(t, s)
		seedRows(t, s, "busy", 10)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			defer close(done)
			s.Exec(ctx, e.sleep, 10)
		}()
		time.Sleep(500 * time.Millisecond)
		start := time.Now()
		n, err := s.CountRows(context.Background(), "busy", "")
		took := time.Since(start)
		cancel()
		<-done
		if err != nil || n != 10 || took > time.Second {
			t.Errorf("n=%d err=%v took=%v", n, err, took)
		}
	})
}

func TestIntegrationCountRowsTimeout(t *testing.T) {
	forEachEngine(t, func(t *testing.T, e engine, s Session) {
		structDB(t, s)
		seedRows(t, s, "tmo", 3)
		old := countTimeout
		countTimeout = time.Nanosecond
		defer func() { countTimeout = old }()
		if _, err := s.CountRows(context.Background(), "tmo", ""); err == nil || !strings.Contains(err.Error(), "逾時") {
			t.Errorf("err=%v", err)
		}
	})
}

func TestIntegrationCountRowsRejectsWritesAndKeepsTables(t *testing.T) {
	dr := "DR" + "OP"
	forEachEngine(t, func(t *testing.T, e engine, s Session) {
		structDB(t, s)
		seedRows(t, s, "t", 3)
		seedRows(t, s, "other", 3)
		for _, cond := range []string{
			"1=1) ; " + dr + " TABLE other; SELECT 1 AS id WHERE (true",
			"1=1 -- x\r) ; " + dr + " TABLE other; --",
			"1=1; " + dr + " TABLE other",
		} {
			if _, err := s.CountRows(context.Background(), "t", cond); err == nil {
				t.Errorf("%q 應拒絕", cond)
			}
			if _, err := PageSQL(s.Dialect(), "t", cond, nil, nil, 1, 1000); err == nil {
				t.Errorf("%q PageSQL 應拒絕", cond)
			}
		}
		if got := must(t, s, "SELECT COUNT(*) FROM other"); cell(t, got, 0, 0) != "3" {
			t.Error("other 表被動到了")
		}
	})
}

func TestIntegrationCountRowsMySQLDiscardsConn(t *testing.T) {
	forEachEngine(t, func(t *testing.T, e engine, s Session) {
		if e.name != "mysql" {
			t.Skip("只有 MySQL 用專用連線")
		}
		structDB(t, s)
		seedRows(t, s, "t", 3)
		ref := s.(*session).ref.Load()
		before := ref.db.Stats().OpenConnections
		for i := 0; i < 5; i++ {
			if _, err := s.CountRows(context.Background(), "t", ""); err != nil {
				t.Fatal(err)
			}
		}
		if after := ref.db.Stats().OpenConnections; after > before+1 {
			t.Errorf("專用連線沒有被丟掉：開啟的連線 %d -> %d", before, after)
		}
	})
}

func TestCountRowsNoDatabaseSelected(t *testing.T) {
	s := &session{d: 0}
	if _, err := s.CountRows(context.Background(), "t", ""); err == nil {
		t.Error("沒有連線應回錯誤")
	}
}

func TestIntegrationCountRowsFollowsCurrentDatabase(t *testing.T) {
	forEachEngine(t, func(t *testing.T, e engine, s Session) {
		structDB(t, s)
		seedRows(t, s, "t", 3)
		structDB(t, s)
		seedRows(t, s, "t", 7)
		ctx := context.Background()
		if n, err := s.CountRows(ctx, "t", ""); err != nil || n != 7 {
			t.Errorf("切換資料庫後總數 = %d, %v", n, err)
		}
		if n, err := s.CountRows(ctx, "t", "id IN (SELECT id FROM t)"); err != nil || n != 7 {
			t.Errorf("子查詢總數 = %d, %v", n, err)
		}
	})
}

func TestIntegrationCountRowsPostgresSchemas(t *testing.T) {
	forEachEngine(t, func(t *testing.T, e engine, s Session) {
		if e.name != "postgres" {
			t.Skip("只有 PostgreSQL 有 schema")
		}
		structDB(t, s)
		must(t, s, "CREATE SCHEMA s1")
		must(t, s, "CREATE TABLE s1.t (id INT PRIMARY KEY)")
		must(t, s, "INSERT INTO s1.t VALUES (1),(2)")
		seedRows(t, s, "t", 5)
		ctx := context.Background()
		if n, err := s.CountRows(ctx, "s1.t", ""); err != nil || n != 2 {
			t.Errorf("s1.t = %d, %v", n, err)
		}
		if n, err := s.CountRows(ctx, "t", ""); err != nil || n != 5 {
			t.Errorf("public.t = %d, %v", n, err)
		}
	})
}

func TestIntegrationCountRowsErrorHidesSecrets(t *testing.T) {
	forEachEngine(t, func(t *testing.T, e engine, s Session) {
		structDB(t, s)
		_, err := s.CountRows(context.Background(), "no_such_table", "")
		if err == nil {
			t.Fatal("應回錯誤")
		}
		if m := err.Error(); strings.Contains(m, pgPassword) || strings.Contains(m, "://") {
			t.Errorf("錯誤含密碼或 URL：%v", err)
		}
	})
}
