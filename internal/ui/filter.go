package ui

import (
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/miyago9267/dbee/internal/db"
)

// barComp 記下上一次 Tab 補全的結果，連按 Tab 時據此循環同一個前綴的候選。
type barComp struct {
	pre        string
	start, idx int
	text       string
	cur        int
}

var identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func isIdentRune(r rune) bool {
	return r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

// barOn 回傳 a.tv 的副本以便修改；呼叫端寫回 a.tv。
func (a App) barOn() bool { return a.tv != nil && a.tv.page == pageContent }

// focusBar 聚焦輸入列；cur < 0 表示游標放在文字尾端。
func (a *App) focusBar(cur int) {
	t := *a.tv
	n := len([]rune(t.bar))
	if cur < 0 || cur > n {
		cur = n
	}
	t.barFocus, t.barCur, t.comp = true, cur, nil
	a.tv = &t
}

// blurBar 離開輸入列；restore 為 true 時文字還原成已套用的條件。
func (a *App) blurBar(restore bool) {
	if a.tv == nil || !a.tv.barFocus {
		return
	}
	t := *a.tv
	t.barFocus, t.comp = false, nil
	if restore {
		t.bar, t.barCur = t.where, 0
	}
	a.tv = &t
}

// barKey 處理輸入列有焦點時的按鍵：不帶 Ctrl／Alt 的鍵與 Ctrl+U 都歸它。
func (a App) barKey(m tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch m.String() {
	case "enter":
		return a.applyBar()
	case "tab":
		a.complete(1)
		return a, nil
	case "shift+tab":
		a.complete(-1)
		return a, nil
	}
	t := *a.tv
	if text, cur, ok := inputEdit(t.bar, t.barCur, m); ok {
		t.bar, t.barCur = text, cur
		a.tv = &t
	}
	return a, nil
}

// applyBar 把輸入列文字套用為篩選並回第 1 頁；空白文字取消篩選。
func (a App) applyBar() (tea.Model, tea.Cmd) {
	t := *a.tv
	where := t.bar
	if strings.TrimSpace(where) == "" {
		where = ""
	}
	m, cmd := a.startPage(pageReq{where: where, pageNo: 1, sortCol: t.sortCol, sortDir: t.sortDir, recount: true})
	a = m.(App)
	if cmd != nil && where == "" {
		t = *a.tv
		t.bar, t.barCur = "", 0
		a.tv = &t
	}
	return a, cmd
}

// clearFilter 清空輸入列並取消已套用的篩選；沒有已套用的篩選時只清文字。
func (a App) clearFilter() (App, tea.Cmd) {
	if a.tv == nil || !a.pageGate() {
		return a, nil
	}
	t := *a.tv
	if t.where == "" {
		t.bar, t.barCur, t.barFocus = "", 0, false
		a.tv = &t
		return a, nil
	}
	m, cmd := a.startPage(pageReq{pageNo: 1, sortCol: t.sortCol, sortDir: t.sortDir, recount: true})
	a = m.(App)
	if cmd != nil {
		t = *a.tv
		t.bar, t.barCur = "", 0
		a.tv = &t
	}
	return a, cmd
}

// filterEqual 把「欄 = 值」（值為 nil 時 IS NULL）併進已套用的條件並送出。
func (a App) filterEqual(col string, v db.Value) (App, tea.Cmd) {
	if a.tv == nil || a.sess == nil || !a.pageGate() {
		return a, nil
	}
	cond, err := db.EqualCond(a.sess.Dialect(), col, v)
	if err == nil {
		cond, err = db.AndCond(a.tv.where, cond)
	}
	if err != nil {
		a.setStatus(err.Error(), true)
		return a, nil
	}
	t := *a.tv
	m, cmd := a.startPage(pageReq{where: cond, pageNo: 1, sortCol: t.sortCol, sortDir: t.sortDir, recount: true})
	a = m.(App)
	if cmd != nil {
		t = *a.tv
		t.bar, t.barCur = cond, len([]rune(cond))
		a.tv = &t
	}
	return a, cmd
}

// complete 以游標前的英數底線字元為前綴補全本表欄名；dir 為 -1 時反向循環。
func (a *App) complete(dir int) {
	var cols []string
	if a.schema != nil {
		cols = a.schema.Tables[a.tv.table]
	}
	t := *a.tv
	rs := []rune(t.bar)
	cur := min(max(t.barCur, 0), len(rs))
	var c barComp
	end := cur
	if p := t.comp; p != nil && p.text == t.bar && p.cur == cur {
		c, end = *p, cur
		c.idx += dir
	} else {
		start := cur
		for start > 0 && isIdentRune(rs[start-1]) {
			start--
		}
		c = barComp{pre: string(rs[start:cur]), start: start}
		if dir < 0 {
			c.idx = -1
		}
	}
	var ms []string
	for _, n := range cols {
		if strings.HasPrefix(strings.ToLower(n), strings.ToLower(c.pre)) {
			ms = append(ms, n)
		}
	}
	if len(ms) == 0 {
		return
	}
	n := ms[(c.idx%len(ms)+len(ms))%len(ms)]
	if !identRe.MatchString(n) {
		d := a.sess.Dialect()
		n = db.QuoteIdent(d, n)
	}
	ins := []rune(n)
	out := append(append(append([]rune{}, rs[:c.start]...), ins...), rs[end:]...)
	t.bar, t.barCur = string(out), c.start+len(ins)
	c.text, c.cur = t.bar, t.barCur
	t.comp = &c
	a.tv = &t
}
