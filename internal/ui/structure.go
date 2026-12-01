package ui

import (
	"context"
	"errors"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/miyago9267/dbee/internal/config"
	"github.com/miyago9267/dbee/internal/db"
)

type tablePage int

const (
	pageContent tablePage = iota
	pageStruct
)

type loadState int

const (
	loadNone loadState = iota
	loadBusy
	loadDone
)

type totalState int

const (
	totalUnknown totalState = iota
	totalKnown
	totalFailed
)

// pageReq 是送出但尚未成功的內容頁狀態：查詢成功才併回 tableView 的已套用狀態。
// recount 為 true 時（開表、套用或清除篩選）成功後換新 cid 並重算總數。
type pageReq struct {
	where   string
	pageNo  int
	sortCol string
	sortDir sortDir
	recount bool
}

// tableView 是從左欄開啟的一張資料表：結果區上框顯示分頁列的期間存在。
// id 是開表編號（structMsg）、qid 是頁查詢編號（execDoneMsg.previewID）、cid 是計數編號（countMsg）。
// where、pageNo、sortCol／sortDir 是已套用狀態；pageNo 為 0 視同 1；bar 與 barFocus 給輸入列。
type tableView struct {
	id, qid, cid int
	table        string
	page         tablePage
	content      loadState
	stLoad       loadState
	err          string
	sv           structView

	where    string
	bar      string
	barCur   int
	barFocus bool
	pageNo   int
	sortCol  string
	sortDir  sortDir
	total    int64
	totalSt  totalState
	hasNext  bool
	pk       []string
	pkKnown  bool
	req      *pageReq
}

// pageOf 回傳目前頁碼（1 起算）。
func (t tableView) pageOf() int { return max(t.pageNo, 1) }

type structMsg struct {
	id  int
	st  *db.TableStructure
	err error
}

// loadStructure 非同步取結構；逾時由 db.Session.Structure 自己處理，錯誤再遮蔽一次。
func loadStructure(s db.Session, c config.Connection, id int, table string) tea.Cmd {
	return func() tea.Msg {
		st, err := s.Structure(context.Background(), table)
		if err != nil {
			err = errors.New(db.Sanitize(err.Error(), c))
		}
		return structMsg{id, st, err}
	}
}

// openTable 從左欄開表：每次開表換新編號，舊的非同步結果因編號不符被丟棄。
func (a App) openTable(t string, p tablePage) (tea.Model, tea.Cmd) {
	if a.sess == nil {
		a.setStatus("尚未連線：在左欄的連線上按 Enter", true)
		return a, nil
	}
	if p == pageContent && a.running {
		a.setStatus("查詢執行中，Esc 可取消", true)
		return a, nil
	}
	tv := &tableView{id: a.nextSeq(), qid: a.nextSeq(), cid: a.nextSeq(), table: t, page: p, pageNo: 1, stLoad: loadBusy}
	if p == pageContent {
		tv.content = loadBusy
	}
	a.tv = tv
	return a, loadStructure(a.sess, a.conns[a.active], tv.id, t)
}

func (a *App) nextSeq() int {
	a.openSeq++
	return a.openSeq
}

// tvSwitch 切換分頁；各頁第一次切到才載入，之後用快取。
func (a App) tvSwitch(p tablePage) (tea.Model, tea.Cmd) {
	if a.tv == nil || a.tv.page == p {
		return a, nil
	}
	t := *a.tv
	t.page = p
	switch {
	case p == pageStruct && t.stLoad == loadNone && a.sess != nil:
		t.stLoad = loadBusy
		a.tv = &t
		return a, loadStructure(a.sess, a.conns[a.active], t.id, t.table)
	case p == pageContent && t.content == loadNone && a.sess != nil:
		if a.running {
			a.setStatus("查詢執行中，Esc 可取消", true)
			return a, nil
		}
		t.content = loadBusy
		if t.stLoad == loadNone {
			t.stLoad = loadBusy
			a.tv = &t
			return a, loadStructure(a.sess, a.conns[a.active], t.id, t.table)
		}
		a.tv = &t
		if t.stLoad == loadBusy {
			return a, nil // structMsg 回來後才送頁查詢
		}
		return a.startPage(pageReq{pageNo: 1, recount: true})
	}
	a.tv = &t
	return a, nil
}

