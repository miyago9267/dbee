package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/miyago9267/dbee/internal/sqlparse"
)

type menuItem struct {
	label   string
	enabled bool
	act     func(App) (App, tea.Cmd)
}

// menu 是右鍵選單：動作只用開啟當下存進閉包的快照，不讀當下的游標或結果。
type menu struct {
	open  bool
	x, y  int // 點擊位置
	items []menuItem
	cur   int
	onRes bool // 目標在結果區；結果被換掉時關閉
}

// menuRect 是選單方框：左上角放在點擊處，右側或下方放不下就翻到另一側，最後 clamp 在畫面內。繪圖與命中共用。
func menuRect(m menu, sw, sh int) rect {
	w := 4
	for _, it := range m.items {
		w = max(w, ansi.StringWidth(it.label)+4)
	}
	h := len(m.items) + 2
	x, y := m.x, m.y
	if x+w > sw {
		x -= w - 1
	}
	if y+h > sh {
		y -= h - 1
	}
	return rect{clamp(x, 0, max(sw-w, 0)), clamp(y, 0, max(sh-h, 0)), w, h}
}

func (m menu) render(r rect) []string {
	lines := make([]string, len(m.items))
	for i, it := range m.items {
		l := fit(" "+it.label, r.w-2)
		switch {
		case !it.enabled:
			l = dim.Render(l)
		case i == m.cur:
			l = reverse.Render(l)
		}
		lines[i] = l
	}
	return box("", lines, r.w, r.h, true)
}

func item(label string, enabled bool, act func(App) (App, tea.Cmd)) menuItem {
	return menuItem{label, enabled, act}
}

func copyItem(label, s, what string) menuItem {
	return item(label, true, func(a App) (App, tea.Cmd) {
		a.setStatus("已複製"+what, false)
		return a, tea.SetClipboard(s)
	})
}

func (a *App) openMenu(mo tea.Mouse, onRes bool, items ...menuItem) {
	a.menu = menu{open: true, x: mo.X, y: mo.Y, items: items, onRes: onRes}
	for i, it := range items {
		if it.enabled {
			a.menu.cur = i
			break
		}
	}
}

// rightClick 先聚焦並選取目標再開選單；資料庫列、欄位列、文字結果、空白處只聚焦。
func (a App) rightClick(mo tea.Mouse) (tea.Model, tea.Cmd) {
	if a.menu.open {
		a.menu = menu{}
		return a, nil
	}
	r, ok := a.hit(mo.X, mo.Y)
	if a.ov.kind != ovNone || !ok {
		return a, nil
	}
	a.drag = dragIdle
	switch r.kind {
	case regPane:
		a.setFocus(pane(r.idx))
	case regTreeCol:
		a.setFocus(paneTree)
	case regConnRow:
		a.setFocus(paneConns)
		a.connList.cur = r.idx
		name, idx := a.conns[r.idx].Name, r.idx
		a.openMenu(mo, false,
			item("連線", idx != a.active, func(a App) (App, tea.Cmd) {
				a.connList.cur = idx
				m, cmd := a.connect()
				return m.(App), cmd
			}),
			copyItem("複製名稱", name, "連線名稱"))
	case regTreeRow:
		a.setFocus(paneTree)
		if t := a.tree[r.idx].table; t != "" {
			a.treeList.cur = r.idx
			a.treeFix()
			a.openMenu(mo, false, a.tableItems(t)...)
		}
	case regResGrid:
		a.setFocus(paneResult)
		if a.tv != nil && (a.tv.page == pageStruct || a.gridIdle()) {
			break
		}
		row, col, head, ok := a.res.at(mo.X-r.r.x, mo.Y-r.r.y)
		if !ok {
			break
		}
		if !head {
			a.res.cr, a.res.cc = row, col
			a.res.reveal()
		}
		rv := a.res
		filter := a.filterItems(row, col, head)
		all := []menuItem{copyItem("複製全部（CSV）", rv.csv(), "全部結果（CSV）"), copyItem("複製全部（JSON）", rv.json(), "全部結果（JSON）")}
		name := copyItem("複製欄名", rv.cols[col], "欄名")
		if head {
			a.openMenu(mo, true, append(append([]menuItem{name}, filter...), all...)...)
			break
		}
		v, _ := rv.cell()
		a.openMenu(mo, true, append([]menuItem{copyItem("複製值", v, "儲存格"),
			copyItem("複製整列（JSON）", jsonObj(rv.cols, rv.row(row)), "整列"), name}, append(filter, all...)...)...)
	case regEditor:
		a.setFocus(paneEditor)
		if a.ed.CompletionOpen() {
			a.ed, _ = a.ed.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		}
		a.openMenu(mo, false, a.editorItems()...)
	}
	return a, nil
}

