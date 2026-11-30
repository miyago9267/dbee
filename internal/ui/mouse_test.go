package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/miyago9267/dbee/internal/db"
)

func sized(t *testing.T, a App, w, h int) App {
	t.Helper()
	return send(t, a, tea.WindowSizeMsg{Width: w, Height: h})
}

func TestToolbarLabels(t *testing.T) {
	for _, tc := range []struct {
		w    int
		full bool
	}{{50, false}, {58, false}, {59, true}, {80, true}, {100, true}} {
		a := sized(t, newApp(t), tc.w, 24)
		row := ansi.Strip(strings.Split(a.View().Content, "\n")[0])
		if got := strings.Contains(row, "Ctrl+R"); got != tc.full {
			t.Errorf("w=%d 完整標籤=%v，要 %v：%q", tc.w, got, tc.full, row)
		}
		if tc.full && !strings.Contains(row, "[ 連線: ") {
			t.Errorf("w=%d 缺少連線按鈕：%q", tc.w, row)
		}
		if !tc.full && !strings.Contains(row, "[ 執行 ] [ 取消 ] [ 歷史 ] [ 連線 ]") {
			t.Errorf("w=%d 短標籤不對：%q", tc.w, row)
		}
		if ansi.StringWidth(row) != tc.w {
			t.Errorf("w=%d 工具列寬度 %d", tc.w, ansi.StringWidth(row))
		}
		for _, r := range ansi.Strip(row) {
			if !(r >= 0x20 && r <= 0x7e) && !(r >= 0x4e00 && r <= 0x9fff) {
				t.Errorf("w=%d 出現不允許的字元 %q", tc.w, r)
			}
		}
	}
}

func TestToolbarConnNameTruncatedToFit(t *testing.T) {
	a := sized(t, newApp(t), 59, 24)
	a.conns[0].Name = strings.Repeat("長", 30)
	a.active = 0
	a.sess = nil
	row := ansi.Strip(strings.Split(a.View().Content, "\n")[0])
	if ansi.StringWidth(row) != 59 || !strings.HasSuffix(strings.TrimRight(row, " "), " ]") {
		t.Fatalf("連線按鈕錯位：%q", row)
	}
}

func TestLayoutShiftedByToolbar(t *testing.T) {
	for _, sz := range [][2]int{{50, 14}, {80, 24}, {160, 45}} {
		a := sized(t, newApp(t), sz[0], sz[1])
		l, ok := a.layout()
		if !ok || l.conns.y != 1 || l.edit.y != 1 {
			t.Fatalf("%v 本體應從 y=1 開始：%+v", sz, l)
		}
		if l.tree.y+l.tree.h != sz[1]-1 || l.res.y+l.res.h != sz[1]-1 {
			t.Errorf("%v 本體底應在狀態列上方：%+v", sz, l)
		}
		if n := len(strings.Split(a.View().Content, "\n")); n != sz[1] {
			t.Errorf("%v View 行數 %d", sz, n)
		}
	}
}

func TestTooSmallShowsWarningAndIgnoresMouse(t *testing.T) {
	for _, sz := range [][2]int{{49, 14}, {50, 13}} {
		a := sized(t, newApp(t), sz[0], sz[1])
		if !strings.Contains(a.View().Content, "視窗太小") {
			t.Fatalf("%v 應顯示警語", sz)
		}
		before := a
		for _, m := range []tea.Msg{
			tea.MouseClickMsg{X: 3, Y: 3, Button: tea.MouseLeft},
			tea.MouseWheelMsg{X: 3, Y: 3, Button: tea.MouseWheelDown},
			tea.MouseMotionMsg{X: 4, Y: 4},
		} {
			a = send(t, a, m)
		}
		if a.focus != before.focus || a.connList != before.connList || a.treeList != before.treeList {
			t.Errorf("%v 滑鼠事件不應改變 model", sz)
		}
	}
}

type fakeClock struct{ t time.Time }

func (c *fakeClock) Now() time.Time { return c.t }
func (c *fakeClock) add(ms int)     { c.t = c.t.Add(time.Duration(ms) * time.Millisecond) }

