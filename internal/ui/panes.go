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
	st := dim
	if focused {
		st = accent
	}
	iw, ih := w-2, h-2
	t := ""
	if title != "" {
		t = " " + title + " "
	}
	top := "╭─" + t + strings.Repeat("─", max(iw-1-ansi.StringWidth(t), 0))
	out := []string{st.Render(fit(top, iw+1) + "╮")}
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
