package db

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	sqle "github.com/dolthub/go-mysql-server"
	"github.com/dolthub/go-mysql-server/memory"
	"github.com/dolthub/go-mysql-server/server"
	"github.com/dolthub/go-mysql-server/sql"
	embeddedpg "github.com/fergusstrange/embedded-postgres"

	"github.com/miyago9267/dbee/internal/config"
)

const pgPassword = "p@ss:w/rd%1"

var (
	mysqlOnce sync.Once
	mysqlConn config.Connection
	mysqlSrv  *server.Server

	pgOnce sync.Once
	pgConn config.Connection
	pgErr  error
	pgSrv  *embeddedpg.EmbeddedPostgres
	pgTmp  string
)

func TestMain(m *testing.M) {
	code := m.Run()
	if mysqlSrv != nil {
		mysqlSrv.Close()
	}
	if pgSrv != nil {
		pgSrv.Stop()
	}
	if pgTmp != "" {
		os.RemoveAll(pgTmp)
	}
	os.Exit(code)
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// startMySQL 在 127.0.0.1 的隨機 port 起記憶體 MySQL（整個測試共用一台）。
func startMySQL(t *testing.T) config.Connection {
	t.Helper()
	if testing.Short() {
		t.Skip("short mode")
	}
	mysqlOnce.Do(func() {
		pro := memory.NewDBProvider(memory.NewDatabase("testdb"))
		engine := sqle.NewDefault(pro)
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			panic(err)
		}
		mysqlSrv, err = server.NewServer(server.Config{Protocol: "tcp", Listener: l}, engine, sql.NewContext, memory.NewSessionBuilder(pro), nil)
		if err != nil {
			panic(err)
		}
		go mysqlSrv.Start()
		port := l.Addr().(*net.TCPAddr).Port
		mysqlConn = config.Connection{ID: "mysql", Type: "mysql", URL: fmt.Sprintf("root:%s@tcp(127.0.0.1:%d)/testdb", "S3cr3t", port)}
	})
	return mysqlConn
}

// startPostgres 起 embedded-postgres（binary 快取在 ~/.cache/dbee-test）；下載或啟動失敗就跳過。
func startPostgres(t *testing.T) config.Connection {
	t.Helper()
	if testing.Short() {
		t.Skip("short mode")
	}
	pgOnce.Do(func() {
		home, err := os.UserHomeDir()
		if err != nil {
			pgErr = err
			return
		}
		if pgTmp, pgErr = os.MkdirTemp("", "dbee-pg-"); pgErr != nil {
			return
		}
		port, err := freePort()
		if err != nil {
			pgErr = err
			return
		}
		cfg := embeddedpg.DefaultConfig().Version(embeddedpg.V17).Port(uint32(port)).
			Username("tester").Password(pgPassword).Database("testdb").
			CachePath(filepath.Join(home, ".cache", "dbee-test")).
			RuntimePath(filepath.Join(pgTmp, "run")).DataPath(filepath.Join(pgTmp, "data")).
			Locale("C").Logger(nil)
		srv := embeddedpg.NewDatabase(cfg)
		if pgErr = srv.Start(); pgErr != nil {
			return
		}
		pgSrv = srv
		u := url.URL{Scheme: "postgres", User: url.UserPassword("tester", pgPassword), Host: fmt.Sprintf("127.0.0.1:%d", port), Path: "/testdb", RawQuery: "sslmode=disable"}
		pgConn = config.Connection{ID: "pg", Type: "postgres", URL: u.String()}
	})
	if pgErr != nil {
		t.Skipf("embedded-postgres 無法啟動（可能是下載失敗或離線）: %v", pgErr)
	}
	return pgConn
}

type engine struct {
	name  string
	start func(*testing.T) config.Connection
	sleep string // 睡 30 秒的語句
}

var engines = []engine{
	{"mysql", startMySQL, "SELECT SLEEP(30)"},
	{"postgres", startPostgres, "SELECT pg_sleep(30)"},
}