func (a App) tableItems(t string) []menuItem {
	var cols []string
	if a.schema != nil {
		cols = a.schema.Tables[t]
	}
	d := sqlparse.MySQL
	if a.sess != nil {
		d = a.sess.Dialect()
	}
	list := "*"
	if len(cols) > 0 {
		q := make([]string, len(cols))
		for i, c := range cols {
			q[i] = quoteIdent(c, d)
		}
		list = strings.Join(q, ", ")
	}
	tmpl := "SELECT " + list + " FROM " + quoteTable(t, d) + " LIMIT 100"
	return []menuItem{
		item("開啟內容", true, func(a App) (App, tea.Cmd) {
			m, cmd := a.openTable(t, pageContent)
			return m.(App), cmd
		}),
		item("看結構", true, func(a App) (App, tea.Cmd) {
			m, cmd := a.openTable(t, pageStruct)
			return m.(App), cmd
		}),
		copyItem("複製表名", t, "表名"),
		item("在編輯區插入 SELECT 範本", true, func(a App) (App, tea.Cmd) {
			a.insertHistory(tmpl)
			a.setFocus(paneEditor)
			return a, nil
		}),
		item("重新載入 schema", a.sess != nil, func(a App) (App, tea.Cmd) {
			if a.sess == nil {
				return a, nil
			}
			if a.running {
				a.setStatus("查詢執行中，先按 Esc 取消", true)
				return a, nil
			}
			a.reload = true
			a.setStatus("重新載入 schema", false)
			return a, loadSchema(a.sess, "")
		}),
	}
}

func (a App) editorItems() []menuItem {
	edit := func(f func(*App) tea.Cmd) func(App) (App, tea.Cmd) {
		return func(a App) (App, tea.Cmd) {
			a.setFocus(paneEditor)
			cmd := f(&a)
			return a, cmd
		}
	}
	return []menuItem{
		item("剪下", true, edit(func(a *App) tea.Cmd { return a.ed.Cut() })),
		item("複製", true, edit(func(a *App) tea.Cmd { return a.ed.Copy() })),
		item("貼上", a.ed.HasClip(), edit(func(a *App) tea.Cmd { a.ed.Paste(); return nil })),
		item("全選", true, edit(func(a *App) tea.Cmd { a.ed.SelectAll(); return nil })),
		item("執行選取範圍", a.ed.HasSelection(), func(a App) (App, tea.Cmd) {
			m, cmd := a.execute()
			return m.(App), cmd
		}),
	}
}

func (a App) menuRun(i int) (App, tea.Cmd) {
	if i < 0 || i >= len(a.menu.items) || !a.menu.items[i].enabled {
		return a, nil
	}
	act := a.menu.items[i].act
	a.menu = menu{}
	return act(a)
}

// menuKey 讓選單模態：↑↓ 跳過暗色項目、Enter 執行，其餘按鍵吞掉（Esc、Ctrl+Q 在 key() 先處理）。
func (a App) menuKey(m tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	step := map[string]int{"up": -1, "down": 1}[m.String()]
	for i := a.menu.cur + step; step != 0 && i >= 0 && i < len(a.menu.items); i += step {
		if a.menu.items[i].enabled {
			a.menu.cur = i
			break
		}
	}
	if m.String() == "enter" {
		return a.menuRun(a.menu.cur)
	}
	return a, nil
}

// filterItems 是內容頁結果的右鍵篩選項目：「篩選等於此值」只在資料儲存格出現，「清除篩選」在已有條件時出現。
// 動作用開啟當下存下的欄名與原始值（不是畫面上的顯示字串）。
func (a App) filterItems(row, col int, head bool) []menuItem {
	if !a.barOn() || a.tv.content != loadDone {
		return nil
	}
	var out []menuItem
	if v, ok := a.res.val(row, col); ok && !head {
		name := a.res.cols[col]
		out = append(out, item("篩選等於此值", true, func(a App) (App, tea.Cmd) { return a.filterEqual(name, v) }))
	}
	if a.tv.where != "" {
		out = append(out, item("清除篩選", true, func(a App) (App, tea.Cmd) { return a.clearFilter() }))
	}
	return out
}
