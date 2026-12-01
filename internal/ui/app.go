// Package ui 組合各元件成完整畫面。
package ui

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/miyago9267/dbee/internal/config"
	"github.com/miyago9267/dbee/internal/db"
	"github.com/miyago9267/dbee/internal/editor"
	"github.com/miyago9267/dbee/internal/history"
	"github.com/miyago9267/dbee/internal/sqlparse"
)

const rowLimit = 1000

type pane int

const (
	paneConns pane = iota
	paneTree
	paneEditor
	paneResult
)

type treeItem struct{ db, table string }

// App 是頂層 Bubble Tea model。
type App struct {
	w, h  int
	focus pane

	conns         []config.Connection
	connList      list
	active        int
	connSeq       int
	connWait      bool
	sess          db.Session
	schema        *db.Schema
	tree          []treeItem
	treeList      list
	expanded      map[string]bool // 展開欄位的資料表；唯讀共用，改動時整份複製
	treeCollapsed bool            // 使用中資料庫收合：隱藏它底下的資料表與欄位列；只放記憶體
	tv            *tableView      // 從左欄開表的分頁狀態；nil 表示一般結果畫面。改動時複製一份
	openSeq       int
	cat           *catalog

	ed   editor.Model
	res  resultView
	ov   overlay
	menu menu

	status    string
	statusErr bool
	running   bool
	cancel    context.CancelFunc

	histPath, bufPath string

	now    func() time.Time // 測試注入；nil 用 time.Now
	clicks clickState
	guard  guard
	drag   dragState
	hover  hoverKey
	reload bool // 右鍵選單觸發的 schema 重載，完成後要更新狀態列

	uiPath               string
	leftRatio, editRatio float64
	dragOff              int
	dragDirty            bool
}

type dragState int

const (
	dragIdle dragState = iota
	dragEditor
	dragResizeV
	dragResizeH
)

// hoverKey 是滑鼠游標停留的元件（無按鍵 motion 才更新）。
type hoverKey struct {
	kind regionKind
	idx  int
}

type connectedMsg struct {
	seq  int
	idx  int
	sess db.Session
	err  error
}

type schemaMsg struct {
	sess db.Session
	sc   *db.Schema
	used string
	err  error
}

type execDoneMsg struct {
	sess      db.Session
	previewID int // 開表預覽的開表編號；0 表示一般執行
	n, total  int
	res       *db.Result
	err       error
	wrote     bool
	reset     bool
	stopped   bool
	txFailed  bool
}

// New 建立 App：讀連線檔（不存在時從 nvim-dbee 匯入）並還原編輯區。
func New() App {
	a := App{active: -1, cat: &catalog{}, ed: editor.New(),
		histPath: history.DefaultPath(), bufPath: filepath.Join(config.StateDir(), "buffer.sql"),
		uiPath: filepath.Join(config.StateDir(), "ui.json")}
	a.leftRatio, a.editRatio = loadUI(a.uiPath)
	a.ed.SetCompletionSource(a.cat.complete)
	a.ed.Blur()
	a.loadConns()
	if b, err := os.ReadFile(a.bufPath); err == nil {
		a.ed.SetValue(string(b))
	}
	return a
}

func nvimPersistence() string {
	base := os.Getenv("XDG_STATE_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "nvim", "dbee", "persistence.json")
}

func (a *App) loadConns() {
	path := config.DefaultPath()
	var parts []string
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		if _, err := os.Stat(nvimPersistence()); err != nil {
			a.setStatus(fmt.Sprintf("找不到連線檔 %s，請建立後重開", path), true)
			return
		}
		n, err := config.ImportDbee(nvimPersistence(), path)
		if err != nil {
			a.setStatus("匯入 nvim-dbee 連線失敗："+err.Error(), true)
			return
		}
		parts = append(parts, fmt.Sprintf("已從 nvim-dbee 匯入 %d 筆連線", n))
	}
	conns, warns, err := config.Load(path)
	if err != nil {
		a.setStatus(err.Error(), true)
		return
	}
	a.conns = conns
	parts = append(parts, warns...)
	if len(parts) > 0 {
		a.setStatus(strings.Join(parts, "；"), len(warns) > 0)
	} else {
		a.setStatus("Enter 連線，Ctrl+R 執行，Ctrl+Q 離開", false)
	}
}