func lclick(x, y int) tea.Msg { return tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft} }

func withClock(a App) (App, *fakeClock) {
	c := &fakeClock{t: time.Unix(1000, 0)}
	a.now = c.Now
	return a, c
}

// press 直接呼叫 Update，不執行回傳的 cmd。
func press(a App, x, y int) (App, tea.Cmd) {
	m, cmd := a.Update(lclick(x, y))
	return m.(App), cmd
}

func TestMultiClickCount(t *testing.T) {
	a, clk := withClock(tableApp(t, 100, 30))
	l, _ := a.layout()
	ex, ey := l.edit.x+3, l.edit.y+2
	seq := func(steps []int, x, y int) []int {
		var got []int
		for _, ms := range steps {
			clk.add(ms)
			a, _ = press(a, x, y)
			got = append(got, a.clicks.n)
		}
		return got
	}
	check := func(name string, got, want []int) {
		t.Helper()
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: n=%v，預期 %v", name, got, want)
		}
	}
	check("100ms 連點", seq([]int{0, 100, 100, 100}, ex, ey), []int{1, 2, 3, 1})
	check("300ms 以上一次為基準", seq([]int{1000, 300, 300}, ex, ey), []int{1, 2, 3})
	check("超過 400ms", seq([]int{1000, 401}, ex, ey), []int{1, 1})
	check("差一格", func() []int { x := seq([]int{1000}, ex, ey); return append(x, seq([]int{100}, ex+1, ey)...) }(), []int{1, 1})
	// 右鍵不影響左鍵計數
	clk.add(1000)
	a, _ = press(a, ex, ey)
	clk.add(50)
	m, _ := a.Update(tea.MouseClickMsg{X: 1, Y: 0, Button: tea.MouseRight}) // 工具列：不開選單，只驗證不影響計數
	a = m.(App)
	clk.add(50)
	a, _ = press(a, ex, ey)
	if a.clicks.n != 2 {
		t.Errorf("中間夾右鍵 n=%d", a.clicks.n)
	}
	// 結果區：換儲存格、表頭換欄都歸 1
	rx, ry := l.res.x+1, l.res.y+1
	w0 := a.res.widths[0] + 1
	clk.add(1000)
	a, _ = press(a, rx, ry+1)
	clk.add(50)
	a, _ = press(a, rx, ry+2)
	if a.clicks.n != 1 {
		t.Errorf("換列 n=%d", a.clicks.n)
	}
	clk.add(1000)
	a, _ = press(a, rx, ry)
	clk.add(50)
	a, _ = press(a, rx+w0, ry)
	if a.clicks.n != 1 {
		t.Errorf("表頭換欄 n=%d", a.clicks.n)
	}
	clk.add(50)
	a, _ = press(a, rx+w0, ry)
	if a.clicks.n != 2 {
		t.Errorf("表頭同欄 n=%d", a.clicks.n)
	}
}

func TestHarmfulTargets(t *testing.T) {
	a := tableApp(t, 100, 30)
	for _, c := range []struct {
		r    region
		want bool
	}{
		{region{kind: regConnRow}, true},
		{region{kind: regTreeRow, idx: 0}, true},
		{region{kind: regTreeRow, idx: 1}, false},
		{region{kind: regToolbar, idx: int(tbRun)}, true},
		{region{kind: regToolbar, idx: int(tbHist)}, false},
		{region{kind: regEditor}, false},
		{region{kind: regResGrid}, false},
	} {
		if got := a.harmful(c.r); got != c.want {
			t.Errorf("harmful(%+v)=%v", c.r, got)
		}
	}
}

func TestConnRowClickConnectsOnceEvenIfMultiClick(t *testing.T) {
	a, clk := withClock(newApp(t))
	l, _ := a.layout()
	x, y := l.conns.x+3, l.conns.y+2 // 第 2 筆連線（prod）
	a, cmd := press(a, x, y)
	if cmd == nil || a.connSeq != 1 || a.connList.cur != 1 || a.focus != paneConns {
		t.Fatalf("第一下應連線：cmd=%v seq=%d cur=%d", cmd != nil, a.connSeq, a.connList.cur)
	}
	// 不靠 guard：清掉後再點同一列，n=2 的有害目標要被忽略
	a.guard = guard{}
	clk.add(100)
	a, cmd = press(a, x, y)
	if cmd != nil || a.connSeq != 1 || a.clicks.n != 2 {
		t.Errorf("連點第二下不該再連線：cmd=%v seq=%d n=%d", cmd != nil, a.connSeq, a.clicks.n)
	}
}

