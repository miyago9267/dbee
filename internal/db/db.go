// Package db 定義連線 session 與查詢結果，隱藏 MySQL 與 PostgreSQL 的差異。
package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/miyago9267/dbee/internal/config"
	"github.com/miyago9267/dbee/internal/sqlparse"
)

func init() {
	// driver 預設把連線錯誤寫到 stderr，會弄花 TUI。
	mysql.SetLogger(log.New(io.Discard, "", 0))
}

// Value 是單一儲存格；nil 代表 NULL。
type Value = *string

// ErrSessionReset 表示連線斷掉並已重連，USE 以外的 session 狀態（SET、交易）已清除。
var ErrSessionReset = errors.New("session 已重置：連線已重建，目前資料庫已恢復，SET 與交易狀態已清除")

// ErrTxAborted 表示 PostgreSQL 交易因語句失敗或被取消進入 aborted 狀態，需要 ROLLBACK。
var ErrTxAborted = errors.New("交易已進入 aborted 狀態，需要 ROLLBACK")

// Result 是一次語句執行的結果。
type Result struct {
	Columns      []string
	Rows         [][]Value
	Truncated    bool // 實際筆數超過 limit
	IsQuery      bool // false 表示寫入類語句，看 RowsAffected
	RowsAffected int64
	Duration     time.Duration
	SessionReset bool // 執行過程中連線真的被重建，見 ErrSessionReset
}

// Schema 是目前連線的資料庫與資料表結構。
type Schema struct {
	Databases []string
	Current   string
	Tables    map[string][]string // table -> columns
}

// Session 綁定單一 *sql.Conn，USE、SET、交易等 session 狀態會保留。
// 連線斷掉時，實作需自動重連並讓呼叫端知道 session 狀態已重置；取消查詢不得斷線。
// 所有錯誤訊息必須先遮蔽 url 與密碼。
type Session interface {
	// Exec 執行單一語句，最多回傳 limit 筆（實作需多抓 1 筆判斷 Truncated）。
	Exec(ctx context.Context, sql string, limit int) (*Result, error)
	// Schema 載入資料庫清單與目前資料庫的表與欄位。
	Schema(ctx context.Context) (*Schema, error)
	// UseDatabase 切換目前資料庫。
	UseDatabase(ctx context.Context, name string) error
	// Dialect 回傳此連線的 SQL 方言。
	Dialect() sqlparse.Dialect
	// Structure 取得資料表的欄位、索引與外鍵。走連線池的另一條連線、不取 session 鎖，
	// 查詢執行中也能呼叫；固定唯讀查詢，名稱以參數綁定，整體逾時 10 秒。
	// MySQL 以目前資料庫為範圍；PostgreSQL 的 table 可寫成 schema.table，無點號時為 public。
	Structure(ctx context.Context, table string) (*TableStructure, error)
	// CountRows 回傳 table 在條件 cond（WHERE 後面的文字，可為空）下的筆數。走連線池、不取 session 鎖、逾時 10 秒；
	// 整句送出前須通過唯讀檢查。
	CountRows(ctx context.Context, table, cond string) (int64, error)
	Close() error
}

type session struct {
	mu     sync.Mutex
	c      config.Connection
	d      sqlparse.Dialect
	db     *sql.DB
	conn   *sql.Conn
	connID int64  // MySQL CONNECTION_ID() 或 PostgreSQL pg_backend_pid()，取消時用來中止查詢
	curDB  string // MySQL 目前資料庫，重連後恢復
	ref    atomic.Pointer[poolRef]
}

// Open 依 c.Type 開啟連線並回傳 Session。
func Open(ctx context.Context, c config.Connection) (Session, error) {
	s := &session{c: c}
	switch c.Type {
	case "mysql":
		s.d = sqlparse.MySQL
	case "postgres":
		s.d = sqlparse.Postgres
	default:
		return nil, fmt.Errorf("不支援的連線類型 %q", c.Type)
	}
	var err error
	if s.db, err = s.openDB(c.URL); err == nil {
		err = s.connect(ctx)
	}
	if err != nil {
		if s.db != nil {
			s.db.Close()
		}
		return nil, s.wrap(err)
	}
	s.publish()
	return s, nil
}

func (s *session) openDB(u string) (*sql.DB, error) {
	if s.d == sqlparse.Postgres {
		return sql.Open("pgx", u)
	}
	cfg, err := mysql.ParseDSN(u)
	if err != nil {
		return nil, err
	}
	cfg.MultiStatements = false
	conn, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, err
	}
	return sql.OpenDB(conn), nil
}

// connect 在 s.db 上取得新的固定連線，並記下連線編號（MySQL 另記目前資料庫）。
func (s *session) connect(ctx context.Context) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	if s.d == sqlparse.MySQL {
		var cur sql.NullString
		if err := conn.QueryRowContext(ctx, "SELECT CONNECTION_ID(), DATABASE()").Scan(&s.connID, &cur); err != nil {
			conn.Close()
			return err
		}
		s.curDB = cur.String
	} else if err := conn.QueryRowContext(ctx, "SELECT pg_backend_pid()").Scan(&s.connID); err != nil {
		conn.Close()
		return err
	}
	s.conn = conn
	return nil
}

func (s *session) Dialect() sqlparse.Dialect { return s.d }

func (s *session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		s.conn.Close()
	}
	return s.db.Close()
}

// wrap 把 driver 錯誤轉成已遮蔽 url 與密碼的新錯誤。
func (s *session) wrap(err error) error {
	return errors.New(Sanitize(err.Error(), s.c))
}

var errNoConn = errors.New("連線已中斷，請重新連線")

const badPostgresURL = "PostgreSQL 連線 URL 無法解析（密碼含 @ 等特殊字元時請以 % 編碼）"

// Sanitize 把 msg 中的完整 url、密碼原文與 URL 編碼後的密碼換成 ***。
func Sanitize(msg string, c config.Connection) string {
	if c.Type == "postgres" && strings.Contains(c.URL, "://") && strings.Contains(c.URL, "@") {
		if _, err := pgconn.ParseConfig(c.URL); err != nil {
			// pgx 的錯誤訊息遮蔽不完整，密碼含 @ 或 : 時會留下片段，所以整段不回傳
			return badPostgresURL
		}
	}
	var pairs []string
	add := func(s string) {
		if s != "" {
			pairs = append(pairs, s, "***")
		}
	}
	add(c.URL)
	if pw := password(c); pw != "" {
		add(url.QueryEscape(pw))
		add(url.PathEscape(pw))
		add(strings.TrimPrefix(url.UserPassword("", pw).String(), ":"))
		add(pw)
	}
	if len(pairs) == 0 {
		return msg
	}
	return strings.NewReplacer(pairs...).Replace(msg)
}

func password(c config.Connection) string {
	switch c.Type {
	case "mysql":
		if cfg, err := mysql.ParseDSN(c.URL); err == nil {
			return cfg.Passwd
		}
	case "postgres":
		if cfg, err := pgconn.ParseConfig(c.URL); err == nil {
			return cfg.Password
		}
	}
	return ""
}
