// Package db 定義連線 session 與查詢結果，隱藏 MySQL 與 PostgreSQL 的差異。
package db

import (
	"context"
	"errors"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/miyago9267/dbee/internal/config"
	"github.com/miyago9267/dbee/internal/sqlparse"
)

// Value 是單一儲存格；nil 代表 NULL。
type Value = *string

// Result 是一次語句執行的結果。
type Result struct {
	Columns      []string
	Rows         [][]Value
	Truncated    bool // 實際筆數超過 limit
	IsQuery      bool // false 表示寫入類語句，看 RowsAffected
	RowsAffected int64
	Duration     time.Duration
}

// Schema 是目前連線的資料庫與資料表結構。
type Schema struct {
	Databases []string
	Current   string
	Tables    map[string][]string // table -> columns
}

// Session 綁定單一 *sql.Conn，USE、SET、交易等 session 狀態會保留。
// 查詢被取消導致連線斷掉時，實作需自動重連並讓呼叫端知道 session 狀態已重置。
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
	Close() error
}

// Open 依 c.Type 開啟連線並回傳 Session。
func Open(ctx context.Context, c config.Connection) (Session, error) {
	return nil, errors.New("not implemented")
}