func (a App) structLoaded(m structMsg) (tea.Model, tea.Cmd) {
	if a.tv == nil || m.id != a.tv.id {
		return a, nil
	}
	t := *a.tv
	t.stLoad = loadDone
	waiting := t.content == loadBusy && !t.pkKnown
	t.pkKnown, t.pk = true, nil
	if m.err != nil {
		t.err = "錯誤：" + m.err.Error()
		a.setStatus("取得結構失敗："+m.err.Error(), true)
	} else {
		t.sv = newStructView(m.st)
		if m.st != nil {
			for _, c := range m.st.Columns {
				if c.Key == "PRI" {
					t.pk = append(t.pk, c.Name)
				}
			}
		}
		a.setStatus("已載入結構："+t.table, false)
	}
	a.tv = &t
	if waiting && !a.running {
		return a.startPage(pageReq{pageNo: 1, recount: true})
	}
	return a, nil
}

// startPage 以 r 組出內容頁查詢並送出；a.tv 的已套用狀態要等查詢成功才由 execDone 換成 r。
// 主鍵尚未知、查詢執行中、組句被拒絕時不送出。
func (a App) startPage(r pageReq) (tea.Model, tea.Cmd) {
	if a.tv == nil || a.sess == nil {
		return a, nil
	}
	if !a.tv.pkKnown {
		a.setStatus("結構載入中", true)
		return a, nil
	}
	if a.running {
		a.setStatus("查詢執行中，Esc 可取消", true)
		return a, nil
	}
	var sort *db.Sort
	if r.sortCol != "" && r.sortDir != sortNone {
		sort = &db.Sort{Col: r.sortCol, Desc: r.sortDir == sortDesc}
	}
	q, err := db.PageSQL(a.sess.Dialect(), a.tv.table, r.where, a.tv.pk, sort, max(r.pageNo, 1), rowLimit)
	if err != nil {
		a.res.setText("錯誤："+err.Error(), true)
		a.setStatus(err.Error(), true)
		return a, nil
	}
	t := *a.tv
	t.qid = a.nextSeq()
	t.req = &r
	if t.content != loadDone {
		t.content = loadBusy
	}
	a.tv = &t
	return a.startID([]string{q}, t.qid, rowLimit+1)
}

// countMsg 是 CountRows 的結果；cid 與 tableView.cid 不符就丟棄。
type countMsg struct {
	cid int
	n   int64
	err error
}

func countRows(s db.Session, cid int, table, where string) tea.Cmd {
	return func() tea.Msg {
		n, err := s.CountRows(context.Background(), table, where)
		return countMsg{cid, n, err}
	}
}

func (a App) countLoaded(m countMsg) (tea.Model, tea.Cmd) {
	if a.tv == nil || m.cid != a.tv.cid {
		return a, nil
	}
	t := *a.tv
	if m.err != nil {
		t.totalSt = totalFailed
	} else {
		t.total, t.totalSt = m.n, totalKnown
	}
	a.tv = &t
	return a, nil
}

// tvGrid 是結果區內框的大小（結構頁的捲動與命中都用它）。
func (a App) tvGrid() (w, h int) {
	l, _ := a.layout()
	in := l.res.inner()
	return in.w, in.h
}

// structShown 表示結果區目前畫的是結構頁，且結構已載入、有內容可操作。
func (a App) structShown() bool {
	return a.tv != nil && a.tv.page == pageStruct && a.tv.stLoad == loadDone && a.tv.err == ""
}

// gridIdle 表示結果區目前沒有可操作的表格（載入中或錯誤）。
func (a App) gridIdle() bool {
	if a.tv == nil {
		return false
	}
	if a.tv.page == pageStruct {
		return !a.structShown()
	}
	return a.tv.content != loadDone
}

func (a App) resultLines() []string {
	if a.tv == nil {
		return a.res.lines()
	}
	w, h := a.res.w, a.res.h
	switch {
	case a.tv.page == pageStruct && a.tv.err != "":
		rv := resultView{w: w, h: h}
		rv.setText(a.tv.err, true)
		return rv.lines()
	case a.gridIdle():
		return []string{dim.Render("載入中…")}
	case a.tv.page == pageStruct:
		return a.tv.sv.lines(w, h)
	}
	return a.res.lines()
}

// structKey 處理結構頁按鍵。
func (a App) structKey(s string) (tea.Model, tea.Cmd) {
	w, h := a.tvGrid()
	t := *a.tv
	sv := &t.sv
	switch s {
	case "enter":
		if c, ok := sv.cell(); ok {
			a.ov = overlay{kind: ovCell, text: prettyJSON(c)}
		}
		return a, nil
	case "c":
		if c, ok := sv.cell(); ok {
			return a.copied(c, "儲存格")
		}
		return a, nil
	case "C", "J":
		if g, ok := sv.seg(); ok {
			if s == "C" {
				return a.copied(g.csv(), g.title+"（CSV）")
			}
			return a.copied(g.json(), g.title+"（JSON）")
		}
		return a, nil
	}
	if sv.key(s, w, h) {
		a.tv = &t
	}
	return a, nil
}