func forEachEngine(t *testing.T, fn func(t *testing.T, e engine, s Session)) {
	for _, e := range engines {
		t.Run(e.name, func(t *testing.T) {
			c := e.start(t)
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			s, err := Open(ctx, c)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { s.Close() })
			fn(t, e, s)
		})
	}
}

func must(t *testing.T, s Session, q string) *Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r, err := s.Exec(ctx, q, 1000)
	if err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return r
}

func cell(t *testing.T, r *Result, row, col int) string {
	t.Helper()
	if len(r.Rows) <= row || r.Rows[row][col] == nil {
		t.Fatalf("no value at [%d][%d] in %+v", row, col, r.Rows)
	}
	return *r.Rows[row][col]
}

func uniq(prefix string, t *testing.T) string {
	return prefix + "_" + strconv.FormatInt(time.Now().UnixNano()%1e9, 10) + "_" + strings.ToLower(strings.NewReplacer("/", "_", "#", "_").Replace(t.Name()))[:4]
}

func TestIntegrationQuery(t *testing.T) {
	forEachEngine(t, func(t *testing.T, e engine, s Session) {
		r := must(t, s, "SELECT 1 AS a, NULL AS b, 'x' AS c, '' AS d")
		if !r.IsQuery || r.Truncated || len(r.Rows) != 1 || len(r.Columns) != 4 || r.Columns[0] != "a" || r.Columns[3] != "d" {
			t.Fatalf("result = %+v", r)
		}
		if cell(t, r, 0, 0) != "1" || r.Rows[0][1] != nil || cell(t, r, 0, 2) != "x" || cell(t, r, 0, 3) != "" {
			t.Errorf("row = %v %v %v %v", r.Rows[0][0], r.Rows[0][1], r.Rows[0][2], r.Rows[0][3])
		}
		if r.Duration <= 0 {
			t.Error("duration not set")
		}
		// 開頭註解仍走 Query
		r = must(t, s, "/* c */ SELECT 2")
		if !r.IsQuery || cell(t, r, 0, 0) != "2" {
			t.Errorf("commented select: %+v", r)
		}
	})
}

func TestIntegrationExecPathAndValues(t *testing.T) {
	forEachEngine(t, func(t *testing.T, e engine, s Session) {
		tbl := uniq("t_exec", t)
		textType := "TEXT"
		ts := "DATETIME"
		if e.name == "postgres" {
			ts = "TIMESTAMP"
		}
		must(t, s, fmt.Sprintf("CREATE TABLE %s (id INT PRIMARY KEY, name %s, created %s)", tbl, textType, ts))
		r := must(t, s, fmt.Sprintf("INSERT INTO %s VALUES (1,'a','2026-11-30 01:02:03'), (2,NULL,'2026-01-02 03:04:05'), (3,'中文',NULL)", tbl))
		if r.IsQuery || r.RowsAffected != 3 || r.Columns != nil {
			t.Errorf("insert: %+v", r)
		}
		r = must(t, s, fmt.Sprintf("UPDATE %s SET name = 'z' WHERE id < 3", tbl))
		if r.IsQuery || r.RowsAffected != 2 {
			t.Errorf("update: %+v", r)
		}
		r = must(t, s, fmt.Sprintf("SELECT id, name, created FROM %s ORDER BY id", tbl))
		if len(r.Rows) != 3 || cell(t, r, 0, 1) != "z" || cell(t, r, 2, 1) != "中文" || r.Rows[2][2] != nil {
			t.Fatalf("select: %v", r.Rows)
		}
		if got := cell(t, r, 0, 2); got != "2026-11-30 01:02:03" {
			t.Errorf("datetime = %q", got)
		}
		r = must(t, s, fmt.Sprintf("DELETE FROM %s", tbl))
		if r.RowsAffected != 3 {
			t.Errorf("delete: %+v", r)
		}
	})
}

