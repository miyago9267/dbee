package editor

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

var (
	gutterStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#6c7086"))
	popupStyle  = lipgloss.NewStyle().Background(lipgloss.Color("#313244")).Foreground(lipgloss.Color("#cdd6f4"))
	popupSel    = lipgloss.NewStyle().Background(lipgloss.Color("#89b4fa")).Foreground(lipgloss.Color("#1e1e2e"))
	classBase   = [numClasses]lipgloss.Style{
		clsPlain:    lipgloss.NewStyle(),
		clsKeyword:  lipgloss.NewStyle().Foreground(lipgloss.Color("#89b4fa")).Bold(true),
		clsString:   lipgloss.NewStyle().Foreground(lipgloss.Color("#a6e3a1")),
		clsNumber:   lipgloss.NewStyle().Foreground(lipgloss.Color("#fab387")),
		clsComment:  lipgloss.NewStyle().Foreground(lipgloss.Color("#7f849c")).Italic(true),
		clsOperator: lipgloss.NewStyle().Foreground(lipgloss.Color("#94e2d5")),
	}
	selBg = lipgloss.Color("#45475a")
)

// styleOf 的索引是 class*4 + selected*2 + cursor。
func styleOf(key int) lipgloss.Style {
	s := classBase[key/4]
	if key&2 != 0 {
		s = s.Background(selBg)
	}
	if key&1 != 0 {
		s = s.Reverse(true)
	}
	return s
}

func (m Model) gutterWidth() int {
	return max(len(fmt.Sprint(len(m.lines))), 2) + 1
}

// View 回傳 w x h 的畫面：行號、上色的文字、選取、游標與補全視窗。
func (m Model) View() string {
	if m.h <= 0 || m.w <= 0 {
		return ""
	}
	gw := m.gutterWidth()
	tw := max(m.w-gw, 0)
	rows := make([]string, m.h)
	for i := range rows {
		r := m.top + i
		if r >= len(m.lines) {
			rows[i] = strings.Repeat(" ", m.w)
			continue
		}
		rows[i] = gutterStyle.Render(fmt.Sprintf("%*d ", gw-1, r+1)) + m.renderRow(r, tw)
	}
	m.overlayPopup(rows, gw)
	return strings.Join(rows, "\n")
}

func (m Model) renderRow(r, tw int) string {
	line, cls := m.lines[r], m.classes[r]
	a, b := m.selRange()
	selecting := m.hasSel()
	var sb, run strings.Builder
	runKey, used, x := -1, 0, 0
	flush := func() {
		if run.Len() > 0 {
			sb.WriteString(styleOf(runKey).Render(run.String()))
			run.Reset()
		}
	}
	emit := func(s string, w, key int) {
		if key != runKey {
			flush()
			runKey = key
		}
		run.WriteString(s)
		used += w
	}
	for i := 0; i <= len(line) && x < m.left+tw; i++ {
		key, ch, w := 0, " ", 1
		if i < len(line) {
			ch, w, key = string(line[i]), cellW(line[i]), int(cls[i])*4
			if line[i] == '\t' {
				ch = strings.Repeat(" ", w)
			}
		}
		p := pos{r, i}
		if selecting && !p.before(a) && p.before(b) {
			key |= 2
		}
		if m.focus && p == m.cur {
			key |= 1
		}
		if i == len(line) && key&3 == 0 {
			break
		}
		switch {
		case x+w <= m.left:
		case x < m.left: // 寬字元被左邊界切半
			emit(strings.Repeat(" ", x+w-m.left), x+w-m.left, key)
		case x+w > m.left+tw:
			emit(strings.Repeat(" ", m.left+tw-x), m.left+tw-x, key)
		default:
			emit(ch, w, key)
		}
		x += w
	}
	flush()
	return sb.String() + strings.Repeat(" ", max(tw-used, 0))
}

func (m Model) overlayPopup(rows []string, gw int) {
	if !m.comp.open || m.cur.row < m.top || m.cur.row >= m.top+m.h {
		return
	}
	y := m.cur.row - m.top
	k := min(maxPopup, len(m.comp.items))
	below, above := m.h-y-1, y
	start := y + 1
	if below < k && above > below {
		k = min(k, above)
		start = y - k
	} else {
		k = min(k, below)
	}
	if k <= 0 {
		return
	}
	first := max(0, m.comp.idx-k+1)
	items := m.comp.items[first : first+k]
	tw, kw := 0, 0
	for _, c := range items {
		tw, kw = max(tw, ansi.StringWidth(c.Text)), max(kw, ansi.StringWidth(c.Kind))
	}
	pw := min(tw+kw+4, m.w)
	x := min(max(gw+m.dispCol(pos{m.cur.row, m.comp.start})-m.left, 0), m.w-pw)
	for i, c := range items {
		text := " " + c.Text + strings.Repeat(" ", tw-ansi.StringWidth(c.Text)) + "  " + c.Kind + strings.Repeat(" ", kw-ansi.StringWidth(c.Kind)) + " "
		st := popupStyle
		if first+i == m.comp.idx {
			st = popupSel
		}
		row := start + i
		rows[row] = ansi.Truncate(rows[row], x, "") + st.Render(ansi.Truncate(text, pw, "")) + ansi.TruncateLeft(rows[row], x+pw, "")
	}
}
