// Package sqlparse 提供不依賴資料庫的 SQL 語句切分與唯讀判斷。
package sqlparse

import "strings"

// Dialect 是 SQL 方言，影響引號與 $$ 字串的處理。
type Dialect int

const (
	MySQL Dialect = iota
	Postgres
)

// Span 是文字中的半開區間 [Start, End)，單位為 byte offset。
type Span struct{ Start, End int }

// Split 把 text 切成多個語句，需處理單雙引號、反引號、-- 與 /* */ 註解，以及 Postgres 的 $$ / $tag$。
// Span 不含前後空白與註解，但包含結尾的分號；只有註解或分號的片段不會產生 Span。
func Split(text string, d Dialect) []Span {
	p := profileOf(d)
	var spans []Span
	start, end := -1, 0
	for i := 0; i < len(text); {
		e, k, _ := p.lex(text, i)
		switch {
		case k == comment:
			i = e
		case k == quoted:
			if start < 0 {
				start = i
			}
			i, end = e, e
		case text[i] == ';':
			if start >= 0 {
				spans = append(spans, Span{start, i + 1})
				start = -1
			}
			i++
		case isSpace(text[i]):
			i++
		default:
			if start < 0 {
				start = i
			}
			i++
			end = i
		}
	}
	if start >= 0 {
		spans = append(spans, Span{start, end})
	}
	return spans
}

// StatementAt 回傳 offset 所在的語句；沒有語句時 ok 為 false。
// offset 在語句內或緊接在其分號後面時回傳該句；在語句之間時，比較前一句結尾所在行與下一句開頭所在行
// 離游標哪個近，一樣近取前一句；只有前一句沒有下一句時取前一句，只有下一句時取下一句。
func StatementAt(text string, offset int, d Dialect) (Span, bool) {
	offset = max(0, min(offset, len(text)))
	spans := Split(text, d)
	prev, next := -1, -1
	for i, s := range spans {
		if offset >= s.Start && offset <= s.End {
			return s, true
		}
		if s.End < offset {
			prev = i
		} else if next < 0 {
			next = i
		}
	}
	switch {
	case prev < 0 && next < 0:
		return Span{}, false
	case next < 0:
		return spans[prev], true
	case prev < 0:
		return spans[next], true
	}
	line := func(i int) int { return strings.Count(text[:i], "\n") }
	if line(offset)-line(spans[prev].End) <= line(spans[next].Start)-line(offset) {
		return spans[prev], true
	}
	return spans[next], true
}

var writeWords = map[string]bool{
	"INSERT": true, "UPDATE": true, "DELETE": true, "MERGE": true, "TRUNCATE": true, "DROP": true,
	"ALTER": true, "CREATE": true, "GRANT": true, "REVOKE": true, "REPLACE": true, "CALL": true,
	"DO": true, "LOAD": true, "HANDLER": true, "LOCK": true, "SET": true, "INTO": true,
}

var dmlWords = map[string]bool{
	"SELECT": true, "INSERT": true, "UPDATE": true, "DELETE": true, "MERGE": true,
	"REPLACE": true, "TABLE": true, "VALUES": true,
}

// IsReadOnly 判斷 stmt 是否唯讀：SELECT、SHOW、DESCRIBE/DESC、EXPLAIN（不含 ANALYZE）、USE，
// 以及以 WITH 開頭且最後是 SELECT 的語句。無法判斷的一律視為寫入（回傳 false）。
// 方言未知，所以 MySQL 與 PostgreSQL 兩種詞法解讀都判為唯讀才算唯讀。
func IsReadOnly(stmt string) bool {
	return readOnly(stmt, mysqlProfile) && readOnly(stmt, pgProfile)
}

func readOnly(stmt string, p profile) bool {
	toks, ok := words(stmt, p)
	if !ok {
		return false
	}
	if n := len(toks); n > 0 && toks[n-1] == ";" {
		toks = toks[:n-1]
	}
	depth, first := 0, ""
	for _, t := range toks {
		switch t {
		case ";":
			return false
		case "(":
			depth++
		case ")":
			if depth--; depth < 0 {
				return false
			}
		default:
			if first == "" {
				first = t
			}
		}
	}
	if depth != 0 {
		return false
	}
	switch first {
	case "SHOW":
		return true // SHOW CREATE TABLE 含 CREATE，但不會寫入
	case "SELECT", "EXPLAIN", "WITH", "USE", "DESC", "DESCRIBE":
	default:
		return false
	}
	for i, t := range toks {
		switch {
		case writeWords[t]:
			return false
		case first == "EXPLAIN" && (t == "ANALYZE" || t == "ANALYSE"):
			return false
		case t == "FOR" && i+1 < len(toks) && (toks[i+1] == "SHARE" || toks[i+1] == "NO" || toks[i+1] == "KEY"):
			return false
		}
	}
	if first != "WITH" {
		return true
	}
	depth = 0
	for _, t := range toks[1:] {
		switch {
		case t == "(":
			depth++
		case t == ")":
			depth--
		case depth == 0 && dmlWords[t]:
			return t == "SELECT"
		}
	}
	return false
}

var queryWords = map[string]bool{
	"SELECT": true, "SHOW": true, "DESC": true, "DESCRIBE": true, "EXPLAIN": true,
	"WITH": true, "VALUES": true, "TABLE": true,
}

// FirstKeyword 回傳 stmt 開頭（略過註解與括號）的大寫關鍵字，沒有則回傳空字串。
func FirstKeyword(stmt string, d Dialect) string {
	toks, _ := words(stmt, profileOf(d))
	for _, t := range toks {
		if t != "(" {
			return t
		}
	}
	return ""
}

// ReturnsRows 判斷 stmt 是否會回傳結果集：以 SELECT、SHOW、DESC、DESCRIBE、EXPLAIN、WITH、VALUES、
// TABLE 開頭，或含有 RETURNING。
func ReturnsRows(stmt string, d Dialect) bool {
	toks, _ := words(stmt, profileOf(d))
	first := ""
	for _, t := range toks {
		if t == "RETURNING" {
			return true
		}
		if first == "" && t != "(" {
			first = t
		}
	}
	return queryWords[first]
}

// Cursorable 判斷 stmt 能不能放進 PostgreSQL 的 DECLARE CURSOR：單一語句，以 SELECT、VALUES、TABLE 開頭，
// 或以 WITH 開頭且沒有會寫入的 CTE；含 INTO 的 SELECT INTO 不行。
func Cursorable(stmt string, d Dialect) bool {
	toks, ok := words(stmt, profileOf(d))
	if !ok {
		return false
	}
	if n := len(toks); n > 0 && toks[n-1] == ";" {
		toks = toks[:n-1]
	}
	first := ""
	for _, t := range toks {
		switch {
		case t == ";" || t == "INTO":
			return false
		case t == "(" || t == ")":
		case first == "":
			first = t
		case first == "WITH" && (t == "INSERT" || t == "UPDATE" || t == "DELETE" || t == "MERGE"):
			return false
		}
	}
	return first == "SELECT" || first == "VALUES" || first == "TABLE" || first == "WITH"
}
