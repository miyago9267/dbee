package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/miyago9267/dbee/internal/config"
	"github.com/miyago9267/dbee/internal/history"
)

func center(r rect) (int, int) { return r.x + r.w/2, r.y }

func confirmApp(t *testing.T, w, h, nStmts int) (App, *fakeClock) {
	a, clk := withClock(tableApp(t, w, h))
	var st []string
	for i := 0; i < nStmts; i++ {
		st = append(st, fmt.Sprintf("DELETE FROM t%d WHERE id = %d", i, i))
	}
	a.ov = overlay{kind: ovConfirm, stmts: st, conn: "shop-prod", openedAt: clk.t}
	return a, clk
}

func TestConfirmButtonsRenderedAndHittable(t *testing.T) {
	for _, sz := range [][2]int{{50, 14}, {60, 16}, {100, 30}} {
		for _, n := range []int{1, 2, 3, 4, 5, 8} {
			a, _ := confirmApp(t, sz[0], sz[1], n)
			if !strings.Contains(a.View().Content, "[ 是 (y) ]") || !strings.Contains(a.View().Content, "[ 否 ]") {
				t.Fatalf("%v %d 句：缺少按鈕\n%s", sz, n, a.View().Content)
			}
			yes, no := a.confirmButtons()
			in := a.overlayRect().inner()
			if yes.y != in.y+in.h-1 || no.y != yes.y {
				t.Errorf("%v %d 句：按鈕應在內框最後一行：%+v 內框 %+v", sz, n, yes, in)
			}
			for _, c := range []struct {
				r    rect
				kind regionKind
				text string
			}{{yes, regConfirmYes, "[ 是 (y) ]"}, {no, regConfirmNo, "[ 否 ]"}} {
				x, y := center(c.r)
				if r, ok := a.hit(x, y); !ok || r.kind != c.kind {
					t.Errorf("%v %d 句：(%d,%d) 命中 %+v，預期 %d", sz, n, x, y, r, c.kind)
				}
				if got := textAt(a, c.r.x, c.r.y, c.r.w); got != c.text {
					t.Errorf("%v %d 句：畫面上是 %q，預期 %q", sz, n, got, c.text)
				}
			}
		}
	}
}

func TestConfirmClicks(t *testing.T) {
	a, clk := confirmApp(t, 100, 30, 1)
	a.sess = nil
	yes, no := a.confirmButtons()
	yx, yy := center(yes)
	nx, ny := center(no)
	box := a.overlayRect()

	clk.add(100) // 開啟不到 400ms：忽略「是」
	b, cmd := press(a, yx, yy)
	if cmd != nil || b.ov.kind != ovConfirm {
		t.Fatal("400ms 內的「是」應被忽略")
	}
	clk.add(500)
	if b, _ = press(b, box.x+3, box.y+2); b.ov.kind != ovConfirm {
		t.Error("點視窗內非按鈕處不該關閉")
	}
	if b, _ = press(b, nx, ny); b.ov.kind != ovNone || b.status != "已取消執行" {
		t.Errorf("點否：ov=%v status=%q", b.ov.kind, b.status)
	}
	b = a
	if b, _ = press(b, 1, 0); b.ov.kind != ovNone || b.status != "已取消執行" {
		t.Errorf("點視窗外：ov=%v status=%q", b.ov.kind, b.status)
	}
	c := connect(t, newApp(t), 1)
	c, clk = withClock(c)
	c.ed.SetValue("DELETE FROM x")
	c.ov = overlay{kind: ovConfirm, stmts: []string{"SELECT 1"}, conn: "shop-prod", openedAt: clk.t}
	clk.add(500)
	cy, _ := c.confirmButtons()
	yx, yy = center(cy)
	c, cmd = press(c, yx, yy)
	if cmd == nil || !c.running || c.ov.kind != ovNone {
		t.Errorf("點是應執行：running=%v ov=%v", c.running, c.ov.kind)
	}
}

func TestConfirmYesIgnoredOnMultiClick(t *testing.T) {
	a, clk := confirmApp(t, 100, 30, 1)
	yes, _ := a.confirmButtons()
	x, y := center(yes)
	clk.add(300)
	a, _ = press(a, x, y) // 開啟 300ms：忽略，但仍記為單擊
	clk.add(150)
	b, cmd := press(a, x, y) // 開啟 450ms、n=2
	if b.clicks.n != 2 || cmd != nil || b.ov.kind != ovConfirm || b.running {
		t.Errorf("n=%d cmd=%v ov=%v", b.clicks.n, cmd != nil, b.ov.kind)
	}
}

