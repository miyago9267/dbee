// Package sqlparse 提供不依賴資料庫的 SQL 語句切分與唯讀判斷。
package sqlparse

// Dialect 是 SQL 方言，影響引號與 $$ 字串的處理。
type Dialect int

const (
	MySQL Dialect = iota
	Postgres
)

// Span 是文字中的半開區間 [Start, End)，單位為 byte offset。
type Span struct{ Start, End int }

// Split 把 text 切成多個語句，需處理單雙引號、反引號、-- 與 /* */ 註解，以及 Postgres 的 $$ / $tag$。
func Split(text string, d Dialect) []Span {
	return nil
}

// StatementAt 回傳 offset 所在的語句；沒有語句時 ok 為 false。
func StatementAt(text string, offset int, d Dialect) (Span, bool) {
	return Span{}, false
}

// IsReadOnly 判斷 stmt 是否唯讀：SELECT、SHOW、DESCRIBE/DESC、EXPLAIN（不含 ANALYZE）、
// 以及以 WITH 開頭且最後是 SELECT 的語句。無法判斷的一律視為寫入（回傳 false）。
func IsReadOnly(stmt string) bool {
	return false
}