func TestClickActiveConnDoesNotReconnect(t *testing.T) {
	a := connect(t, newApp(t), 0)
	a, clk := withClock(a)
	sess, l := a.sess, mustLayout(a)
	clk.add(1000)
	a, cmd := press(a, l.conns.x+3, l.conns.y+1)
	if cmd != nil || a.connSeq != 1 || a.sess != sess || a.focus != paneConns {
		t.Errorf("單擊使用中連線不該重連：cmd=%v seq=%d", cmd != nil, a.connSeq)
	}
	a = send(t, a, key("enter"))
	if a.connSeq != 2 {
		t.Errorf("鍵盤 Enter 仍要重連：seq=%d", a.connSeq)
	}
}

func mustLayout(a App) layout { l, _ := a.layout(); return l }

func TestDBRowClickSwitchesOnce(t *testing.T) {
	a := connect(t, newApp(t), 0)
	a, clk := withClock(a)
	a.schema = &db.Schema{Current: "x", Databases: []string{"x", "y"}}
	a.tree = []treeItem{{db: "x"}, {db: "y"}}
	l := mustLayout(a)
	clk.add(1000)
	x, y := l.tree.x+3, l.tree.y+2
	a, cmd := press(a, x, y)
	if cmd == nil || a.treeList.cur != 1 || a.focus != paneTree {
		t.Fatalf("第一下應切換資料庫：cmd=%v cur=%d", cmd != nil, a.treeList.cur)
	}
	a.guard = guard{}
	clk.add(100)
	if _, cmd = press(a, x, y); cmd != nil {
		t.Error("連點第二下不該再切換")
	}
	// 目前資料庫的列：不動作
	a.guard, a.clicks = guard{}, clickState{}
	clk.add(1000)
	if _, cmd = press(a, x, y-1); cmd != nil {
		t.Error("點目前資料庫不該送 loadSchema")
	}
}

func TestToolbarRunAndHistoryOnClick(t *testing.T) {
	a, clk := withClock(connect(t, newApp(t), 0))
	a.ed.SetValue("SELECT 1")
	clk.add(1000)
	a, cmd := press(a, 2, 0)
	if cmd == nil || !a.running {
		t.Fatalf("單擊執行應等同 Ctrl+R：running=%v", a.running)
	}
	clk.add(1000)
	a, _ = press(a, 31, 0)
	if a.ov.kind != ovHistory {
		t.Errorf("單擊歷史應開歷史視窗：ov=%v", a.ov.kind)
	}
}

func TestGuardSwallowsSameCellAfterLayerChange(t *testing.T) {
	a, clk := withClock(connect(t, newApp(t), 0))
	clk.add(1000)
	a, _ = press(a, 31, 0) // 工具列歷史：開視窗
	if a.ov.kind != ovHistory || a.guard.x != 31 || a.guard.y != 0 || !a.guard.until.Equal(clk.t.Add(400*time.Millisecond)) {
		t.Fatalf("開視窗應立 guard：%+v ov=%v", a.guard, a.ov.kind)
	}
	at, n := a.clicks.at, a.clicks.n
	clk.add(100)
	a, cmd := press(a, 31, 0)
	if cmd != nil || a.ov.kind != ovHistory || !a.clicks.at.Equal(at) || a.clicks.n != n {
		t.Errorf("guard 期間同格應整個吞掉（不計入多擊）：ov=%v n=%d", a.ov.kind, a.clicks.n)
	}
	// 不同格不受影響
	clk.add(10)
	a, _ = press(a, 30, 0)
	if a.clicks.at.Equal(at) {
		t.Error("不同格不該被吞")
	}
	// 超過 400ms 不受影響
	a.guard = guard{31, 0, clk.t.Add(400 * time.Millisecond)}
	clk.add(401)
	b, _ := press(a, 31, 0)
	if !b.clicks.at.Equal(clk.t) {
		t.Error("guard 過期後應照常處理")
	}
}