func (a *App) setStatus(s string, isErr bool) { a.status, a.statusErr = s, isErr }

// Init 實作 tea.Model。
func (a App) Init() tea.Cmd { return nil }

func (a *App) setFocus(p pane) {
	if p != paneResult {
		a.blurBar(true)
	}
	a.focus = p
	if p == paneEditor {
		a.ed.Focus()
	} else {
		a.ed.Blur()
	}
}

type layout struct{ conns, tree, edit, res rect }

func (a App) layout() (layout, bool) {
	if a.w < 50 || a.h < 14 {
		return layout{}, false
	}
	bh := a.h - 2
	lw := min(max(a.w/4, 26), 40)
	eh := min(max(bh*2/5, 5), bh-5)
	if a.leftRatio > 0 {
		lw = clamp(int(math.Round(a.leftRatio*float64(a.w))), 20, a.w-30)
	}
	if a.editRatio > 0 {
		eh = clamp(int(math.Round(a.editRatio*float64(bh))), 5, bh-5)
	}
	ch := min(max(bh/3, 5), bh-5)
	rw := a.w - lw
	return layout{rect{0, 1, lw, ch}, rect{0, 1 + ch, lw, bh - ch}, rect{lw, 1, rw, eh}, rect{lw, 1 + eh, rw, bh - eh}}, true
}

func (a *App) resize() {
	l, ok := a.layout()
	if !ok {
		return
	}
	a.ed.SetSize(l.edit.w-2, l.edit.h-2)
	a.res.w, a.res.h = l.res.w-2, l.res.h-2
	if a.res.isTable() {
		a.res.clamp()
	}
	if a.tv != nil {
		t := *a.tv
		t.sv.fix(l.res.w-2, l.res.h-2)
		a.tv = &t
	}
	a.connList.fix(l.conns.h - 2)
	a.treeFix()
}

// Update 實作 tea.Model。
func (a App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m, cmd := a.update(msg)
	if b, ok := m.(App); ok {
		b.syncRes()
		m = b
	}
	return m, cmd
}

func (a App) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = m.Width, m.Height
		a.resize()
		if a.drag >= dragResizeV {
			a.drag = dragIdle
			if a.dragDirty {
				a.dragDirty = false
				return a, saveUICmd(a.uiPath, a.leftRatio, a.editRatio)
			}
		}
	case uiSavedMsg:
		if m.err != nil {
			a.setStatus("儲存版面失敗："+m.err.Error(), true)
		}
	case tea.KeyPressMsg:
		return a.key(m)
	case tea.PasteMsg:
		if a.ov.kind == ovNone && !a.menu.open && a.focus == paneResult && a.tv != nil && a.tv.barFocus {
			t := *a.tv
			t.bar, t.barCur, _ = inputInsert([]rune(t.bar), min(t.barCur, len([]rune(t.bar))), m.Content)
			a.tv = &t
			return a, nil
		}
		if a.ov.kind == ovNone && !a.menu.open && a.focus == paneEditor {
			var cmd tea.Cmd
			a.ed, cmd = a.ed.Update(m)
			return a, cmd
		}
	case tea.MouseClickMsg, tea.MouseWheelMsg, tea.MouseMotionMsg, tea.MouseReleaseMsg:
		if _, ok := a.layout(); !ok {
			return a, nil
		}
		if c, ok := m.(tea.MouseClickMsg); ok {
			switch c.Button {
			case tea.MouseLeft:
				return a.press(c)
			case tea.MouseRight:
				return a.rightClick(c.Mouse())
			}
		}
		return a.mouse(m.(tea.MouseMsg))
	case connectedMsg:
		return a.connected(m)
	case schemaMsg:
		return a.schemaLoaded(m)
	case execDoneMsg:
		return a.execDone(m)
	case structMsg:
		return a.structLoaded(m)
	case countMsg:
		return a.countLoaded(m)
	}
	return a, nil
}

