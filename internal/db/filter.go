package db

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/miyago9267/dbee/internal/sqlparse"
)

var (
	// ErrNotReadOnly 表示組好的整句沒通過唯讀檢查，沒有送出。
	ErrNotReadOnly = errors.New("條件不是唯讀查詢，已拒絕")
	// ErrCondComment 表示條件含區塊註解記號。
	ErrCondComment = errors.New("條件不可含 /* 註解")
	errCondNUL     = errors.New("條件含無法處理的字元")
	errValueNUL    = errors.New("值含無法放進條件的字元")
	errMergeNote   = errors.New("既有條件含註解記號，請先清除或自行修改")
)

// Sort 是內容頁送到資料庫的排序：Col 為欄名，Desc 為降冪。
type Sort struct {
	Col  string
	Desc bool
}

// QuoteIdent 依方言跳脫識別字：MySQL 用反引號，PostgreSQL 用雙引號，內含的引號重複。
func QuoteIdent(d sqlparse.Dialect, s string) string {
	if d == sqlparse.Postgres {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return "`" + strings.ReplaceAll(s, "`", "``") + "`"
}

// QuoteTable 跳脫表名；PostgreSQL 的 schema.table 以第一個點之後的每一段分別跳脫（沿用 ui 的 quoteTable）。
func QuoteTable(d sqlparse.Dialect, t string) string {
	if d == sqlparse.Postgres {
		parts := strings.Split(t, ".")
		for i, p := range parts {
			parts[i] = QuoteIdent(d, p)
		}
		return strings.Join(parts, ".")
	}
	return QuoteIdent(d, t)
}

// QuoteLiteral 依方言產生字面值：MySQL 單引號重複且 \ 寫成 \\；PostgreSQL 不含 \ 時單引號重複，
// 含 \ 時寫成 E'…'（反斜線與單引號各自重複）。呼叫端要保證 E 前面是非識別字字元。
func QuoteLiteral(d sqlparse.Dialect, s string) string {
	q := strings.ReplaceAll(s, "'", "''")
	if d == sqlparse.Postgres && !strings.Contains(s, `\`) {
		return "'" + q + "'"
	}
	q = strings.ReplaceAll(q, `\`, `\\`)
	if d == sqlparse.Postgres {
		return "E'" + q + "'"
	}
	return "'" + q + "'"
}

// WrapWhere 把使用者條件包成 WHERE (\n條件\n)：換行讓行註解吃不到後面的 ORDER BY 與 LIMIT。
// \r 一律轉成 \n；含 NUL 或 /* 拒絕；條件為空白時回傳空字串。
func WrapWhere(cond string) (string, error) {
	if strings.TrimSpace(cond) == "" {
		return "", nil
	}
	if strings.ContainsRune(cond, 0) {
		return "", errCondNUL
	}
	if strings.Contains(cond, "/*") {
		return "", ErrCondComment
	}
	cond = strings.ReplaceAll(cond, "\r\n", "\n")
	cond = strings.ReplaceAll(cond, "\r", "\n")
	return "WHERE (\n" + cond + "\n)", nil
}

func checkReadOnly(q string) error {
	if !sqlparse.IsReadOnly(q) {
		return ErrNotReadOnly
	}
	return nil
}

// PageSQL 組出內容頁第 page 頁（1 起算）的查詢：LIMIT size+1 OFFSET (page-1)*size，多的那一筆用來判斷有沒有下一頁。
// ORDER BY 依 sort 加主鍵 tiebreak；沒有 sort 也沒有主鍵就不加。整句送出前過 IsReadOnly。
func PageSQL(d sqlparse.Dialect, table, cond string, pk []string, sort *Sort, page, size int) (string, error) {
	where, err := WrapWhere(cond)
	if err != nil {
		return "", err
	}
	if page < 1 {
		page = 1
	}
	var b strings.Builder
	b.WriteString("SELECT * FROM " + QuoteTable(d, table))
	if where != "" {
		b.WriteString(" " + where)
	}
	var order []string
	if sort != nil {
		dir := " ASC"
		if sort.Desc {
			dir = " DESC"
		}
		order = append(order, QuoteIdent(d, sort.Col)+dir)
	}
	for _, c := range pk {
		if sort == nil || c != sort.Col {
			order = append(order, QuoteIdent(d, c))
		}
	}
	if len(order) > 0 {
		b.WriteString(" ORDER BY " + strings.Join(order, ", "))
	}
	fmt.Fprintf(&b, " LIMIT %d OFFSET %d", size+1, (page-1)*size)
	q := b.String()
	return q, checkReadOnly(q)
}

// countSQL 組出 COUNT(*) 查詢並檢查唯讀；表名與 where 的處理與 PageSQL 相同。
func countSQL(d sqlparse.Dialect, table, cond string) (string, error) {
	where, err := WrapWhere(cond)
	if err != nil {
		return "", err
	}
	q := "SELECT COUNT(*) FROM " + QuoteTable(d, table)
	if where != "" {
		q += " " + where
	}
	return q, checkReadOnly(q)
}

// EqualCond 組出「欄 = 值」條件；NULL 組成 IS NULL。值含 NUL 回錯誤。
func EqualCond(d sqlparse.Dialect, col string, v Value) (string, error) {
	if v == nil {
		return QuoteIdent(d, col) + " IS NULL", nil
	}
	if strings.ContainsRune(*v, 0) {
		return "", errValueNUL
	}
	return QuoteIdent(d, col) + " = " + QuoteLiteral(d, *v), nil
}

var orRe = regexp.MustCompile(`(?i)\bor\b|\bxor\b|\|\|`)

// AndCond 把新條件接在舊條件後面：舊 AND 新；舊條件含 OR、||、XOR 記號時加括號。
// 舊條件含註解記號（--、#、/*）會讓後面的條件被吃掉，一律拒絕。
func AndCond(old, cond string) (string, error) {
	old = strings.TrimSpace(old)
	if old == "" {
		return cond, nil
	}
	if strings.Contains(old, "--") || strings.Contains(old, "#") || strings.Contains(old, "/*") {
		return "", errMergeNote
	}
	if orRe.MatchString(old) {
		old = "(" + old + ")"
	}
	return old + " AND " + cond, nil
}
