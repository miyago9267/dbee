package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

const multiClickGap = 400 * time.Millisecond

// targetKey 辨識「同一個目標」：編輯區是相同的格，結果區是相同的列與欄（表頭 a=-1），其餘是 kind 加索引。
type targetKey struct {
	kind regionKind
	a, b int
}

type clickState struct {
	key targetKey
	btn tea.MouseButton
	at  time.Time
	n   int
}

// guard 在讓圖層改變的左鍵 press 之後，吞掉短時間內同一格的 press，避免連點穿透到新出現的元件。
type guard struct {
	x, y  int
	until time.Time
}

func (a App) clock() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
}

func (a App) targetKey(r region, mo tea.Mouse) targetKey {
	switch r.kind {
	case regNone:
		return targetKey{}
	case regEditor:
		return targetKey{r.kind, mo.X, mo.Y}
	case regResGrid:
		if a.tv != nil && a.tv.page == pageStruct {
			if !a.structShown() {
				return targetKey{r.kind, -2, 0}
			}
			line, col, ok := a.tv.sv.at(mo.X-r.r.x, mo.Y-r.r.y, r.r.w, r.r.h)
			switch {
			case !ok:
				return targetKey{r.kind, -2, 0}
			case a.tv.sv.lns[line].row < 0:
				return targetKey{r.kind, -1, col}
			}
			return targetKey{r.kind, line, col}
		}
		row, col, head, ok := a.res.at(mo.X-r.r.x, mo.Y-r.r.y)
		switch {
		case !ok:
			return targetKey{r.kind, -2, 0}
		case head:
			return targetKey{r.kind, -1, col}
		}
		return targetKey{r.kind, row, col}
	}
	return targetKey{r.kind, r.idx, 0}
}

// harmful 是重複執行會有害的目標：連線列、資料庫列、工具列「執行」。
func (a App) harmful(r region) bool {
	switch r.kind {
	case regConnRow:
		return true
	case regTreeRow:
		return r.idx < len(a.tree) && a.tree[r.idx].table == ""
	case regToolbar:
		return tbKind(r.idx) == tbRun
	case regConfirmYes, regResTab:
		return true
	}
	return false
}

// press 處理左鍵 press：先過穿透保護，再算多擊次數，最後依命中目標派發。
func (a App) press(m tea.MouseMsg) (tea.Model, tea.Cmd) {
	mo, now := m.Mouse(), a.clock()
	if now.Before(a.guard.until) && mo.X == a.guard.x && mo.Y == a.guard.y {
		return a, nil
	}
	r, ok := a.hit(mo.X, mo.Y)
	key, n := a.targetKey(r, mo), 1
	if c := a.clicks; ok && key.kind != regNone && c.key == key && c.btn == mo.Button && now.Sub(c.at) <= multiClickGap && c.n < 3 {
		n = c.n + 1
	}
	a.clicks, a.drag = clickState{key, mo.Button, now, n}, dragIdle
	before, menuOpen := a.ov.kind, a.menu.open
	var cmd tea.Cmd
	changed := false
	if n < 2 || !a.harmful(r) {
		var model tea.Model
		model, cmd, changed = a.dispatchPress(r, m, n)
		a = model.(App)
	}
	if changed || a.ov.kind != before || a.menu.open != menuOpen {
		a.guard = guard{mo.X, mo.Y, now.Add(multiClickGap)}
	}
	return a, cmd
}