func TestGuardAfterSchemaRebuildSwallowsRowUnderPointer(t *testing.T) {
	a := connect(t, newApp(t), 0)
	a, clk := withClock(a)
	a.schema = &db.Schema{Current: "x", Databases: []string{"x", "y", "z"}}
	a.tree = []treeItem{{db: "x"}, {db: "y"}, {db: "z"}}
	l := mustLayout(a)
	clk.add(1000)
	x, y := l.tree.x+3, l.tree.y+2
	a, cmd := press(a, x, y)
	if cmd == nil {
		t.Fatal("第一下應切換資料庫")
	}
	a = send(t, a, schemaMsg{sess: a.sess, sc: &db.Schema{Current: "z", Databases: []string{"x", "y", "z"}}, used: "z"})
	cur := a.treeList.cur
	clk.add(100)
	a, cmd = press(a, x, y)
	if cmd != nil || a.treeList.cur != cur {
		t.Errorf("tree 重建後同格第二下應被吞：cmd=%v cur=%d->%d", cmd != nil, cur, a.treeList.cur)
	}
}

func TestMouseModeAlwaysAllMotion(t *testing.T) {
	a := sized(t, newApp(t), 100, 30)
	if a.View().MouseMode != tea.MouseModeAllMotion {
		t.Errorf("MouseMode=%v", a.View().MouseMode)
	}
	a = connect(t, a, 0)
	for _, k := range []string{"ctrl+p", "esc", "tab", "alt+3", "enter"} {
		a = send(t, a, key(k))
		if a.View().MouseMode != tea.MouseModeAllMotion {
			t.Errorf("按 %s 後 MouseMode 被改變", k)
		}
	}
}

func TestEditorDragContinuesOutsideAndEndsIdle(t *testing.T) {
	a := tableApp(t, 100, 30)
	a.ed.SetValue("hello world")
	l := mustLayout(a)
	px, py := l.edit.x+3, l.edit.y+1
	a, _ = press(a, px, py)
	if a.drag != dragEditor {
		t.Fatal("在編輯區按下應進入 dragEditor")
	}
	start := a.ed.CursorOffset()
	for _, m := range []tea.Msg{
		tea.MouseMotionMsg{X: l.edit.x + 8, Y: py, Button: tea.MouseLeft},
		tea.MouseMotionMsg{X: 99, Y: 29, Button: tea.MouseLeft}, // 移出編輯區
	} {
		a = send(t, a, m)
	}
	a = send(t, a, tea.MouseReleaseMsg{X: 99, Y: 29, Button: tea.MouseLeft})
	s, e, ok := a.ed.SelectedSpan()
	if !ok || s != start || e != len("hello world") || a.drag != dragIdle {
		t.Errorf("拖曳選取 (%d,%d,%v) start=%d drag=%v", s, e, ok, start, a.drag)
	}
}

func TestMotionWithoutEditorDragIsIgnored(t *testing.T) {
	a := tableApp(t, 100, 30)
	a.ed.SetValue("hello world")
	l := mustLayout(a)
	a, _ = press(a, l.conns.x+3, l.conns.y+1)
	a = send(t, a, tea.MouseMotionMsg{X: l.edit.x + 8, Y: l.edit.y + 1, Button: tea.MouseLeft})
	if _, _, ok := a.ed.SelectedSpan(); ok || a.drag != dragIdle {
		t.Error("在別處按下的拖曳不該選到編輯區")
	}
}

func TestPressWhileDraggingResets(t *testing.T) {
	a := tableApp(t, 100, 30)
	l := mustLayout(a)
	a, _ = press(a, l.edit.x+3, l.edit.y+1)
	a, _ = press(a, l.conns.x+3, l.conns.y+1)
	if a.drag != dragIdle {
		t.Error("拖曳中又收到 press 應重置後重新判斷")
	}
}