func historyApp(t *testing.T, n int) (App, *fakeClock) {
	a, clk := withClock(tableApp(t, 100, 30))
	var h []history.Entry
	for i := 0; i < n; i++ {
		h = append(h, history.Entry{SQL: fmt.Sprintf("select %d", i), OK: true})
	}
	a.ov = overlay{kind: ovHistory, hist: h}
	a.ov.refilter()
	return a, clk
}

func histRowPos(a App, i int) (int, int) {
	for _, r := range a.regions() {
		if r.kind == regHistRow && r.idx == i {
			return r.r.x + 2, r.r.y
		}
	}
	return -1, -1
}

func TestHistoryClickPutsBackAndCloses(t *testing.T) {
	a, clk := historyApp(t, 10)
	a.sess = nil // R42：沒有連線也不 panic
	a.ed.SetValue("SELECT 99")
	clk.add(1000)
	x, y := histRowPos(a, 2)
	a, _ = press(a, x, y)
	if a.ov.kind != ovNone || a.focus != paneEditor || !strings.Contains(a.ed.Value(), "select 2") || !strings.Contains(a.ed.Value(), "SELECT 99") {
		t.Errorf("ov=%v focus=%v editor=%q", a.ov.kind, a.focus, a.ed.Value())
	}
}

func TestHistoryWheelOutsideAndSearchRow(t *testing.T) {
	a, clk := historyApp(t, 10)
	a.ed.SetValue("keep")
	box := a.overlayRect()
	clk.add(1000)
	b := send(t, a, tea.MouseWheelMsg{X: box.x + 3, Y: box.y + 3, Button: tea.MouseWheelDown})
	if b.ov.hcur != 3 {
		t.Errorf("滾輪每刻度 3 列：%d", b.ov.hcur)
	}
	for i := 0; i < 10; i++ {
		b = send(t, b, tea.MouseWheelMsg{X: box.x + 3, Y: box.y + 3, Button: tea.MouseWheelDown})
	}
	if b.ov.hcur != 9 {
		t.Errorf("clamp 在最後一筆：%d", b.ov.hcur)
	}
	b = send(t, b, tea.MouseWheelMsg{X: 1, Y: 0, Button: tea.MouseWheelUp})
	if b.ov.hcur != 9 {
		t.Error("視窗外的滾輪不該動")
	}
	if c, _ := press(a, box.x+3, box.y+1); c.ov.kind != ovHistory {
		t.Error("點搜尋列無事")
	}
	if c, _ := press(a, 1, 0); c.ov.kind != ovNone || c.ed.Value() != "keep" {
		t.Error("點視窗外應關閉且編輯區不變")
	}
}

func TestCellOverlayWheelAndOutside(t *testing.T) {
	a, clk := withClock(tableApp(t, 100, 30))
	a.ov = overlay{kind: ovCell, text: strings.Repeat("line\n", 100)}
	box := a.overlayRect()
	x, y := box.x+3, box.y+3
	a = send(t, a, tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelDown})
	if a.ov.top != 3 {
		t.Errorf("top=%d", a.ov.top)
	}
	for i := 0; i < 100; i++ {
		a = send(t, a, tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelDown})
	}
	if max := a.ov.cellMaxTop(a.w, a.h-2); a.ov.top != max || max == 0 {
		t.Errorf("clamp top=%d max=%d", a.ov.top, max)
	}
	a = send(t, a, tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelUp})
	if a.ov.top != a.ov.cellMaxTop(a.w, a.h-2)-3 {
		t.Errorf("往上 top=%d", a.ov.top)
	}
	clk.add(1000)
	if b, _ := press(a, x, y); b.ov.kind != ovCell {
		t.Error("點視窗內不關")
	}
	if b, _ := press(a, 1, 0); b.ov.kind != ovNone {
		t.Error("點視窗外要關")
	}
}

func manyConns(a App, n int) App {
	a.conns = nil
	for i := 0; i < n; i++ {
		a.conns = append(a.conns, config.Connection{ID: fmt.Sprint("c", i), Name: fmt.Sprint("conn", i), Type: "mysql", URL: "x"})
	}
	return a
}

func TestConnPickerKeyboard(t *testing.T) {
	a := connect(t, newApp(t), 0)
	a.openConns()
	if a.ov.kind != ovConns || len(a.ov.picks) != 2 {
		t.Fatalf("ov=%v", a.ov.kind)
	}
	if v := a.View().Content; !strings.Contains(v, "dev") || !strings.Contains(v, "shop-prod") || !strings.Contains(v, "正式") {
		t.Error("視窗應列出連線並標示正式")
	}
	a = send(t, a, key("down"))
	a = send(t, a, key("down"))
	if a.ov.hcur != 1 {
		t.Errorf("hcur=%d", a.ov.hcur)
	}
	a = send(t, a, key("esc"))
	if a.ov.kind != ovNone {
		t.Error("Esc 應關閉")
	}
	a.openConns()
	a = send(t, a, key("down"))
	a = send(t, a, key("enter"))
	if a.ov.kind != ovNone || a.active != 1 || a.sess == nil {
		t.Errorf("Enter 應連線到第 2 筆：active=%d", a.active)
	}
}

