package db

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/miyago9267/dbee/internal/sqlparse"
)

const defaultCountTimeout = 10 * time.Second

// countTimeout 是 CountRows 的整體逾時，測試會縮短它。
var countTimeout = defaultCountTimeout

func (s *session) CountRows(ctx context.Context, table, cond string) (int64, error) {
	ref := s.ref.Load()
	if ref == nil || ref.db == nil {
		return 0, errNoConn
	}
	if s.d == sqlparse.MySQL && ref.curDB == "" {
		return 0, errors.New("尚未選擇資料庫")
	}
	q, err := countSQL(s.d, table, cond)
	if err != nil {
		return 0, err
	}
	qctx, cancel := context.WithTimeout(ctx, countTimeout)
	defer cancel()
	var n int64
	if s.d == sqlparse.MySQL {
		n, err = countOnFreshConn(qctx, ref, q)
	} else {
		err = ref.db.QueryRowContext(qctx, q).Scan(&n)
	}
	if err != nil {
		switch {
		case qctx.Err() != nil && ctx.Err() == nil:
			return 0, fmt.Errorf("計數逾時（%s）", countTimeout)
		case strings.Contains(err.Error(), "database is closed"):
			return 0, errors.New("連線已切換，請重新開表")
		}
		return 0, s.wrap(err)
	}
	return n, nil
}

// countOnFreshConn 從池取專用連線、USE 目前資料庫再計數，讓條件裡子查詢的未限定表名也解析到目前資料庫；
// 用完以 ErrBadConn 丟掉，不讓被改過預設資料庫的連線回到池。
func countOnFreshConn(ctx context.Context, ref *poolRef, q string) (n int64, err error) {
	conn, err := ref.db.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer func() {
		conn.Raw(func(any) error { return driver.ErrBadConn })
		conn.Close()
	}()
	if _, err = conn.ExecContext(ctx, "USE "+QuoteIdent(sqlparse.MySQL, ref.curDB)); err != nil {
		return 0, err
	}
	err = conn.QueryRowContext(ctx, q).Scan(&n)
	return n, err
}