func TestWheelLeftRightIsNotVertical(t *testing.T) {
	a := tableApp(t, 100, 30)
	a.tree = nil
	for i := 0; i < 100; i++ {
		a.tree = append(a.tree, treeItem{db: "x", table: fmt.Sprint("t", i)})
	}
	l := mustLayout(a)
	x, y := l.tree.x+3, l.tree.y+2
	for _, b := range []tea.MouseButton{tea.MouseWheelLeft, tea.MouseWheelRight} {
		a = send(t, a, tea.MouseWheelMsg{X: x, Y: y, Button: b})
	}
	if a.treeList.top != 0 {
		t.Errorf("Wheel Left/Right 不該垂直捲動：top=%d", a.treeList.top)
	}
	a = send(t, a, tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelDown})
	if a.treeList.top != 3 {
		t.Errorf("Wheel Down top=%d", a.treeList.top)
	}
}

func TestHoverTracksButtonlessMotion(t *testing.T) {
	a := tableApp(t, 100, 30)
	a = send(t, a, tea.MouseMotionMsg{X: 2, Y: 0, Button: tea.MouseNone})
	if a.hover != (hoverKey{regToolbar, int(tbRun)}) {
		t.Errorf("hover=%+v", a.hover)
	}
	focus := a.focus
	a = send(t, a, tea.MouseMotionMsg{X: 70, Y: 0, Button: tea.MouseNone})
	if a.hover != (hoverKey{}) || a.focus != focus {
		t.Errorf("移開後應清除 hover：%+v", a.hover)
	}
}

func TestMouseEventsWithOverlayAreIgnoredSafely(t *testing.T) {
	a := tableApp(t, 100, 30)
	a.ov = overlay{kind: ovCell, text: "x"}
	for _, m := range []tea.Msg{
		tea.MouseWheelMsg{X: 50, Y: 10, Button: tea.MouseWheelDown},
		tea.MouseMotionMsg{X: 50, Y: 10, Button: tea.MouseLeft},
		tea.MouseReleaseMsg{X: 50, Y: 10, Button: tea.MouseLeft},
		tea.MouseClickMsg{X: -3, Y: 99, Button: tea.MouseRight},
	} {
		a = send(t, a, m)
	}
	if a.ov.kind != ovCell {
		t.Error("overlay 不該被 stub 路由改變")
	}
}

// 連續 1000 個 motion 的 Update 加 View 耗時（T4 量測，go test -v 看 log）。
func TestMotionThroughput(t *testing.T) {
	a := tableApp(t, 160, 45)
	var m tea.Model = a
	start := time.Now()
	for k := 0; k < 1000; k++ {
		m, _ = m.Update(tea.MouseMotionMsg{X: k % 160, Y: k % 45, Button: tea.MouseNone})
		_ = m.View()
	}
	d := time.Since(start)
	t.Logf("1000 個 motion 的 Update+View：%v（每個 %v）", d, d/1000)
	if d > 2*time.Second {
		t.Errorf("太慢：%v", d)
	}
}

func TestEditorDoubleClickSelectsWordTripleSelectsLine(t *testing.T) {
	a, clk := withClock(tableApp(t, 100, 30))
	a.ed.SetValue("SELECT user_id FROM  t\n你好 abc")
	l := mustLayout(a)
	g := strings.Index(ansi.Strip(strings.Split(a.ed.View(), "\n")[0]), "SELECT")
	at := func(col, row int) (int, int) { return l.edit.x + 1 + g + col, l.edit.y + 1 + row }
	sel := func() string { s, _ := a.ed.SelectedText(); return s }
	multi := func(n, col, row int) {
		clk.add(1000)
		x, y := at(col, row)
		for i := 0; i < n; i++ {
			clk.add(100)
			a, _ = press(a, x, y)
		}
	}
	multi(2, 9, 0)
	if sel() != "user_id" {
		t.Errorf("雙擊選字：%q", sel())
	}
	multi(3, 9, 0)
	if sel() != "SELECT user_id FROM  t" {
		t.Errorf("三擊選行：%q", sel())
	}
	multi(2, 20, 0)
	if sel() != "  " {
		t.Errorf("空白段：%q", sel())
	}
	multi(2, 1, 1)
	if sel() != "你好" {
		t.Errorf("中文：%q", sel())
	}
	multi(1, 9, 0)
	if sel() != "" {
		t.Errorf("單擊不該有選取：%q", sel())
	}
	clk.add(1000)
	x, y := at(9, 0)
	a, _ = press(a, x, y)
	clk.add(100)
	a, _ = press(a, x+1, y) // 差一格不算雙擊
	if sel() != "" {
		t.Errorf("差一格不算雙擊：%q", sel())
	}
}