func (a App) quit() (tea.Model, tea.Cmd) {
	os.MkdirAll(filepath.Dir(a.bufPath), 0o700)
	if os.WriteFile(a.bufPath, []byte(a.ed.Value()), 0o600) == nil {
		os.Chmod(a.bufPath, 0o600)
	}
	if a.running && a.cancel != nil {
		a.cancel()
	} else if a.sess != nil {
		a.sess.Close()
	}
	return a, tea.Quit
}

func (a App) key(m tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	s := m.String()
	switch s {
	case "ctrl+q":
		return a.quit()
	case "esc":
		switch {
		case a.menu.open:
			a.menu = menu{}
		case a.ed.CompletionOpen():
			var cmd tea.Cmd
			a.ed, cmd = a.ed.Update(m)
			return a, cmd
		case a.running:
			a.cancelRun()
		case a.ov.kind != ovNone:
			a.ov = overlay{}
		default:
			a.blurBar(true)
		}
		return a, nil
	}
	if a.menu.open {
		return a.menuKey(m)
	}
	if a.ov.kind != ovNone {
		return a.overlayKey(m)
	}
	switch s {
	case "alt+1":
		if a.focus == paneConns {
			a.setFocus(paneTree)
		} else {
			a.setFocus(paneConns)
		}
		return a, nil
	case "alt+2":
		a.setFocus(paneEditor)
		return a, nil
	case "alt+3":
		a.setFocus(paneResult)
		return a, nil
	case "ctrl+r", "f5", "ctrl+enter":
		return a.execute()
	case "ctrl+p":
		a.openHistory()
		return a, nil
	}
	if a.focus == paneEditor {
		var cmd tea.Cmd
		a.ed, cmd = a.ed.Update(m)
		return a, cmd
	}
	if a.focus == paneResult && a.tv != nil && a.tv.barFocus {
		return a.barKey(m)
	}
	if s == "tab" || s == "shift+tab" {
		d := 1
		if s == "shift+tab" {
			d = 3
		}
		a.setFocus((a.focus + pane(d)) % 4)
		return a, nil
	}
	l, _ := a.layout()
	switch a.focus {
	case paneConns:
		switch s {
		case "up", "down":
			a.connList.move(map[string]int{"up": -1, "down": 1}[s], len(a.conns), l.conns.h-2)
		case "enter":
			return a.connect()
		}
	case paneTree:
		switch s {
		case "up", "down":
			d := map[string]int{"up": -1, "down": 1}[s]
			c := a.treeList.cur + d
			for c >= 0 && c < len(a.tree) && a.hidden(c) {
				c += d
			}
			if c >= 0 && c < len(a.tree) {
				a.treeList.cur = c
			}
			a.treeFix()
		case "enter":
			return a.openTreeItem()
		}
	case paneResult:
		if a.tv != nil {
			switch s {
			case "s":
				return a.tvSwitch(pageStruct)
			case "d":
				return a.tvSwitch(pageContent)
			case "/", "[", "]":
				if a.tv.page != pageContent {
					break
				}
				if s == "/" {
					a.focusBar(-1)
					return a, nil
				}
				return a.tvPage(map[string]int{"[": -1, "]": 1}[s])
			}
			if a.structShown() {
				return a.structKey(s)
			}
			if a.gridIdle() {
				return a, nil
			}
		}
		if a.res.key(s) {
			return a, nil
		}
		switch s {
		case "enter":
			if c, ok := a.res.cell(); ok {
				a.ov = overlay{kind: ovCell, text: prettyJSON(c)}
			}
		case "c":
			if c, ok := a.res.cell(); ok {
				return a.copied(c, "儲存格")
			}
		case "C":
			if a.res.isTable() {
				return a.copied(a.res.csv(), "全部結果（CSV）")
			}
		case "J":
			if a.res.isTable() {
				return a.copied(a.res.json(), "全部結果（JSON）")
			}
		}
	}
	return a, nil
}

func (a *App) cancelRun() {
	a.cancel()
	a.setStatus("取消中…", false)
}

func (a App) copied(s, what string) (tea.Model, tea.Cmd) {
	a.setStatus("已複製"+what, false)
	return a, tea.SetClipboard(s)
}