// structPress 處理結構頁內的單擊：只選儲存格，表頭與標題列只聚焦。
func (a App) structPress(r region, mo tea.Mouse, n int) App {
	line, col, ok := a.tv.sv.at(mo.X-r.r.x, mo.Y-r.r.y, r.r.w, r.r.h)
	if !ok || a.tv.sv.lns[line].row < 0 {
		return a
	}
	t := *a.tv
	t.sv.cl, t.sv.cc = line, col
	t.sv.reveal(r.r.w, r.r.h)
	a.tv = &t
	if c, ok := t.sv.cell(); ok && n == 2 {
		a.ov = overlay{kind: ovCell, text: prettyJSON(c)}
	}
	return a
}

// ---- 結構頁的表格 ----

type structSeg struct {
	title  string
	cols   []string
	rows   [][]string
	widths []int
}

type structLine struct{ seg, row int } // row：-2 標題、-1 表頭、>=0 資料列

// structView 是三段（欄位、索引、外鍵）堆疊的表格；cl 是游標所在的行（資料列），top 與 x 是捲動位置。
type structView struct {
	segs   [3]structSeg
	lns    []structLine
	cl, cc int
	top, x int
}

const hStep = 8

func yesNo(b bool) string {
	if b {
		return "YES"
	}
	return "NO"
}

func newStructView(st *db.TableStructure) structView {
	v := structView{cl: -1}
	if st == nil {
		return v
	}
	cs := structSeg{title: "欄位", cols: []string{"名稱", "型別", "NULL", "鍵", "預設", "Extra", "註解"}}
	for _, c := range st.Columns {
		def := ""
		if c.Default != nil {
			def = *c.Default
		}
		cs.rows = append(cs.rows, []string{c.Name, c.Type, yesNo(c.Nullable), c.Key, def, c.Extra, c.Comment})
	}
	is := structSeg{title: "索引", cols: []string{"名稱", "欄位", "唯一", "型別"}}
	for _, i := range st.Indexes {
		is.rows = append(is.rows, []string{i.Name, strings.Join(i.Columns, ", "), yesNo(i.Unique), i.Type})
	}
	fs := structSeg{title: "外鍵", cols: []string{"名稱", "欄位", "參照表", "參照欄位", "ON UPDATE", "ON DELETE"}}
	for _, f := range st.ForeignKeys {
		fs.rows = append(fs.rows, []string{f.Name, strings.Join(f.Columns, ", "), f.RefTable, strings.Join(f.RefColumns, ", "), f.OnUpdate, f.OnDelete})
	}
	v.segs = [3]structSeg{cs, is, fs}
	for s := range v.segs {
		g := &v.segs[s]
		v.lns = append(v.lns, structLine{s, -2})
		if len(g.rows) == 0 {
			continue
		}
		g.widths = make([]int, len(g.cols))
		for i, c := range g.cols {
			g.widths[i] = ansi.StringWidth(c)
		}
		for _, r := range g.rows {
			for i, c := range r {
				g.widths[i] = max(g.widths[i], ansi.StringWidth(oneLineS(c)))
			}
		}
		for i := range g.widths {
			g.widths[i] = min(g.widths[i], maxColWidth)
		}
		v.lns = append(v.lns, structLine{s, -1})
		for r := range g.rows {
			v.lns = append(v.lns, structLine{s, r})
		}
	}
	for i, l := range v.lns {
		if l.row >= 0 {
			v.cl = i
			break
		}
	}
	return v
}

func oneLineS(s string) string { return oneLine(&s) }

func (g structSeg) span(a, b int) int {
	n := 0
	for i := a; i <= b; i++ {
		n += g.widths[i] + 1
	}
	return n - 1
}

func (v structView) maxW() int {
	m := 0
	for _, g := range v.segs {
		if len(g.rows) > 0 {
			m = max(m, g.span(0, len(g.cols)-1))
		}
	}
	return m
}

// eff 回傳套用 clamp 後的捲動位置（純函式，繪圖與命中共用）。
func (v structView) eff(w, h int) (top, x int) {
	top = min(max(v.top, 0), max(len(v.lns)-h, 0))
	x = min(max(v.x, 0), max(v.maxW()-w, 0))
	return
}

func (v *structView) fix(w, h int) { v.top, v.x = v.eff(w, h) }