func TestConnPickerClick(t *testing.T) {
	a := connect(t, newApp(t), 0)
	a, clk := withClock(a)
	a.openConns()
	sess := a.sess
	clk.add(1000)
	pick := func(a App, i int) (App, tea.Cmd) {
		for _, r := range a.regions() {
			if r.kind == regConnPickRow && r.idx == i {
				return press(a, r.r.x+2, r.r.y)
			}
		}
		t.Fatal("沒有該列")
		return a, nil
	}
	b, cmd := pick(a, 0) // 使用中：只關閉
	if cmd != nil || b.ov.kind != ovNone || b.connSeq != 1 || b.sess != sess {
		t.Errorf("點使用中連線只該關閉：cmd=%v seq=%d", cmd != nil, b.connSeq)
	}
	b, cmd = pick(a, 1)
	if cmd == nil || b.connSeq != 2 || b.connList.cur != 1 || b.ov.kind != ovNone || b.focus != paneConns {
		t.Errorf("點其他連線應連線：cmd=%v seq=%d cur=%d", cmd != nil, b.connSeq, b.connList.cur)
	}
	if b, _ = press(a, 1, 1); b.ov.kind != ovNone || b.connSeq != 1 {
		t.Error("點視窗外只關閉")
	}
}

// R56 (1)：點歷史列後，同一格底下是連線列，第二下不能連線。
func TestGuardHistoryRowOverConnRow(t *testing.T) {
	a, clk := historyApp(t, 10)
	a = manyConns(a, 8)
	x, y := histRowPos(a, 0)
	under := a
	under.ov = overlay{}
	if r, ok := under.hit(x, y); !ok || r.kind != regConnRow {
		t.Fatalf("前提：歷史列底下應是連線列：%+v", r)
	}
	clk.add(1000)
	a, _ = press(a, x, y)
	clk.add(100)
	b, cmd := press(a, x, y)
	if cmd != nil || b.connSeq != 0 || b.connList.cur != a.connList.cur {
		t.Errorf("第二下應被吞：cmd=%v seq=%d", cmd != nil, b.connSeq)
	}
	clk.add(500)
	if b, cmd = press(b, x, y); cmd == nil || b.connSeq != 1 {
		t.Error("超過 400ms 照常處理")
	}
}

// R56 (2)：點 ovConns 列（使用中，只關閉）後，同一格底下是別筆連線列，第二下不能連線。
func TestGuardConnPickerRowOverConnRow(t *testing.T) {
	a, clk := withClock(sized(t, newApp(t), 60, 16))
	a.active = 0
	a = manyConns(a, 8)
	a.openConns()
	var x, y int
	for _, r := range a.regions() {
		if r.kind == regConnPickRow && r.idx == 0 {
			x, y = r.r.x+2, r.r.y
		}
	}
	under := a
	under.ov = overlay{}
	if r, ok := under.hit(x, y); !ok || r.kind != regConnRow || r.idx == 0 {
		t.Fatalf("前提：視窗列底下應是別筆連線列：%+v", r)
	}
	clk.add(1000)
	a, _ = press(a, x, y)
	clk.add(100)
	b, cmd := press(a, x, y)
	if cmd != nil || b.connSeq != 0 {
		t.Errorf("第二下應被吞：cmd=%v seq=%d", cmd != nil, b.connSeq)
	}
}

// R56 (6)：工具列「連線」開視窗後，同格第二下不會穿透到視窗列。
func TestGuardToolbarConn(t *testing.T) {
	a, clk := withClock(sized(t, newApp(t), 100, 30))
	var x int
	for _, b := range toolbarLayout(a.w, a.toolbarConn()) {
		if b.kind == tbConn {
			x = b.x + 2
		}
	}
	clk.add(1000)
	a, _ = press(a, x, 0)
	if a.ov.kind != ovConns {
		t.Fatalf("單擊工具列連線應開視窗：%v", a.ov.kind)
	}
	clk.add(100)
	a, cmd := press(a, x, 0)
	if cmd != nil || a.ov.kind != ovConns {
		t.Errorf("第二下應被吞：ov=%v", a.ov.kind)
	}
}

func TestInsertHistoryByClickWithoutSessionDoesNotPanic(t *testing.T) {
	a, clk := historyApp(t, 3)
	a.sess = nil
	a.ed.SetValue("SELECT 1")
	clk.add(1000)
	x, y := histRowPos(a, 1)
	press(a, x, y)
}