func (a App) overlayKey(m tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	s := m.String()
	switch a.ov.kind {
	case ovConfirm:
		stmts := a.ov.stmts
		a.ov = overlay{}
		if s == "y" || s == "Y" {
			return a.start(stmts)
		}
		a.setStatus("已取消執行", false)
	case ovCell:
		switch s {
		case "enter":
			a.ov = overlay{}
		case "up":
			a.ov.top--
		case "down":
			a.ov.top++
		case "pgup":
			a.ov.top -= 10
		case "pgdown":
			a.ov.top += 10
		}
	case ovHistory:
		switch s {
		case "up":
			a.ov.hcur = max(a.ov.hcur-1, 0)
		case "down":
			a.ov.hcur = min(a.ov.hcur+1, max(len(a.ov.match)-1, 0))
		case "enter":
			a.pickHistory()
		case "backspace":
			if r := []rune(a.ov.query); len(r) > 0 {
				a.ov.query = string(r[:len(r)-1])
				a.ov.refilter()
			}
		default:
			if m.Text != "" {
				a.ov.query += m.Text
				a.ov.refilter()
			}
		}
	case ovConns:
		switch s {
		case "up":
			a.ov.hcur = max(a.ov.hcur-1, 0)
		case "down":
			a.ov.hcur = min(a.ov.hcur+1, max(len(a.ov.picks)-1, 0))
		case "enter":
			return a.pickConn()
		}
	}
	return a, nil
}

func (a *App) openHistory() {
	h, _ := history.Load(a.histPath, 500)
	a.ov = overlay{kind: ovHistory, hist: h}
	a.ov.refilter()
}

func (a *App) openConns() {
	a.ov = overlay{kind: ovConns, hcur: a.connList.cur}
	for i, c := range a.conns {
		a.ov.picks = append(a.ov.picks, pick{c.Name, c.Prod, i == a.active})
	}
}

func (a *App) pickHistory() {
	if e, ok := a.ov.selected(); ok {
		a.insertHistory(e.SQL)
		a.setFocus(paneEditor)
	}
	a.ov = overlay{}
}

// pickConn 等同在左欄單擊所選連線：使用中的連線只關閉視窗、不重連。
func (a App) pickConn() (tea.Model, tea.Cmd) {
	i := a.ov.hcur
	a.ov = overlay{}
	if i >= len(a.conns) {
		return a, nil
	}
	a.setFocus(paneConns)
	a.connList.cur = i
	if l, ok := a.layout(); ok {
		a.connList.fix(l.conns.h - 2)
	}
	if i == a.active {
		a.dropPendingConnect()
		return a, nil
	}
	return a.connect()
}

// insertHistory 把歷史語句放回編輯區：空的直接放；否則插在游標所在語句那一行之後，前後各空一行，游標移到新語句。
func (a *App) insertHistory(q string) {
	q = strings.TrimSpace(q)
	text := a.ed.Value()
	if strings.TrimSpace(text) == "" {
		a.ed.SetValue(q)
		return
	}
	end, d := len(text), sqlparse.MySQL
	if a.sess != nil {
		d = a.sess.Dialect()
	}
	if sp, ok := sqlparse.StatementAt(text, a.ed.CursorOffset(), d); ok {
		end = sp.End
		if text[end-1] != ';' {
			// 沒有分號的語句會和後面插入的語句併成一句
			a.ed.SetCursorOffset(end)
			a.ed.InsertText(";")
			text, end = a.ed.Value(), end+1
		}
	}
	if i := strings.IndexByte(text[end:], '\n'); i >= 0 {
		end += i
	} else {
		end = len(text)
	}
	ins := "\n\n" + q
	if strings.TrimSpace(text[end:]) != "" {
		if !strings.HasSuffix(q, ";") {
			ins += ";"
		}
		ins += "\n"
	}
	a.ed.SetCursorOffset(end)
	a.ed.InsertText(ins)
	a.ed.SetCursorOffset(end + 2)
}