// reveal 捲動到游標可見。
func (v *structView) reveal(w, h int) {
	if v.cl < 0 || h <= 0 {
		return
	}
	v.fix(w, h)
	if v.cl < v.top {
		v.top = v.cl
	}
	if v.cl >= v.top+h {
		v.top = v.cl - h + 1
	}
	g := v.segs[v.lns[v.cl].seg]
	start := 0
	if v.cc > 0 {
		start = g.span(0, v.cc-1) + 1
	}
	end := start + g.widths[v.cc]
	if start < v.x || end-start > w {
		v.x = start
	} else if end > v.x+w {
		v.x = end - w
	}
}

func (v *structView) scroll(dy, dx, w, h int) {
	v.top, v.x = v.top+dy, v.x+dx*hStep
	v.fix(w, h)
}

// move 讓游標在資料列之間移動 dr 列（跳過標題與表頭）、欄移動 dc。
func (v *structView) move(dr, dc, w, h int) {
	if v.cl < 0 {
		return
	}
	var data []int
	pos := 0
	for i, l := range v.lns {
		if l.row >= 0 {
			if i == v.cl {
				pos = len(data)
			}
			data = append(data, i)
		}
	}
	v.cl = data[min(max(pos+dr, 0), len(data)-1)]
	v.cc = min(max(v.cc+dc, 0), len(v.segs[v.lns[v.cl].seg].cols)-1)
	v.reveal(w, h)
}

func (v *structView) key(s string, w, h int) bool {
	page := max(h-1, 1)
	switch s {
	case "up":
		v.move(-1, 0, w, h)
	case "down":
		v.move(1, 0, w, h)
	case "left":
		v.move(0, -1, w, h)
	case "right":
		v.move(0, 1, w, h)
	case "pgup":
		v.move(-page, 0, w, h)
	case "pgdown":
		v.move(page, 0, w, h)
	case "home":
		v.move(0, -10, w, h)
	case "end":
		v.move(0, 10, w, h)
	case "ctrl+home":
		v.move(-len(v.lns), 0, w, h)
	case "ctrl+end":
		v.move(len(v.lns), 0, w, h)
	default:
		return false
	}
	return true
}

func (v structView) seg() (structSeg, bool) {
	if v.cl < 0 {
		return structSeg{}, false
	}
	return v.segs[v.lns[v.cl].seg], true
}

func (v structView) cell() (string, bool) {
	if v.cl < 0 {
		return "", false
	}
	l := v.lns[v.cl]
	return v.segs[l.seg].rows[l.row][v.cc], true
}

func (g structSeg) view() resultView {
	rows := make([][]db.Value, len(g.rows))
	for i, r := range g.rows {
		rows[i] = make([]db.Value, len(r))
		for j := range r {
			rows[i][j] = &r[j]
		}
	}
	return resultView{cols: g.cols, rows: rows}
}

func (g structSeg) csv() string  { rv := g.view(); return rv.csv() }
func (g structSeg) json() string { rv := g.view(); return rv.json() }

// at 把內框座標換成（行索引、欄）；超出內容或欄寬之外回傳 ok=false。標題列的欄固定為 0。
func (v structView) at(px, py, w, h int) (line, col int, ok bool) {
	top, x := v.eff(w, h)
	if px < 0 || py < 0 || py >= h || top+py >= len(v.lns) {
		return
	}
	line = top + py
	l := v.lns[line]
	if l.row == -2 {
		return line, 0, true
	}
	used := 0
	for c, wd := range v.segs[l.seg].widths {
		used += wd + 1
		if px+x < used {
			return line, c, true
		}
	}
	return 0, 0, false
}

func (v structView) lines(w, h int) []string {
	top, x := v.eff(w, h)
	var out []string
	for i := top; i < len(v.lns) && i < top+h; i++ {
		l := v.lns[i]
		g := v.segs[l.seg]
		if l.row == -2 {
			t := bold.Render(g.title + " (" + strconv.Itoa(len(g.rows)) + ")")
			if len(g.rows) == 0 {
				t += " " + dim.Render("（無）")
			}
			out = append(out, t)
			continue
		}
		cells := make([]string, len(g.cols))
		for c := range g.cols {
			s := g.cols[c]
			if l.row >= 0 {
				s = oneLineS(g.rows[l.row][c])
			}
			s = fit(ansi.Truncate(s, g.widths[c], "…"), g.widths[c])
			switch {
			case l.row == -1:
				s = bold.Render(s)
			case i == v.cl && c == v.cc:
				s = reverse.Render(s)
			}
			cells[c] = s
		}
		out = append(out, fit(ansi.Cut(strings.Join(cells, " "), x, x+w), w))
	}
	return out
}
