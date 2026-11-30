package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestToolbarCancelAndHover(t *testing.T) {
	a, clk := withClock(connect(t, sized(t, newApp(t), 100, 30), 0))
	btn := func(k tbKind) (int, int) {
		for _, b := range toolbarLayout(a.w, a.toolbarConn()) {
			if b.kind == k {
				return b.x + 1, 0
			}
		}
		return 0, 0
	}
	cx, cy := btn(tbCancel)
	clk.add(1000)
	if b, cmd := press(a, cx, cy); cmd != nil || b.status != a.status {
		t.Error("沒有查詢時取消無效")
	}
	if strings.Contains(a.toolbarLine(), "\x1b[7m") {
		t.Error("沒 hover 不該反白")
	}
	called := false
	a.running, a.cancel = true, func() { called = true }
	clk.add(1000)
	if b, _ := press(a, cx, cy); !called || b.status != "取消中…" {
		t.Errorf("執行中點取消等同 Esc：called=%v status=%q", called, b.status)
	}
	// hover：無按鍵 motion
	m, _ := a.Update(tea.MouseMotionMsg{X: cx, Y: cy, Button: tea.MouseNone})
	if h := m.(App).hover; h.kind != regToolbar || tbKind(h.idx) != tbCancel {
		t.Errorf("hover=%+v", h)
	}
	a.running = false
	hx, hy := btn(tbRun)
	m, _ = a.Update(tea.MouseMotionMsg{X: hx, Y: hy, Button: tea.MouseNone})
	if !strings.Contains(m.(App).toolbarLine(), "\x1b[7m") {
		t.Error("hover 執行按鈕要反白")
	}
	m, _ = m.(App).Update(tea.MouseMotionMsg{X: 90, Y: 10, Button: tea.MouseNone})
	if strings.Contains(m.(App).toolbarLine(), "\x1b[7m") {
		t.Error("移開後要清除 hover")
	}
	m, _ = a.Update(tea.MouseMotionMsg{X: cx, Y: cy, Button: tea.MouseNone})
	if strings.Contains(m.(App).toolbarLine(), "\x1b[7m") {
		t.Error("暗色的取消不 hover")
	}
}

func TestToolbarConnOpenedTwiceGuard(t *testing.T) {
	a, clk := withClock(connect(t, sized(t, newApp(t), 100, 30), 0))
	var x int
	for _, b := range toolbarLayout(a.w, a.toolbarConn()) {
		if b.kind == tbConn {
			x = b.x + 2
		}
	}
	clk.add(1000)
	a, _ = press(a, x, 0)
	if a.ov.kind != ovConns {
		t.Fatalf("工具列連線開 ovConns：%v", a.ov.kind)
	}
	seq := a.connSeq
	clk.add(100)
	if a, _ = press(a, x, 0); a.ov.kind != ovConns || a.connSeq != seq {
		t.Fatalf("第二下被 guard 吞掉：ov=%v seq=%d", a.ov.kind, a.connSeq)
	}
}