func (a App) mouse(m tea.MouseMsg) (tea.Model, tea.Cmd) {
	l, ok := a.layout()
	if !ok {
		return a, nil
	}
	mo := m.Mouse()
	if a.ov.kind != ovNone {
		a.drag = dragIdle
		if _, ok := m.(tea.MouseWheelMsg); ok && a.overlayRect().has(mo.X, mo.Y) {
			a.overlayWheel(mo)
		}
		return a, nil
	}
	if a.menu.open {
		if _, ok := m.(tea.MouseMotionMsg); ok && mo.Button == tea.MouseNone {
			if r, ok := a.hit(mo.X, mo.Y); ok && r.kind == regMenuItem && a.menu.items[r.idx].enabled {
				a.menu.cur = r.idx
			}
		}
		return a, nil
	}
	_, isMotion := m.(tea.MouseMotionMsg)
	_, isRelease := m.(tea.MouseReleaseMsg)
	if isMotion && mo.Button == tea.MouseNone {
		h := hoverKey{}
		if r, ok := a.hit(mo.X, mo.Y); ok {
			h = hoverKey{r.kind, r.idx}
		}
		a.hover = h
		return a, nil
	}
	if isMotion || isRelease {
		switch {
		case a.drag == dragEditor:
			if isRelease {
				a.drag = dragIdle
			}
			return a.toEditor(m, l)
		case a.drag >= dragResizeV && mo.Button == tea.MouseLeft:
			if isRelease {
				save := a.dragDirty
				a.drag, a.dragDirty = dragIdle, false
				if save {
					return a, saveUICmd(a.uiPath, a.leftRatio, a.editRatio)
				}
				return a, nil
			}
			a.dragDirty = a.resizeTo(mo.X, mo.Y) || a.dragDirty
		}
		return a, nil
	}
	panes := []struct {
		p pane
		r rect
	}{{paneConns, l.conns}, {paneTree, l.tree}, {paneEditor, l.edit}, {paneResult, l.res}}
	_, isClick := m.(tea.MouseClickMsg)
	_, isWheel := m.(tea.MouseWheelMsg)
	for _, p := range panes {
		if !p.r.has(mo.X, mo.Y) {
			continue
		}
		if isClick {
			a.setFocus(p.p)
		}
		switch p.p {
		case paneEditor:
			return a.toEditor(m, l)
		case paneResult:
			if isWheel && a.tv != nil && a.gridIdle() {
				break
			}
			if isWheel && a.structShown() {
				w, h := a.tvGrid()
				t := *a.tv
				if dx := wheelH(mo); dx == 0 {
					t.sv.scroll(wheelDelta(mo), 0, w, h)
				} else {
					t.sv.scroll(0, dx, w, h)
				}
				a.tv = &t
				break
			}
			if isWheel {
				dx := wheelH(mo)
				if dx == 0 {
					a.res.scroll(wheelDelta(mo), 0)
				} else {
					a.res.scroll(0, dx)
				}
			}
		case paneConns, paneTree:
			lst, n := &a.connList, len(a.conns)
			if p.p == paneTree {
				lst, n = &a.treeList, a.totalRows()
			}
			if isWheel {
				lst.top = min(max(lst.top+wheelDelta(mo), 0), max(n-(p.r.h-2), 0))
			}
		}
		break
	}
	return a, nil
}

// overlayWheel 處理滾輪：儲存格視窗捲動內容（在這裡 clamp），清單類視窗每刻度移動三列。
func (a *App) overlayWheel(mo tea.Mouse) {
	d, o := wheelDelta(mo), &a.ov
	switch o.kind {
	case ovCell:
		o.top = min(max(o.top+d, 0), o.cellMaxTop(a.w, a.h-2))
	case ovHistory:
		o.hcur = min(max(o.hcur+d, 0), max(len(o.match)-1, 0))
	case ovConns:
		o.hcur = min(max(o.hcur+d, 0), max(len(o.picks)-1, 0))
	}
}

// toEditor 把滑鼠訊息換成編輯區內的相對座標後轉送給編輯器（座標可以在編輯區外）。
func (a App) toEditor(m tea.MouseMsg, l layout) (tea.Model, tea.Cmd) {
	mo := m.Mouse()
	mo.X, mo.Y = mo.X-l.edit.x-1, mo.Y-l.edit.y-1
	var fwd tea.Msg
	switch m.(type) {
	case tea.MouseClickMsg:
		fwd = tea.MouseClickMsg(mo)
	case tea.MouseWheelMsg:
		fwd = tea.MouseWheelMsg(mo)
	case tea.MouseMotionMsg:
		fwd = tea.MouseMotionMsg(mo)
	default:
		fwd = tea.MouseReleaseMsg(mo)
	}
	var cmd tea.Cmd
	a.ed, cmd = a.ed.Update(fwd)
	return a, cmd
}

