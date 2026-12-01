package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

var (
	dim     = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	red     = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	bold    = lipgloss.NewStyle().Bold(true)
	reverse = lipgloss.NewStyle().Reverse(true)
	accent  = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
)

type rect struct{ x, y, w, h int }

func (r rect) has(x, y int) bool { return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h }

// list 是有游標與捲動的清單狀態。
type list struct{ cur, top int }

func (l *list) move(d, n, h int) {
	l.cur = min(max(l.cur+d, 0), max(n-1, 0))
	l.fix(h)
}

func (l *list) fix(h int) {
	if l.cur < l.top {
		l.top = l.cur
	}
	if h > 0 && l.cur >= l.top+h {
		l.top = l.cur - h + 1
	}
}

func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = ansi.Truncate(s, w, "")
	return s + strings.Repeat(" ", w-ansi.StringWidth(s))
}

// box 畫出 w x h 的外框，內容 lines 會被裁切並補白到內框大小。
func box(title string, lines []string, w, h int, focused bool) []string {
	iw := w - 2
	t := ""
	if title != "" {
		t = " " + title + " "
	}
	return boxWith(func(st lipgloss.Style) string {
		top := "╭─" + t + strings.Repeat("─", max(iw-1-ansi.StringWidth(t), 0))
		return st.Render(fit(top, iw+1) + "╮")
	}, lines, w, h, focused)
}

// boxWith 與 box 相同，但上框由 top 自己畫（傳入外框樣式，回傳寬度為 w 的一行）。
func boxWith(top func(lipgloss.Style) string, lines []string, w, h int, focused bool) []string {
	st := dim
	if focused {
		st = accent
	}
	iw, ih := w-2, h-2
	out := []string{top(st)}
	for i := 0; i < ih; i++ {
		l := ""
		if i < len(lines) {
			l = lines[i]
		}
		out = append(out, st.Render("│")+fit(l, iw)+st.Render("│"))
	}
	return append(out, st.Render("╰"+strings.Repeat("─", iw)+"╯"))
}

// overlayAt 把 top 疊到 base 的 (x, y) 位置。
func overlayAt(base, top []string, x, y int) {
	for i, l := range top {
		r := y + i
		if r < 0 || r >= len(base) {
			continue
		}
		w := ansi.StringWidth(l)
		b := base[r]
		base[r] = fit(ansi.Truncate(b, x, ""), x) + l + ansi.TruncateLeft(b, x+w, "")
	}
}

func clip(lines []string, h int) []string {
	if len(lines) > h {
		return lines[:h]
	}
	return lines
}

// tabSpan 是結果區上框的一個分頁標籤；x 相對於結果區左邊。
type tabSpan struct {
	x, w, idx int
	text      string
}

// resTabs 排出分頁標籤：先帶按鍵提示，放不下就去掉提示，還放不下只留目前頁。繪圖與命中共用。
func resTabs(w int, cur tablePage) []tabSpan {
	names, keys := [2]string{"內容", "結構"}, [2]string{"d", "s"}
	avail := w - 5
	label := func(i int, hint bool) string {
		if hint {
			return "[ " + names[i] + " " + keys[i] + " ]"
		}
		return "[ " + names[i] + " ]"
	}
	for _, hint := range []bool{true, false} {
		a, b := label(0, hint), label(1, hint)
		if ansi.StringWidth(a)+1+ansi.StringWidth(b) <= avail {
			return []tabSpan{{3, ansi.StringWidth(a), 0, a}, {3 + ansi.StringWidth(a) + 1, ansi.StringWidth(b), 1, b}}
		}
	}
	if avail <= 0 {
		return nil
	}
	s := ansi.Truncate(label(int(cur), false), avail, "")
	return []tabSpan{{3, ansi.StringWidth(s), int(cur), s}}
}

// barLabelW 是輸入列左側「WHERE 」標籤的寬度；barTailW 是右端 ✗ 保留的格數。
const (
	barLabelW = 6
	barTailW  = 2
)

// resRects 把結果區內框切成輸入列與表格區（內容頁才有輸入列）；繪圖、命中與 res.h 共用。
func (a App) resRects() (bar, grid rect) {
	l, ok := a.layout()
	if !ok {
		return
	}
	in := l.res.inner()
	if !a.barOn() {
		return rect{}, in
	}
	return rect{in.x, in.y, in.w, 1}, rect{in.x, in.y + 1, in.w, max(in.h-1, 0)}
}

// syncRes 讓 a.res 的寬高等於表格區（內容頁扣掉輸入列那一列）。
func (a *App) syncRes() {
	if _, ok := a.layout(); !ok {
		return
	}
	_, g := a.resRects()
	if a.res.w == g.w && a.res.h == g.h {
		return
	}
	a.res.w, a.res.h = g.w, g.h
	if a.res.isTable() {
		a.res.clamp()
	}
}

func (a App) barLine(w int) string {
	t := a.tv
	label := dim.Render("WHERE ")
	if t.barFocus {
		label = accent.Render("WHERE ")
	}
	tail := strings.Repeat(" ", barTailW)
	if t.bar != "" || t.where != "" {
		tail = " " + red.Render("✗")
	}
	return label + inputView(t.bar, t.barCur, max(w-barLabelW-barTailW, 1), t.barFocus) + tail
}

func (a App) resBox(r rect) []string {
	if a.tv == nil {
		return box("3 結果", a.resultLines(), r.w, r.h, a.focus == paneResult)
	}
	lines := a.resultLines()
	if a.barOn() {
		lines = append([]string{a.barLine(r.w - 2)}, lines...)
	}
	return boxWith(func(st lipgloss.Style) string {
		out, pos := st.Render("╭─"), 2
		tabs := resTabs(r.w, a.tv.page)
		for _, t := range tabs {
			out += st.Render(strings.Repeat(" ", t.x-pos))
			if t.idx == int(a.tv.page) {
				out += reverse.Render(t.text)
			} else {
				out += t.text
			}
			pos = t.x + t.w
		}
		if !a.barOn() {
			return out + st.Render(" "+strings.Repeat("─", max(r.w-2-pos, 0))+"╮")
		}
		label := pagerLabel(a.tv)
		x, _, ok := pagerSpan(r.w, tabs, label)
		if !ok {
			return out + st.Render(" "+strings.Repeat("─", max(r.w-2-pos, 0))+"╮")
		}
		mid := strings.TrimSuffix(strings.TrimPrefix(label, "◀"), "▶")
		left, right := "◀", "▶"
		if a.tv.pageOf() == 1 {
			left = dim.Render(left)
		}
		if !a.tv.hasNext {
			right = dim.Render(right)
		}
		return out + st.Render(" "+strings.Repeat("─", x-pos-1)+" ") + left + st.Render(mid) + right + st.Render(" ─╮")
	}, lines, r.w, r.h, a.focus == paneResult)
}
