package ui

import "github.com/charmbracelet/x/ansi"

type tbKind int

const (
	tbRun tbKind = iota
	tbCancel
	tbHist
	tbConn
)

type tbButton struct {
	kind  tbKind
	x     int
	label string
}

// toolbarFullMin 是完整標籤的最小寬度：前三顆按鈕與空白 45 欄，加連線按鈕至少 14 欄。
const toolbarFullMin = 59

// toolbarLayout 依寬度回傳工具列按鈕；窄於 toolbarFullMin 用不含快捷鍵的短標籤。繪圖與命中共用。
func toolbarLayout(w int, conn string) []tbButton {
	labels := []string{"[ 執行 ]", "[ 取消 ]", "[ 歷史 ]", "[ 連線 ]"}
	if w >= toolbarFullMin {
		labels = []string{"[ 執行 Ctrl+R ]", "[ 取消 Esc ]", "[ 歷史 Ctrl+P ]",
			"[ 連線: " + ansi.Truncate(conn, w-45-10, "~") + " ]"}
	}
	out := make([]tbButton, len(labels))
	x := 0
	for i, l := range labels {
		out[i] = tbButton{tbKind(i), x, l}
		x += ansi.StringWidth(l) + 1
	}
	return out
}

func (a App) toolbarConn() string {
	if a.sess != nil && a.active >= 0 && a.active < len(a.conns) {
		return a.conns[a.active].Name
	}
	return "未連線"
}

func (a App) toolbarLine() string {
	s, x := "", 0
	for _, b := range toolbarLayout(a.w, a.toolbarConn()) {
		l := b.label
		switch {
		case b.kind == tbCancel && !a.running:
			l = dim.Render(l)
		case a.hover == (hoverKey{regToolbar, int(b.kind)}) && a.ov.kind == ovNone && !a.menu.open:
			l = reverse.Render(l)
		}
		s += fit("", b.x-x) + l
		x = b.x + ansi.StringWidth(b.label)
	}
	return fit(s, a.w)
}
