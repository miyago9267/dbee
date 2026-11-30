package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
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
		row := strings.Split(a.View().Content, "\n")[0]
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