func TestIntegrationReturning(t *testing.T) {
	c := startPostgres(t)
	ctx := context.Background()
	s, err := Open(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	tbl := uniq("t_ret", t)
	must(t, s, fmt.Sprintf("CREATE TABLE %s (id serial PRIMARY KEY, v text)", tbl))
	r := must(t, s, fmt.Sprintf("INSERT INTO %s (v) VALUES ('a'), ('b') RETURNING id, v", tbl))
	if !r.IsQuery || len(r.Rows) != 2 || cell(t, r, 1, 1) != "b" {
		t.Errorf("returning: %+v", r)
	}
	r = must(t, s, "SELECT 'a'::bytea || '\\xff'::bytea AS b, 1.5::numeric AS n, true AS t, now()::date AS d")
	if cell(t, r, 0, 0) != "0x61ff" || cell(t, r, 0, 1) != "1.5" || cell(t, r, 0, 2) != "true" {
		t.Errorf("pg values: %v", r.Rows[0])
	}
}

func TestIntegrationTruncated(t *testing.T) {
	forEachEngine(t, func(t *testing.T, e engine, s Session) {
		tbl := uniq("t_big", t)
		must(t, s, fmt.Sprintf("CREATE TABLE %s (id INT PRIMARY KEY, v INT)", tbl))
		var sb strings.Builder
		fmt.Fprintf(&sb, "INSERT INTO %s VALUES ", tbl)
		for i := 1; i <= 1001; i++ {
			if i > 1 {
				sb.WriteByte(',')
			}
			fmt.Fprintf(&sb, "(%d,%d)", i, i)
		}
		must(t, s, sb.String())
		ctx := context.Background()
		for _, tt := range []struct {
			name      string
			where     string
			limit     int
			rows      int
			truncated bool
		}{
			{"exactly limit", "id <= 1000", 1000, 1000, false},
			{"one over limit", "id <= 1001", 1000, 1000, true},
			{"below limit", "id <= 5", 1000, 5, false},
			{"limit 1 of many", "id <= 10", 1, 1, true},
		} {
			t.Run(tt.name, func(t *testing.T) {
				r, err := s.Exec(ctx, fmt.Sprintf("SELECT * FROM %s WHERE %s ORDER BY id", tbl, tt.where), tt.limit)
				if err != nil {
					t.Fatal(err)
				}
				if len(r.Rows) != tt.rows || r.Truncated != tt.truncated {
					t.Errorf("rows=%d truncated=%v, want %d %v", len(r.Rows), r.Truncated, tt.rows, tt.truncated)
				}
				// 抓滿後主動取消，session 仍可用
				if got := cell(t, must(t, s, "SELECT 7"), 0, 0); got != "7" {
					t.Errorf("session unusable after truncate: %q", got)
				}
			})
		}
	})
}

func TestIntegrationCancel(t *testing.T) {
	forEachEngine(t, func(t *testing.T, e engine, s Session) {
		if e.name == "mysql" {
			must(t, s, "SET @keep = 42")
		}
		ctx, cancel := context.WithCancel(context.Background())
		go func() { time.Sleep(300 * time.Millisecond); cancel() }()
		start := time.Now()
		_, err := s.Exec(ctx, e.sleep, 1000)
		if err == nil {
			t.Fatal("sleep should be cancelled")
		}
		if took := time.Since(start); took > 10*time.Second {
			t.Fatalf("cancel took %v", took)
		}
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", err)
		}
		if e.name == "mysql" {
			// KILL QUERY 不斷線：沒有重置，session 變數還在
			if errors.Is(err, ErrSessionReset) {
				t.Errorf("mysql cancel must keep the session: %v", err)
			}
			if got := cell(t, must(t, s, "SELECT @keep"), 0, 0); got != "42" {
				t.Errorf("@keep = %q", got)
			}
		}
		if got := cell(t, must(t, s, "SELECT 1"), 0, 0); got != "1" {
			t.Errorf("session unusable after cancel: %q", got)
		}
		t.Logf("%s cancel err: %v", e.name, err)
	})
}