func wheelDelta(m tea.Mouse) int {
	switch m.Button {
	case tea.MouseWheelUp:
		return -3
	case tea.MouseWheelDown:
		return 3
	}
	return 0
}

// wheelH 是水平捲動的刻度：Wheel Left/Right，或 Shift+滾輪上下。
func wheelH(m tea.Mouse) int {
	shift := m.Mod&tea.ModShift != 0
	switch {
	case m.Button == tea.MouseWheelLeft, shift && m.Button == tea.MouseWheelUp:
		return -1
	case m.Button == tea.MouseWheelRight, shift && m.Button == tea.MouseWheelDown:
		return 1
	}
	return 0
}

// dropPendingConnect 讓進行中的連線作廢：最後一下點的是使用中連線時，不能被前一下的結果蓋掉。
func (a *App) dropPendingConnect() {
	if !a.connWait {
		return
	}
	a.connSeq++
	a.connWait = false
	a.setStatus("已連線："+a.conns[a.active].Name, false)
}

func (a App) connect() (tea.Model, tea.Cmd) {
	if a.running {
		a.setStatus("查詢執行中，先按 Esc 取消", true)
		return a, nil
	}
	if a.connList.cur >= len(a.conns) {
		return a, nil
	}
	a.connSeq++
	a.connWait = true
	idx, c, seq := a.connList.cur, a.conns[a.connList.cur], a.connSeq
	a.setStatus("連線中："+c.Name+"…", false)
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		s, err := db.Open(ctx, c)
		if err != nil {
			err = errors.New(db.Sanitize(err.Error(), c))
		}
		return connectedMsg{seq, idx, s, err}
	}
}

func (a App) connected(m connectedMsg) (tea.Model, tea.Cmd) {
	if m.seq == a.connSeq {
		a.connWait = false
	}
	if m.err != nil {
		if m.seq == a.connSeq {
			a.setStatus("連線失敗："+m.err.Error(), true)
		}
		return a, nil
	}
	if m.seq != a.connSeq || a.running {
		go m.sess.Close()
		return a, nil
	}
	if a.sess != nil {
		a.sess.Close()
	}
	a.sess, a.active, a.schema, a.tree, a.expanded = m.sess, m.idx, nil, nil, nil
	a.tv, a.treeCollapsed = nil, false
	a.cat.set(nil, m.sess.Dialect())
	a.ed.SetDialect(m.sess.Dialect())
	a.setStatus("已連線："+a.conns[m.idx].Name+"，載入 schema…", false)
	return a, loadSchema(m.sess, "")
}

func loadSchema(s db.Session, use string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if use != "" {
			if err := s.UseDatabase(ctx, use); err != nil {
				return schemaMsg{sess: s, err: err}
			}
		}
		sc, err := s.Schema(ctx)
		return schemaMsg{sess: s, sc: sc, used: use, err: err}
	}
}

func (a App) schemaLoaded(m schemaMsg) (tea.Model, tea.Cmd) {
	if m.sess != a.sess {
		return a, nil
	}
	reload := a.reload
	a.reload = false
	if m.err != nil {
		a.setStatus("載入 schema 失敗："+db.Sanitize(m.err.Error(), a.conns[a.active]), true)
		return a, nil
	}
	first := a.schema == nil
	if first || m.used != "" || a.schema.Current != m.sc.Current {
		a.treeCollapsed = false
	}
	if a.tv != nil {
		if _, ok := m.sc.Tables[a.tv.table]; !ok || m.used != "" || first || a.schema.Current != m.sc.Current {
			a.tv = nil
		}
	}
	a.schema = m.sc
	a.cat.set(m.sc, a.sess.Dialect())
	a.tree = a.tree[:0]
	for _, d := range m.sc.Databases {
		a.tree = append(a.tree, treeItem{db: d})
		if d != m.sc.Current {
			continue
		}
		a.treeList.cur = len(a.tree) - 1
		names := make([]string, 0, len(m.sc.Tables))
		for t := range m.sc.Tables {
			names = append(names, t)
		}
		sort.Strings(names)
		for _, t := range names {
			a.tree = append(a.tree, treeItem{db: d, table: t})
		}
	}
	a.pruneExpanded()
	a.treeList.top = 0
	a.treeFix()
	msg := fmt.Sprintf("已連線：%s（%s，%d 張表）", a.conns[a.active].Name, m.sc.Current, len(m.sc.Tables))
	if m.used != "" {
		msg = "已切換到 " + m.used
	}
	if reload {
		msg, first = "已重新載入 schema："+m.sc.Current, true
	}
	if first || m.used != "" {
		a.setStatus(msg, false)
	}
	return a, nil
}

