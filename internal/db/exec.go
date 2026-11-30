package db

import (
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/miyago9267/dbee/internal/sqlparse"
)

func (s *session) Exec(ctx context.Context, q string, limit int) (*Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("查詢已取消: %w", err)
	}
	if s.conn == nil {
		if err := s.reconnect(); err != nil {
			return nil, err
		}
	}
	start := time.Now()
	qctx, abort, stop := s.arm(ctx)
	res, err := s.run(qctx, abort, q, limit)
	stop()
	if err != nil {
		return nil, s.finish(ctx, err)
	}
	if res.Truncated {
		res.SessionReset = s.recoverConn() == ErrSessionReset
	}
	if s.d == sqlparse.MySQL && sqlparse.FirstKeyword(q, s.d) == "USE" {
		s.refreshCurDB(ctx)
	}
	res.Duration = time.Since(start)
	return res, nil
}

// arm 準備一次查詢的取消機制，回傳查詢用的 ctx、立即中止查詢的 abort，以及查詢結束後呼叫的 stop。
// MySQL 的 driver 在 ctx 取消時會關掉連線，所以查詢不吃呼叫端的 ctx，改由另一條連線送 KILL QUERY 以保住 session。
// PostgreSQL 直接靠 ctx 取消。
func (s *session) arm(ctx context.Context) (qctx context.Context, abort, stop func()) {
	if s.d == sqlparse.Postgres {
		qctx, cancel := context.WithCancel(ctx)
		return qctx, cancel, cancel
	}
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		select {
		case <-done:
		case <-ctx.Done():
			// 第一個 KILL 可能比語句抵達伺服器還早，所以重送到查詢結束為止
			for {
				s.kill()
				select {
				case <-done:
					return
				case <-time.After(time.Second):
				}
			}
		}
	}()
	return context.WithoutCancel(ctx), s.kill, func() { close(done); wg.Wait() }
}

func (s *session) kill() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s.db.ExecContext(ctx, fmt.Sprintf("KILL QUERY %d", s.connID))
}

func (s *session) run(ctx context.Context, abort func(), q string, limit int) (*Result, error) {
	if !sqlparse.ReturnsRows(q, s.d) {
		r, err := s.conn.ExecContext(ctx, q)
		if err != nil {
			return nil, err
		}
		n, _ := r.RowsAffected()
		return &Result{RowsAffected: n}, nil
	}
	rows, err := s.conn.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	res := &Result{Columns: cols, IsQuery: true}
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rows.Next() {
		if limit > 0 && len(res.Rows) >= limit {
			// 第 limit+1 筆存在：不再讀剩下的，中止查詢避免整張大表讀完
			res.Truncated = true
			abort()
			return res, nil
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make([]Value, len(cols))
		for i, v := range vals {
			row[i] = convert(v)
		}
		res.Rows = append(res.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return res, nil
}

func convert(v any) Value {
	var s string
	switch x := v.(type) {
	case nil:
		return nil
	case []byte:
		if utf8.Valid(x) {
			s = string(x)
		} else {
			s = "0x" + hex.EncodeToString(x)
		}
	case string:
		s = x
	case time.Time:
		s = x.Format("2006-01-02 15:04:05")
	case float64:
		s = strconv.FormatFloat(x, 'g', -1, 64)
	default:
		s = fmt.Sprint(x)
	}
	return &s
}

// finish 把查詢失敗轉成對外錯誤：已遮蔽，取消時保留 ctx 錯誤，連線斷了就重連並帶上 ErrSessionReset。
func (s *session) finish(ctx context.Context, err error) error {
	var base error
	if ctx.Err() != nil {
		base = fmt.Errorf("查詢已取消: %w", ctx.Err())
	} else {
		base = s.wrap(err)
	}
	switch rerr := s.recoverConn(); {
	case rerr == nil:
		return base
	case rerr == ErrSessionReset:
		return fmt.Errorf("%w；%w", base, ErrSessionReset)
	default:
		return fmt.Errorf("%w；%w", base, rerr)
	}
}

// recoverConn 檢查固定連線是否還活著；斷了就重連並回傳 ErrSessionReset，重連失敗回傳已遮蔽的錯誤。
func (s *session) recoverConn() error {
	if s.conn != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if s.conn.PingContext(ctx) == nil {
			return nil
		}
	}
	if err := s.reconnect(); err != nil {
		return err
	}
	return ErrSessionReset
}

func (s *session) reconnect() error {
	if s.conn != nil {
		s.conn.Close()
		s.conn = nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	prev := s.curDB
	if err := s.connect(ctx); err != nil {
		return s.wrap(fmt.Errorf("重新連線失敗: %w", err))
	}
	if prev != "" && prev != s.curDB {
		if _, err := s.conn.ExecContext(ctx, "USE "+quoteIdent(prev)); err != nil {
			return s.wrap(fmt.Errorf("恢復資料庫失敗: %w", err))
		}
	}
	s.curDB = prev
	return nil
}

func (s *session) refreshCurDB(ctx context.Context) {
	var cur sql.NullString
	if s.conn.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&cur) == nil {
		s.curDB = cur.String
	}
}

func quoteIdent(n string) string {
	return "`" + strings.ReplaceAll(n, "`", "``") + "`"
}