func TestIntegrationReconnectRestoresDatabase(t *testing.T) {
	forEachEngine(t, func(t *testing.T, e engine, s Session) {
		ss := s.(*session)
		other := uniq("other", t)
		must(t, s, "CREATE DATABASE "+other)
		ctx := context.Background()
		if err := s.UseDatabase(ctx, other); err != nil {
			t.Fatal(err)
		}
		cur := "SELECT DATABASE()"
		kill := fmt.Sprintf("KILL CONNECTION %d", ss.connID)
		if e.name == "postgres" {
			cur = "SELECT current_database()"
			kill = "SELECT pg_terminate_backend(pg_backend_pid())"
		}
		if got := cell(t, must(t, s, cur), 0, 0); got != other {
			t.Fatalf("after UseDatabase current = %q, want %q", got, other)
		}
		// 把 session 的連線殺掉；斷線後第一次執行會失敗、重連並回報 session 已重置
		var err error
		if e.name == "mysql" {
			ss.db.ExecContext(ctx, kill)
			_, err = s.Exec(ctx, cur, 1)
		} else {
			_, err = s.Exec(ctx, kill, 1)
		}
		if !errors.Is(err, ErrSessionReset) {
			t.Fatalf("err = %v, want ErrSessionReset", err)
		}
		if strings.Contains(err.Error(), "S3cr3t") || strings.Contains(err.Error(), pgPassword) {
			t.Errorf("error leaks password: %v", err)
		}
		if got := cell(t, must(t, s, cur), 0, 0); got != other {
			t.Errorf("after reconnect current = %q, want %q", got, other)
		}
	})
}