func (a App) openTreeItem() (tea.Model, tea.Cmd) {
	if a.sess == nil || a.treeList.cur >= len(a.tree) {
		return a, nil
	}
	it := a.tree[a.treeList.cur]
	if it.table != "" {
		return a.openTable(it.table, pageContent)
	}
	if a.schema != nil && it.db == a.schema.Current {
		a.toggleCollapse()
		return a, nil
	}
	if a.running {
		a.setStatus("查詢執行中，先按 Esc 取消", true)
		return a, nil
	}
	a.setStatus("切換到 "+it.db+"…", false)
	return a, loadSchema(a.sess, it.db)
}

func quoteIdent(s string, d sqlparse.Dialect) string {
	if d == sqlparse.Postgres {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return "`" + strings.ReplaceAll(s, "`", "``") + "`"
}

func quoteTable(t string, d sqlparse.Dialect) string {
	if d == sqlparse.Postgres {
		parts := strings.Split(t, ".")
		for i, p := range parts {
			parts[i] = `"` + strings.ReplaceAll(p, `"`, `""`) + `"`
		}
		return strings.Join(parts, ".")
	}
	return "`" + strings.ReplaceAll(t, "`", "``") + "`"
}

func (a App) execute() (tea.Model, tea.Cmd) {
	if a.sess == nil {
		a.setStatus("尚未連線：在左欄的連線上按 Enter", true)
		return a, nil
	}
	if a.running {
		a.setStatus("查詢執行中，Esc 可取消", true)
		return a, nil
	}
	if a.ed.CompletionOpen() {
		a.ed, _ = a.ed.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	}
	d, text := a.sess.Dialect(), a.ed.Value()
	var stmts []string
	if s, e, ok := a.ed.SelectedSpan(); ok {
		sel := text[s:e]
		for _, sp := range sqlparse.Split(sel, d) {
			stmts = append(stmts, sel[sp.Start:sp.End])
		}
	} else if sp, ok := sqlparse.StatementAt(text, a.ed.CursorOffset(), d); ok {
		stmts = []string{text[sp.Start:sp.End]}
	}
	if len(stmts) == 0 {
		a.setStatus("游標處沒有可執行的語句", true)
		return a, nil
	}
	if c := a.conns[a.active]; c.Prod {
		for _, s := range stmts {
			if !sqlparse.IsReadOnly(s) {
				a.ov = overlay{kind: ovConfirm, stmts: stmts, conn: c.Name, openedAt: a.clock()}
				return a, nil
			}
		}
	}
	return a.start(stmts)
}

func (a App) start(stmts []string) (tea.Model, tea.Cmd) { return a.startID(stmts, 0, rowLimit) }

// startID 執行語句；previewID 非 0 表示內容頁的自動查詢（頁查詢編號），不寫歷史；limit 是 Exec 的列數上限。
func (a App) startID(stmts []string, previewID, limit int) (tea.Model, tea.Cmd) {
	if a.running {
		a.setStatus("查詢執行中，Esc 可取消", true)
		return a, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel, a.running = cancel, true
	a.setStatus("執行中…（Esc 取消）", false)
	sess, c, hp := a.sess, a.conns[a.active], a.histPath
	return a, func() tea.Msg {
		defer cancel()
		out := execDoneMsg{sess: sess, total: len(stmts), previewID: previewID}
		for _, q := range stmts {
			r, err := sess.Exec(ctx, q, limit)
			e := history.Entry{Time: time.Now(), ConnID: c.ID, SQL: q, OK: err == nil}
			if err != nil {
				e.Error = db.Sanitize(err.Error(), c)
				out.err = errors.New(e.Error)
				if errors.Is(err, context.Canceled) {
					out.err = context.Canceled
				}
				out.reset = out.reset || errors.Is(err, db.ErrSessionReset)
				out.txFailed = errors.Is(err, db.ErrTxAborted)
			} else {
				e.DurationMS, e.Rows = r.Duration.Milliseconds(), int64(len(r.Rows))
				if !r.IsQuery {
					e.Rows = r.RowsAffected
				}
				out.reset = out.reset || r.SessionReset
			}
			if previewID == 0 {
				history.Append(hp, e)
			}
			if err != nil {
				break
			}
			out.n++
			out.res = r
			out.wrote = out.wrote || !sqlparse.IsReadOnly(q)
			if r.SessionReset {
				// 連線已重建，交易與 SET 都沒了；繼續跑後面的語句會變成 autocommit
				out.stopped = true
				break
			}
		}
		return out
	}
}

func (a App) execDone(m execDoneMsg) (tea.Model, tea.Cmd) {
	a.running, a.cancel = false, nil
	var req *pageReq
	var cmd tea.Cmd
	if a.tv != nil {
		if m.previewID != 0 && m.previewID == a.tv.qid {
			t := *a.tv
			t.content = loadDone
			req, t.req = t.req, nil
			if req != nil && m.err == nil && m.res != nil {
				t.where, t.pageNo, t.sortCol, t.sortDir = req.where, max(req.pageNo, 1), req.sortCol, req.sortDir
				if len(m.res.Rows) > rowLimit {
					t.hasNext, m.res.Rows = true, m.res.Rows[:rowLimit]
				} else {
					t.hasNext = false
				}
				if req.recount {
					t.barFocus = false
					t.cid, t.totalSt = a.nextSeq(), totalUnknown
					cmd = countRows(m.sess, t.cid, t.table, t.where)
				}
			}
			a.tv = &t
		} else {
			a.tv = nil
		}
	}
	if a.menu.onRes {
		a.menu = menu{}
	}
	parts := []string{fmt.Sprintf("共跑 %d 句", m.n)}
	if req != nil {
		parts[0] = fmt.Sprintf("第 %d 頁", max(req.pageNo, 1))
	}
	if m.res != nil {
		if m.res.IsQuery {
			a.res.setTable(m.res)
			if a.tv != nil && req != nil && m.err == nil && a.tv.sortDir != sortNone {
				for i, c := range m.res.Columns {
					if c == a.tv.sortCol {
						a.res.sortCol, a.res.sortDir = i, a.tv.sortDir
					}
				}
			}
			parts = append(parts, fmt.Sprintf("%d 筆", len(m.res.Rows)))
			if m.res.Truncated {
				parts = append(parts, fmt.Sprintf("只顯示前 %d 筆", rowLimit))
			}
		} else {
			a.res.setText(fmt.Sprintf("影響 %d 筆", m.res.RowsAffected), false)
			parts = append(parts, fmt.Sprintf("影響 %d 筆", m.res.RowsAffected))
		}
		parts = append(parts, m.res.Duration.Round(time.Millisecond).String())
	}
	if m.err != nil {
		text := "錯誤：" + m.err.Error()
		if errors.Is(m.err, context.Canceled) {
			text = "查詢已取消"
		}
		a.res.setText(text, true)
		parts = append(parts, fmt.Sprintf("第 %d 句失敗", m.n+1))
	}
	if m.stopped {
		parts = append(parts, "批次已中止")
	}
	if m.reset {
		parts = append(parts, "session 已重置，SET 與交易狀態已清除")
	}
	if m.txFailed {
		parts = append(parts, "交易已 aborted，請執行 ROLLBACK")
	}
	if req != nil && a.tv != nil && a.tv.pkKnown && len(a.tv.pk) == 0 {
		parts = append(parts, "沒有主鍵，翻頁順序可能不穩定")
	}
	a.setStatus(strings.Join(parts, "｜"), m.err != nil)
	a.res.reveal()
	if m.wrote && m.sess == a.sess {
		return a, tea.Batch(cmd, loadSchema(m.sess, ""))
	}
	return a, cmd
}
