package sqlparse

import "strings"

// profile 描述方言在詞法上的差異。
type profile struct {
	hash           bool // # 為行註解
	backslash      bool // 引號字串內 \ 為跳脫
	dashNeedsSpace bool // -- 後面必須接空白才是註解
	dollar         bool // $$ / $tag$ 字串
	nested         bool // /* */ 可巢狀
	crEnds         bool // \r 也結束行註解（PostgreSQL；MySQL 只認 \n）
	execComment    bool // /*! 與 /*+ 內是程式碼（MySQL）；PostgreSQL 當一般註解
}

var (
	mysqlProfile = profile{hash: true, backslash: true, dashNeedsSpace: true, execComment: true}
	pgProfile    = profile{dollar: true, nested: true, crEnds: true}
)

func profileOf(d Dialect) profile {
	if d == Postgres {
		return pgProfile
	}
	return mysqlProfile
}

type kind int

const (
	code kind = iota
	comment
	quoted
)

func isSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f' || b == '\v'
}

func isIdent(b byte) bool {
	return b == '_' || b == '$' || b >= 0x80 || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// lex 辨識 s[i:] 開頭的註解或引號片段並回傳結束位置；不是這兩類時回傳 (i, code, true)。
// terminated 為 false 表示直到結尾都沒有關閉。
func (p profile) lex(s string, i int) (end int, k kind, terminated bool) {
	rest := s[i:]
	switch {
	case strings.HasPrefix(rest, "--") && (!p.dashNeedsSpace || len(rest) == 2 || rest[2] <= ' '),
		p.hash && rest[0] == '#':
		end := strings.IndexByte(rest, '\n')
		if p.crEnds {
			if n := strings.IndexByte(rest, '\r'); n >= 0 && (end < 0 || n < end) {
				end = n
			}
		}
		if end >= 0 {
			return i + end, comment, true
		}
		return len(s), comment, true
	case strings.HasPrefix(rest, "/*"):
		depth, j := 1, i+2
		for j < len(s) {
			switch {
			case strings.HasPrefix(s[j:], "*/"):
				depth--
				j += 2
				if depth == 0 {
					return j, comment, true
				}
			case p.nested && strings.HasPrefix(s[j:], "/*"):
				depth++
				j += 2
			default:
				j++
			}
		}
		return len(s), comment, false
	case rest[0] == '\'' || rest[0] == '"' || rest[0] == '`':
		q := rest[0]
		esc := q == '\'' && (p.backslash || i > 0 && (s[i-1]|0x20) == 'e' && (i < 2 || !isIdent(s[i-2]))) ||
			q == '"' && p.backslash
		for j := i + 1; j < len(s); j++ {
			switch {
			case s[j] == q && j+1 < len(s) && s[j+1] == q:
				j++
			case s[j] == q:
				return j + 1, quoted, true
			case s[j] == '\\' && esc:
				j++
			}
		}
		return len(s), quoted, false
	case p.dollar && rest[0] == '$' && (i == 0 || !isIdent(s[i-1])):
		j := i + 1
		for j < len(s) && isIdent(s[j]) && s[j] != '$' {
			j++
		}
		if j >= len(s) || s[j] != '$' || j > i+1 && s[i+1] >= '0' && s[i+1] <= '9' {
			return i, code, true
		}
		tag := s[i : j+1]
		if n := strings.Index(s[j+1:], tag); n >= 0 {
			return j + 1 + n + len(tag), quoted, true
		}
		return len(s), quoted, false
	}
	return i, code, true
}

// words 回傳 stmt 在註解與字串之外的記號：大寫的識別字／關鍵字，以及 "("、")"、";"。
// MySQL 的 /*! 與 /*+ 內的內容視為程式碼，PostgreSQL 則當一般註解。ok 為 false 表示有未關閉的註解或字串。
func words(stmt string, p profile) (toks []string, ok bool) {
	for i := 0; i < len(stmt); {
		if p.execComment && (strings.HasPrefix(stmt[i:], "/*!") || strings.HasPrefix(stmt[i:], "/*+")) {
			i += 3
			continue
		}
		if p.execComment && strings.HasPrefix(stmt[i:], "*/") {
			i += 2
			continue
		}
		end, k, term := p.lex(stmt, i)
		switch {
		case !term:
			return toks, false
		case k != code:
			i = end
		case stmt[i] == '(' || stmt[i] == ')' || stmt[i] == ';':
			toks = append(toks, stmt[i:i+1])
			i++
		case isIdent(stmt[i]):
			j := i
			for j < len(stmt) && isIdent(stmt[j]) {
				j++
			}
			toks = append(toks, strings.ToUpper(stmt[i:j]))
			i = j
		default:
			i++
		}
	}
	return toks, true
}