func TestIntegrationSchema(t *testing.T) {
	forEachEngine(t, func(t *testing.T, e engine, s Session) {
		db := uniq("sch", t)
		must(t, s, "CREATE DATABASE "+db)
		ctx := context.Background()
		if err := s.UseDatabase(ctx, db); err != nil {
			t.Fatal(err)
		}
		must(t, s, "CREATE TABLE users (id INT PRIMARY KEY, name TEXT, age INT)")
		must(t, s, "CREATE TABLE orders (id INT PRIMARY KEY, user_id INT)")
		want := map[string][]string{"users": {"id", "name", "age"}, "orders": {"id", "user_id"}}
		if e.name == "postgres" {
			must(t, s, "CREATE SCHEMA app")
			must(t, s, "CREATE TABLE app.items (sku TEXT, qty INT)")
			want["app.items"] = []string{"sku", "qty"}
		}
		sc, err := s.Schema(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if sc.Current != db {
			t.Errorf("Current = %q, want %q", sc.Current, db)
		}
		hasDB := false
		for _, d := range sc.Databases {
			if d == db {
				hasDB = true
			}
			if e.name == "postgres" && strings.HasPrefix(d, "template") {
				t.Errorf("template database listed: %s", d)
			}
		}
		if !hasDB {
			t.Errorf("Databases = %v, missing %s", sc.Databases, db)
		}
		if len(sc.Tables) != len(want) {
			t.Errorf("Tables = %v, want %v", sc.Tables, want)
		}
		for tbl, cols := range want {
			if got := strings.Join(sc.Tables[tbl], ","); got != strings.Join(cols, ",") {
				t.Errorf("%s columns = %q, want %q", tbl, got, strings.Join(cols, ","))
			}
		}
	})
}

func TestIntegrationUseDatabaseKeepsSession(t *testing.T) {
	c := startMySQL(t)
	ctx := context.Background()
	s, err := Open(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	other := uniq("keep", t)
	must(t, s, "CREATE DATABASE "+other)
	must(t, s, "SET @v = 'kept'")
	if err := s.UseDatabase(ctx, other); err != nil {
		t.Fatal(err)
	}
	if cell(t, must(t, s, "SELECT @v"), 0, 0) != "kept" || cell(t, must(t, s, "SELECT DATABASE()"), 0, 0) != other {
		t.Error("session state lost after UseDatabase")
	}
	// 識別字含反引號與空白也能安全切換；不存在的資料庫回傳錯誤且不破壞 session
	weird := "we`ird db"
	must(t, s, "CREATE DATABASE `we``ird db`")
	if err := s.UseDatabase(ctx, weird); err != nil {
		t.Fatal(err)
	}
	if err := s.UseDatabase(ctx, "no_such_db_"+other); err == nil {
		t.Error("use missing database should fail")
	}
	if cell(t, must(t, s, "SELECT DATABASE()"), 0, 0) != weird {
		t.Error("database changed after failed USE")
	}
	// 以 Exec 執行 USE 後，重連要恢復到該資料庫
	must(t, s, "USE "+other)
	if s.(*session).curDB != other {
		t.Errorf("curDB = %q after USE via Exec", s.(*session).curDB)
	}
}

func TestIntegrationPostgresUseDatabaseFailureKeepsSession(t *testing.T) {
	c := startPostgres(t)
	ctx := context.Background()
	s, err := Open(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	err = s.UseDatabase(ctx, "no_such_db")
	if err == nil {
		t.Fatal("expected failure")
	}
	if strings.Contains(err.Error(), pgPassword) || strings.Contains(err.Error(), url.QueryEscape(pgPassword)) {
		t.Errorf("leak: %v", err)
	}
	if cell(t, must(t, s, "SELECT current_database()"), 0, 0) != "testdb" {
		t.Error("session lost after failed UseDatabase")
	}
}

func TestIntegrationErrorsAreSanitized(t *testing.T) {
	forEachEngine(t, func(t *testing.T, e engine, s Session) {
		_, err := s.Exec(context.Background(), "SELECT * FROM no_such_table_zz", 10)
		if err == nil {
			t.Fatal("expected error")
		}
		if errors.Is(err, ErrSessionReset) {
			t.Errorf("syntax-level error must not reset: %v", err)
		}
		// 密碼若出現在伺服器回的訊息，Sanitize 要擋下
		c := mysqlConn
		if e.name == "postgres" {
			c = pgConn
		}
		leaky := "failed near " + c.URL
		if got := Sanitize(leaky, c); strings.Contains(got, "S3cr3t") || strings.Contains(got, pgPassword) || !strings.Contains(got, "***") {
			t.Errorf("Sanitize = %q", got)
		}
	})
}

func pgBigTable(t *testing.T, s Session, rows int) string {
	t.Helper()
	tbl := uniq("t_cur", t)
	must(t, s, fmt.Sprintf("CREATE TABLE %s (id INT PRIMARY KEY)", tbl))
	must(t, s, fmt.Sprintf("INSERT INTO %s SELECT g FROM generate_series(1, %d) g", tbl, rows))
	return tbl
}

func TestIntegrationPostgresTruncateKeepsSession(t *testing.T) {
	c := startPostgres(t)
	s, err := Open(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	tbl := pgBigTable(t, s, 1500)

	t.Run("SET survives truncation", func(t *testing.T) {
		must(t, s, "SET application_name = 'dbee_keep'")
		r := must(t, s, "SELECT * FROM "+tbl)
		if !r.Truncated || len(r.Rows) != 1000 || r.SessionReset {
			t.Fatalf("truncated=%v rows=%d reset=%v", r.Truncated, len(r.Rows), r.SessionReset)
		}
		if got := cell(t, must(t, s, "SHOW application_name"), 0, 0); got != "dbee_keep" {
			t.Errorf("application_name = %q", got)
		}
	})

	t.Run("transaction survives truncation and rolls back", func(t *testing.T) {
		must(t, s, "BEGIN")
		must(t, s, "DELETE FROM "+tbl+" WHERE id <= 10")
		r := must(t, s, "SELECT * FROM "+tbl)
		if !r.Truncated || r.SessionReset {
			t.Fatalf("truncated=%v reset=%v", r.Truncated, r.SessionReset)
		}
		if got := cell(t, must(t, s, "SELECT count(*) FROM "+tbl), 0, 0); got != "1490" {
			t.Errorf("inside tx count = %s, want 1490", got)
		}
		must(t, s, "ROLLBACK")
		if got := cell(t, must(t, s, "SELECT count(*) FROM "+tbl), 0, 0); got != "1500" {
			t.Errorf("after rollback count = %s, want 1500", got)
		}
	})

	t.Run("non-cursor statement reads everything without reset", func(t *testing.T) {
		r := must(t, s, "UPDATE "+tbl+" SET id = id RETURNING id")
		if !r.Truncated || len(r.Rows) != 1000 || r.SessionReset {
			t.Fatalf("truncated=%v rows=%d reset=%v", r.Truncated, len(r.Rows), r.SessionReset)
		}
		if got := cell(t, must(t, s, "SHOW application_name"), 0, 0); got != "dbee_keep" {
			t.Errorf("application_name = %q", got)
		}
	})

	t.Run("cursor statement does not leave a transaction open", func(t *testing.T) {
		must(t, s, "SELECT * FROM "+tbl)
		if st := s.(*session).txStatus(); st != 'I' {
			t.Errorf("txStatus = %c, want I", st)
		}
	})
}

func TestIntegrationPostgresCancelKeepsSession(t *testing.T) {
	c := startPostgres(t)
	s, err := Open(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	cancelled := func(q string) error {
		ctx, cancel := context.WithCancel(context.Background())
		go func() { time.Sleep(300 * time.Millisecond); cancel() }()
		_, err := s.Exec(ctx, q, 1000)
		if err == nil || !errors.Is(err, context.Canceled) || errors.Is(err, ErrSessionReset) {
			t.Fatalf("err = %v, want canceled without session reset", err)
		}
		return err
	}
	tbl := pgBigTable(t, s, 10)
	must(t, s, "SET application_name = 'dbee_keep'")

	cancelled("SELECT pg_sleep(30)")
	if got := cell(t, must(t, s, "SHOW application_name"), 0, 0); got != "dbee_keep" {
		t.Errorf("application_name after cancel = %q", got)
	}
	cancelled("UPDATE " + tbl + " SET id = id WHERE id = 1 AND pg_sleep(30)::text IS NOT NULL") // 不是 cursor 路徑時也一樣
	if got := cell(t, must(t, s, "SHOW application_name"), 0, 0); got != "dbee_keep" {
		t.Errorf("application_name after cancel = %q", got)
	}

	must(t, s, "BEGIN")
	if err := cancelled("SELECT pg_sleep(30)"); !errors.Is(err, ErrTxAborted) {
		t.Errorf("cancel inside tx: err = %v, want ErrTxAborted", err)
	}
	must(t, s, "ROLLBACK")
	if got := cell(t, must(t, s, "SHOW application_name"), 0, 0); got != "dbee_keep" {
		t.Errorf("application_name after rollback = %q", got)
	}
}

func TestIntegrationPostgresSelectWithSideEffects(t *testing.T) {
	c := startPostgres(t)
	s, err := Open(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	seq, tbl := uniq("seq", t), uniq("t_lock", t)
	must(t, s, "CREATE SEQUENCE "+seq)
	must(t, s, "CREATE TABLE "+tbl+" (id INT PRIMARY KEY)")
	must(t, s, "INSERT INTO "+tbl+" VALUES (1)")
	if got := cell(t, must(t, s, "SELECT nextval('"+seq+"')"), 0, 0); got != "1" {
		t.Errorf("nextval = %s, want 1", got)
	}
	if r := must(t, s, "SELECT id FROM "+tbl+" WHERE id=1 FOR UPDATE"); len(r.Rows) != 1 {
		t.Errorf("FOR UPDATE rows = %d, want 1", len(r.Rows))
	}
	if st := s.(*session).txStatus(); st != 'I' {
		t.Errorf("txStatus = %c, want I", st)
	}
}