// dispatchPress 回傳 changed=true 表示這一下讓圖層改變（連線、切庫、執行等），呼叫端據此立 guard。
func (a App) dispatchPress(r region, m tea.MouseMsg, n int) (App, tea.Cmd, bool) {
	var model tea.Model
	var cmd tea.Cmd
	switch r.kind {
	case regToolbar:
		switch tbKind(r.idx) {
		case tbRun:
			model, cmd = a.execute()
		case tbHist:
			a.openHistory()
			return a, nil, false
		case tbConn:
			a.openConns()
			return a, nil, false
		case tbCancel:
			if a.running {
				a.cancelRun()
			}
			return a, nil, false
		default:
			return a, nil, false
		}
	case regConnRow:
		a.setFocus(paneConns)
		a.connList.cur = r.idx
		if r.idx == a.active {
			a.dropPendingConnect()
			return a, nil, false
		}
		model, cmd = a.connect()
	case regTreeRow:
		a.setFocus(paneTree)
		a.treeList.cur = r.idx
		if it := a.tree[r.idx]; it.table != "" && n < 2 {
			a.toggleExpand(it.table)
			return a, nil, false
		}
		model, cmd = a.openTreeItem()
	case regTreeCol:
		a.setFocus(paneTree)
		return a, nil, false
	case regResTab:
		a.setFocus(paneResult)
		model, cmd = a.tvSwitch(tablePage(r.idx))
	case regResPage:
		a.setFocus(paneResult)
		a.blurBar(false)
		model, cmd = a.tvPage(2*r.idx - 1)
	case regResBar:
		a.setFocus(paneResult)
		if r.idx == 1 {
			var c tea.Cmd
			a, c = a.clearFilter()
			return a, c, c != nil
		}
		bar, _ := a.resRects()
		a.focusBar(inputAt(a.tv.bar, a.tv.barCur, max(bar.w-barLabelW-barTailW, 1), m.Mouse().X-bar.x-barLabelW))
		return a, nil, false
	case regResGrid:
		mo := m.Mouse()
		a.setFocus(paneResult)
		a.blurBar(false)
		if a.tv != nil && a.tv.page == pageStruct {
			if a.structShown() {
				a = a.structPress(r, mo, n)
			}
			return a, nil, false
		}
		if a.gridIdle() {
			return a, nil, false
		}
		row, col, head, ok := a.res.at(mo.X-r.r.x, mo.Y-r.r.y)
		if ok && head && a.barOn() {
			model, cmd = a.tvSort(col)
			return model.(App), cmd, cmd != nil
		}
		if ok && head {
			a.res.sortBy(col)
		} else if ok {
			a.res.cr, a.res.cc = row, col
			a.res.reveal()
			if c, ok := a.res.cell(); ok && n == 2 {
				a.ov = overlay{kind: ovCell, text: prettyJSON(c)}
			}
		}
		return a, nil, false
	case regEditor, regPane:
		if r.kind != regEditor {
			model, cmd = a.mouse(m)
			break
		}
		a.drag = dragEditor
		model, cmd = a.mouse(m)
		a = model.(App)
		if l, _ := a.layout(); n >= 2 {
			mo := m.Mouse()
			x, y := mo.X-l.edit.x-1, mo.Y-l.edit.y-1
			if n == 2 {
				a.ed.SelectWord(x, y)
			} else {
				a.ed.SelectLine(x, y)
			}
			model = a
		}
	case regConfirmYes:
		if a.clock().Sub(a.ov.openedAt) < multiClickGap {
			return a, nil, false
		}
		stmts := a.ov.stmts
		a.ov = overlay{}
		model, cmd = a.start(stmts)
	case regMenuItem:
		var cmd tea.Cmd
		a, cmd = a.menuRun(r.idx)
		return a, cmd, false
	case regMenuBox:
		return a, nil, false
	case regConfirmNo, regOutside:
		if a.menu.open {
			a.menu = menu{}
			return a, nil, false
		}
		if a.ov.kind == ovConfirm {
			a.setStatus("已取消執行", false)
		}
		a.ov = overlay{}
		return a, nil, false
	case regHistRow:
		a.ov.hcur = r.idx
		a.pickHistory()
		return a, nil, false
	case regConnPickRow:
		a.ov.hcur = r.idx
		model, cmd = a.pickConn()
	case regDivV, regDivH:
		l, _ := a.layout()
		a.drag, a.dragOff = dragResizeV, m.Mouse().X-l.conns.w
		if r.kind == regDivH {
			a.drag, a.dragOff = dragResizeH, m.Mouse().Y-l.res.y
		}
		return a, nil, false
	default:
		return a, nil, false
	}
	return model.(App), cmd, cmd != nil
}
