package ui

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/miyago9267/dbee/internal/db"
)

// wideApp 回傳有 rows 列、cols 欄（每欄寬 12）的結果；(0,0) 為選取格。
func wideApp(t *testing.T, rows, cols int) App {
	a := tableApp(t, 100, 30)
	r := &db.Result{IsQuery: true}
	for c := 0; c < cols; c++ {
		r.Columns = append(r.Columns, fmt.Sprintf("column_%02d", c))
	}
	for i := 0; i < rows; i++ {
		var row []*string
		for c := 0; c < cols; c++ {
			s := fmt.Sprintf("v%d_%d", i, c)
			row = append(row, &s)
		}
		r.Rows = append(r.Rows, row)
	}
	a.res.setTable(r)
	a.resize()
	return a
}

func resPos(a App, x, y int) (int, int) {
	l := mustLayout(a)
	return l.res.x + 1 + x, l.res.y + 1 + y
}

func TestResultClickSelectsAndFocuses(t *testing.T) {
	a, clk := withClock(wideApp(t, 3, 4))
	clk.add(1000)
	x, y := resPos(a, a.res.widths[0]+1, 2) // 第 1 列（資料）第 1 欄
	a, _ = press(a, x, y)
	if a.res.cr != 1 || a.res.cc != 1 || a.focus != paneResult {
		t.Errorf("cr=%d cc=%d focus=%v", a.res.cr, a.res.cc, a.focus)
	}
}

func TestResultBlankClickKeepsSelection(t *testing.T) {
	a, clk := withClock(wideApp(t, 3, 2))
	a.res.cr, a.res.cc = 1, 1
	clk.add(1000)
	x, y := resPos(a, 0, 10) // 最後一列之下
	b, _ := press(a, x, y)
	clk.add(1000)
	x, y = resPos(a, a.res.widths[0]+a.res.widths[1]+4, 1) // 最後一欄之右
	b, _ = press(b, x, y)
	if b.res.cr != 1 || b.res.cc != 1 || b.focus != paneResult {
		t.Errorf("空白處不該改選取：cr=%d cc=%d focus=%v", b.res.cr, b.res.cc, b.focus)
	}
}

func TestResultDoubleClickOpensCell(t *testing.T) {
	a, clk := withClock(wideApp(t, 3, 2))
	clk.add(1000)
	x, y := resPos(a, 0, 2)
	a, _ = press(a, x, y)
	clk.add(100)
	a, _ = press(a, x, y)
	if a.ov.kind != ovCell || a.ov.text != "v1_0" {
		t.Errorf("雙擊應開儲存格視窗：ov=%v text=%q", a.ov.kind, a.ov.text)
	}
	clk.add(100)
	b, _ := press(a, x, y)
	if b.ov.kind != ovCell || b.clicks.n != a.clicks.n {
		t.Error("第三下應被 guard 吞掉")
	}
}

func TestResultWheelScrolls(t *testing.T) {
	a := wideApp(t, 1000, 20)
	x, y := resPos(a, 5, 3)
	wheel := func(b tea.MouseButton, mod tea.KeyMod) {
		a = send(t, a, tea.MouseWheelMsg{X: x, Y: y, Button: b, Mod: mod})
	}
	wheel(tea.MouseWheelDown, 0)
	if a.res.top != 3 || a.res.leftCol != 0 || a.res.cr != 0 {
		t.Fatalf("垂直：top=%d left=%d cr=%d", a.res.top, a.res.leftCol, a.res.cr)
	}
	wheel(tea.MouseWheelDown, tea.ModShift)
	wheel(tea.MouseWheelRight, 0)
	if a.res.leftCol != 2 || a.res.top != 3 {
		t.Errorf("Shift+滾輪與 Wheel Right 各水平 +1：left=%d top=%d", a.res.leftCol, a.res.top)
	}
	wheel(tea.MouseWheelLeft, 0)
	wheel(tea.MouseWheelUp, tea.ModShift)
	if a.res.leftCol != 0 {
		t.Errorf("往左 left=%d", a.res.leftCol)
	}
	for i := 0; i < 500; i++ {
		wheel(tea.MouseWheelDown, 0)
	}
	if a.res.top != 1000-a.res.bodyH() {
		t.Errorf("垂直 clamp top=%d", a.res.top)
	}
	for i := 0; i < 100; i++ {
		wheel(tea.MouseWheelRight, 0)
	}
	if a.res.leftCol != a.res.maxLeft() || a.res.leftCol >= 20 || a.res.span(a.res.leftCol, 19) > a.res.w {
		t.Errorf("水平 clamp left=%d max=%d", a.res.leftCol, a.res.maxLeft())
	}
	if a.res.cr != 0 || a.res.cc != 0 {
		t.Errorf("滾輪不該動選取：%d,%d", a.res.cr, a.res.cc)
	}
}

func TestKeyboardRevealsAfterWheel(t *testing.T) {
	a := wideApp(t, 100, 20)
	a.setFocus(paneResult)
	x, y := resPos(a, 5, 3)
	for i := 0; i < 3; i++ {
		a = send(t, a, tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelRight})
	}
	if a.res.leftCol != 3 || a.res.cc != 0 {
		t.Fatalf("left=%d cc=%d", a.res.leftCol, a.res.cc)
	}
	a = send(t, a, key("down"))
	if a.res.leftCol != 0 || a.res.cr != 1 {
		t.Errorf("鍵盤移動後游標應可見：left=%d cr=%d", a.res.leftCol, a.res.cr)
	}
}

func TestWideResultHorizontalClamp(t *testing.T) {
	a := wideApp(t, 3, 300)
	x, y := resPos(a, 5, 3)
	for i := 0; i < 400; i++ {
		a = send(t, a, tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelRight})
	}
	if a.res.leftCol != a.res.maxLeft() || a.res.leftCol < 250 {
		t.Errorf("leftCol=%d", a.res.leftCol)
	}
	_ = a.View()
}