// 驗收 P2：連線進行中再點使用中的連線，前一個進行中的連線要作廢。
func TestClickActiveConnCancelsPendingConnect(t *testing.T) {
	a := connect(t, newApp(t), 0)
	a, clk := withClock(a)
	l := mustLayout(a)
	clk.add(1000)
	a, cmd := press(a, l.conns.x+3, l.conns.y+2)
	if cmd == nil {
		t.Fatal("應開始連線")
	}
	msg := cmd()
	clk.add(1000)
	a, cmd = press(a, l.conns.x+3, l.conns.y+1)
	if cmd != nil {
		t.Fatal("點使用中連線不該重連")
	}
	m, _ := a.Update(msg)
	a = m.(App)
	if a.active != 0 {
		t.Errorf("進行中的連線應作廢：active=%d", a.active)
	}
}

func TestPickActiveConnCancelsPendingConnect(t *testing.T) {
	a := connect(t, newApp(t), 0)
	a.connList.cur = 1
	m, cmd := a.connect()
	a = m.(App)
	msg := cmd()
	a.openConns()
	a.ov.hcur = 0
	m, _ = a.pickConn()
	m, _ = m.(App).Update(msg)
	if m.(App).active != 0 {
		t.Errorf("進行中的連線應作廢：active=%d", m.(App).active)
	}
}

func TestTooSmallKeepsMenuAndMouseState(t *testing.T) {
	a, _ := withClock(treeApp(t))
	l := mustLayout(a)
	x, y := l.tree.inner().x+2, l.tree.inner().y+1
	a = rclick(a, x, y)
	if !a.menu.open {
		t.Fatal("前置：選單應已開啟")
	}
	a.hover = hoverKey{regTreeRow, 1}
	a = sized(t, a, 49, 14)
	menu0, clicks0, drag0, hover0 := a.menu, a.clicks, a.drag, a.hover
	for _, m := range []tea.Msg{
		tea.MouseClickMsg{X: 3, Y: 3, Button: tea.MouseRight},
		tea.MouseReleaseMsg{X: 3, Y: 3, Button: tea.MouseRight},
		tea.MouseClickMsg{X: 3, Y: 3, Button: tea.MouseLeft},
		tea.MouseMotionMsg{X: 4, Y: 4, Button: tea.MouseLeft},
		tea.MouseReleaseMsg{X: 4, Y: 4, Button: tea.MouseLeft},
		tea.MouseMotionMsg{X: 5, Y: 5},
		tea.MouseWheelMsg{X: 3, Y: 3, Button: tea.MouseWheelDown},
	} {
		a = send(t, a, m)
		if !a.menu.open || a.clicks != clicks0 || a.drag != drag0 || a.hover != hover0 || a.menu.cur != menu0.cur {
			t.Fatalf("%T 在 49x14 不該改任何狀態：menu.open=%v clicks=%+v drag=%v hover=%+v", m, a.menu.open, a.clicks, a.drag, a.hover)
		}
	}
	a = sized(t, a, 100, 30)
	if !a.menu.open {
		t.Error("放大回來選單應還開著")
	}
}

func TestBoxEmptyTitleHasContinuousTopBorder(t *testing.T) {
	if top := ansi.Strip(box("", nil, 10, 3, true)[0]); top != "╭────────╮" {
		t.Errorf("空標題上框 %q", top)
	}
	if top := ansi.Strip(box("標題", nil, 12, 3, true)[0]); !strings.HasPrefix(top, "╭─ 標題 ─") {
		t.Errorf("有標題的上框不變：%q", top)
	}
}
