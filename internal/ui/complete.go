package ui

import (
	"sort"
	"strings"
	"unicode"

	"github.com/miyago9267/dbee/internal/db"
	"github.com/miyago9267/dbee/internal/editor"
	"github.com/miyago9267/dbee/internal/sqlparse"
)

// catalog 是補全用的 schema 快取，由 App 與編輯器共用同一個指標。
type catalog struct {
	d      sqlparse.Dialect
	schema *db.Schema
	tables []string          // 排序後的表名
	byName map[string]string // 小寫名稱（含去掉 schema 前綴的簡名）-> 表名
}

func (c *catalog) set(s *db.Schema, d sqlparse.Dialect) {
	c.d, c.schema, c.tables, c.byName = d, s, nil, map[string]string{}
	if s == nil {
		return
	}
	for t := range s.Tables {
		c.tables = append(c.tables, t)
	}
	sort.Strings(c.tables)
	for _, t := range c.tables {
		c.byName[strings.ToLower(t)] = t
		if i := strings.LastIndex(t, "."); i >= 0 {
			if _, ok := c.byName[strings.ToLower(t[i+1:])]; !ok {
				c.byName[strings.ToLower(t[i+1:])] = t
			}
		}
	}
}

// referenced 回傳游標所在語句裡出現過的表，依出現順序。
func (c *catalog) referenced(text string, offset int) []string {
	sp, ok := sqlparse.StatementAt(text, offset, c.d)
	if !ok {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, w := range strings.FieldsFunc(text[sp.Start:sp.End], func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '.'
	}) {
		for _, cand := range []string{w, w[strings.LastIndex(w, ".")+1:]} {
			if t, ok := c.byName[strings.ToLower(cand)]; ok && !seen[t] {
				seen[t] = true
				out = append(out, t)
				break
			}
		}
	}
	return out
}

// complete 實作 editor.CompletionSource：引用表的欄位、表名、其他欄位、關鍵字。
func (c *catalog) complete(prefix, text string, offset int) []editor.Candidate {
	var out []editor.Candidate
	seen := map[string]bool{}
	add := func(t, kind string) {
		k := strings.ToLower(t)
		if seen[k] || len(t) <= len(prefix) || !strings.HasPrefix(k, strings.ToLower(prefix)) {
			return
		}
		seen[k] = true
		out = append(out, editor.Candidate{Text: t, Kind: kind})
	}
	if c.schema != nil {
		for _, t := range c.referenced(text, offset) {
			for _, col := range c.schema.Tables[t] {
				add(col, "column")
			}
		}
		for _, t := range c.tables {
			add(t, "table")
		}
		for _, t := range c.tables {
			for _, col := range c.schema.Tables[t] {
				add(col, "column")
			}
		}
	}
	for _, k := range editor.KeywordCandidates(prefix, c.d) {
		if !seen[strings.ToLower(k.Text)] {
			out = append(out, k)
		}
	}
	return out
}
