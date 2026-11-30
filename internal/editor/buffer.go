package editor

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

const (
	maxUndo  = 200
	tabWidth = 4
)

type pos struct{ row, col int }

func (p pos) before(q pos) bool { return p.row < q.row || p.row == q.row && p.col < q.col }

type snapshot struct {
	lines [][]rune
	cur   pos
}

func clean(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	s = strings.ToValidUTF8(s, "�")
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || r >= 0x20 && r != 0x7f {
			return r
		}
		return -1
	}, s)
}

func toLines(s string) [][]rune {
	parts := strings.Split(s, "\n")
	out := make([][]rune, len(parts))
	for i, p := range parts {
		out[i] = []rune(p)
	}
	return out
}

func isIdent(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

func wordClass(r rune) int {
	switch {
	case unicode.IsSpace(r):
		return 0
	case isIdent(r):
		return 1
	}
	return 2
}

func cellW(r rune) int {
	if r == '\t' {
		return tabWidth
	}
	return ansi.StringWidth(string(r))
}

func (m *Model) hasSel() bool { return m.sel && m.anchor != m.cur }

func (m *Model) selRange() (pos, pos) {
	if m.cur.before(m.anchor) {
		return m.cur, m.anchor
	}
	return m.anchor, m.cur
}

func (m *Model) textBetween(a, b pos) string {
	if a.row == b.row {
		return string(m.lines[a.row][a.col:b.col])
	}
	var sb strings.Builder
	sb.WriteString(string(m.lines[a.row][a.col:]))
	for r := a.row + 1; r < b.row; r++ {
		sb.WriteByte('\n')
		sb.WriteString(string(m.lines[r]))
	}
	sb.WriteByte('\n')
	sb.WriteString(string(m.lines[b.row][:b.col]))
	return sb.String()
}

func (m *Model) dispCol(p pos) int {
	w := 0
	for _, r := range m.lines[p.row][:p.col] {
		w += cellW(r)
	}
	return w
}

// colAt 把顯示欄 x 換成該行的字元欄，落在寬字元右半邊時取其後方。
func (m *Model) colAt(row, x int) int {
	acc := 0
	for i, r := range m.lines[row] {
		w := cellW(r)
		if x < acc+(w+1)/2 {
			return i
		}
		acc += w
	}
	return len(m.lines[row])
}

// edit 把 [from, to) 換成 s，游標移到插入文字之後並清除選取。
func (m *Model) edit(from, to pos, s string) {
	parts := toLines(clean(s))
	last := len(parts) - 1
	parts[0] = append(append([]rune(nil), m.lines[from.row][:from.col]...), parts[0]...)
	end := pos{from.row + last, len(parts[last])}
	parts[last] = append(parts[last], m.lines[to.row][to.col:]...)
	out := make([][]rune, 0, len(m.lines)-(to.row-from.row)+last)
	out = append(out, m.lines[:from.row]...)
	out = append(out, parts...)
	out = append(out, m.lines[to.row+1:]...)
	m.lines, m.cur, m.sel, m.dirty, m.want = out, end, false, true, -1
}

func (m *Model) replaceSel(s string) {
	if m.hasSel() {
		a, b := m.selRange()
		m.edit(a, b, s)
		return
	}
	m.edit(m.cur, m.cur, s)
}

func (m *Model) pushUndo() {
	m.undo = append(m.undo, snapshot{m.lines, m.cur})
	if len(m.undo) > maxUndo {
		m.undo = append([]snapshot(nil), m.undo[1:]...)
	}
	m.redo = nil
}

func (m *Model) restore(s snapshot) {
	m.lines, m.cur = s.lines, s.cur
	m.sel, m.typing, m.dirty, m.want = false, false, true, -1
	m.comp.open = false
}

func (m *Model) undoStep() {
	if n := len(m.undo); n > 0 {
		s := m.undo[n-1]
		m.undo = m.undo[:n-1]
		m.redo = append(m.redo, snapshot{m.lines, m.cur})
		m.restore(s)
	}
}

func (m *Model) redoStep() {
	if n := len(m.redo); n > 0 {
		s := m.redo[n-1]
		m.redo = m.redo[:n-1]
		m.undo = append(m.undo, snapshot{m.lines, m.cur})
		m.restore(s)
	}
}

// insert 是不合併 undo 的一般插入（貼上、InsertText、補全等）。
func (m *Model) insert(s string) {
	if s == "" {
		return
	}
	m.pushUndo()
	m.typing, m.comp.open = false, false
	m.replaceSel(s)
}

func (m *Model) deleteRow(r int) {
	switch {
	case len(m.lines) == 1:
		m.edit(pos{0, 0}, pos{0, len(m.lines[0])}, "")
	case r < len(m.lines)-1:
		m.edit(pos{r, 0}, pos{r + 1, 0}, "")
	default:
		m.edit(pos{r - 1, len(m.lines[r-1])}, pos{r, len(m.lines[r])}, "")
	}
}

func (m *Model) wordLeft(p pos) pos {
	l := m.lines[p.row]
	if p.col == 0 {
		if p.row > 0 {
			return pos{p.row - 1, len(m.lines[p.row-1])}
		}
		return p
	}
	c := p.col
	for c > 0 && wordClass(l[c-1]) == 0 {
		c--
	}
	if c > 0 {
		k := wordClass(l[c-1])
		for c > 0 && wordClass(l[c-1]) == k {
			c--
		}
	}
	return pos{p.row, c}
}

func (m *Model) wordRight(p pos) pos {
	l := m.lines[p.row]
	if p.col >= len(l) {
		if p.row < len(m.lines)-1 {
			return pos{p.row + 1, 0}
		}
		return p
	}
	c := p.col
	if k := wordClass(l[c]); k != 0 {
		for c < len(l) && wordClass(l[c]) == k {
			c++
		}
	}
	for c < len(l) && wordClass(l[c]) == 0 {
		c++
	}
	return pos{p.row, c}
}

// target 算出移動鍵的目標位置；vertical 表示要沿用 want 欄，ok 為 false 表示不是移動鍵。
func (m *Model) target(s string) (to pos, vertical, ok bool) {
	last := len(m.lines) - 1
	c := m.cur
	switch s {
	case "left":
		switch {
		case c.col > 0:
			return pos{c.row, c.col - 1}, false, true
		case c.row > 0:
			return pos{c.row - 1, len(m.lines[c.row-1])}, false, true
		}
		return c, false, true
	case "right":
		switch {
		case c.col < len(m.lines[c.row]):
			return pos{c.row, c.col + 1}, false, true
		case c.row < last:
			return pos{c.row + 1, 0}, false, true
		}
		return c, false, true
	case "home":
		return pos{c.row, 0}, false, true
	case "end":
		return pos{c.row, len(m.lines[c.row])}, false, true
	case "ctrl+left":
		return m.wordLeft(c), false, true
	case "ctrl+right":
		return m.wordRight(c), false, true
	case "ctrl+home":
		return pos{}, false, true
	case "ctrl+end":
		return pos{last, len(m.lines[last])}, false, true
	case "up", "down", "pgup", "pgdown":
		if m.want < 0 {
			m.want = m.dispCol(c)
		}
		step := map[string]int{"up": -1, "down": 1, "pgup": -m.h, "pgdown": m.h}[s]
		r := c.row + step
		switch {
		case r < 0:
			return pos{}, true, true
		case r > last:
			return pos{last, len(m.lines[last])}, true, true
		}
		return pos{r, m.colAt(r, m.want)}, true, true
	}
	return c, false, false
}

func (m *Model) move(s string) {
	extend := strings.Contains(s, "shift+")
	s = strings.Replace(s, "shift+", "", 1)
	s = strings.Replace(s, "alt+", "ctrl+", 1)
	if !extend && m.hasSel() && (s == "left" || s == "right") {
		a, b := m.selRange()
		m.cur = a
		if s == "right" {
			m.cur = b
		}
		m.sel, m.want = false, -1
		return
	}
	to, vertical, ok := m.target(s)
	if !ok {
		return
	}
	if extend {
		if !m.sel {
			m.anchor, m.sel = m.cur, true
		}
	} else {
		m.sel = false
	}
	m.cur = to
	if !vertical {
		m.want = -1
	}
}

func (m *Model) backspace() {
	switch {
	case m.hasSel():
		m.pushUndo()
		m.replaceSel("")
	case m.cur.col > 0:
		m.pushUndo()
		m.edit(pos{m.cur.row, m.cur.col - 1}, m.cur, "")
	case m.cur.row > 0:
		m.pushUndo()
		m.edit(pos{m.cur.row - 1, len(m.lines[m.cur.row-1])}, m.cur, "")
	}
}

func (m *Model) del() {
	switch {
	case m.hasSel():
		m.pushUndo()
		m.replaceSel("")
	case m.cur.col < len(m.lines[m.cur.row]):
		m.pushUndo()
		m.edit(m.cur, pos{m.cur.row, m.cur.col + 1}, "")
	case m.cur.row < len(m.lines)-1:
		m.pushUndo()
		m.edit(m.cur, pos{m.cur.row + 1, 0}, "")
	}
}

func (m *Model) deleteWord() {
	if m.hasSel() {
		m.backspace()
		return
	}
	if from := m.wordLeft(m.cur); from != m.cur {
		m.pushUndo()
		m.edit(from, m.cur, "")
	}
}

// mapRows 對 [a, b] 行套用 f（回傳 nil 表示該行不變），整批只算一筆 undo。
func (m *Model) mapRows(a, b int, f func([]rune) []rune) {
	var out [][]rune
	for r := a; r <= b; r++ {
		nl := f(m.lines[r])
		if nl == nil {
			continue
		}
		if out == nil {
			m.pushUndo()
			out = append([][]rune(nil), m.lines...)
		}
		d := len(nl) - len(m.lines[r])
		m.cur = shiftCol(m.cur, r, d)
		m.anchor = shiftCol(m.anchor, r, d)
		out[r] = nl
	}
	if out != nil {
		m.lines, m.dirty, m.typing, m.want = out, true, false, -1
	}
}

func shiftCol(p pos, row, d int) pos {
	if p.row == row && (d < 0 || p.col > 0) {
		p.col = max(0, p.col+d)
	}
	return p
}

// selRows 回傳受選取影響的行；選取結束在行首時不含最後那行。
func (m *Model) selRows() (int, int) {
	if !m.hasSel() {
		return m.cur.row, m.cur.row
	}
	a, b := m.selRange()
	if b.col == 0 && b.row > a.row {
		return a.row, b.row - 1
	}
	return a.row, b.row
}

// toggleComment 照 VSCode：非空白行都已註解就拿掉，否則把 "-- " 加在這些行最小縮排之後；空白行略過。
func (m *Model) toggleComment() {
	a, b := m.selRows()
	minIndent, allCommented := -1, true
	for r := a; r <= b; r++ {
		l := m.lines[r]
		if strings.TrimSpace(string(l)) == "" {
			continue
		}
		n := indentLen(l)
		if minIndent < 0 || n < minIndent {
			minIndent = n
		}
		allCommented = allCommented && len(l) >= n+2 && l[n] == '-' && l[n+1] == '-'
	}
	if minIndent < 0 {
		return
	}
	m.mapRows(a, b, func(l []rune) []rune {
		if strings.TrimSpace(string(l)) == "" {
			return nil
		}
		if !allCommented {
			return append(append(append([]rune(nil), l[:minIndent]...), []rune("-- ")...), l[minIndent:]...)
		}
		n := indentLen(l)
		k := n + 2
		if k < len(l) && l[k] == ' ' {
			k++
		}
		return append(append([]rune(nil), l[:n]...), l[k:]...)
	})
}

func indentLen(l []rune) int {
	n := 0
	for n < len(l) && (l[n] == ' ' || l[n] == '\t') {
		n++
	}
	return n
}

func (m *Model) indent() {
	a, b := m.selRows()
	m.mapRows(a, b, func(l []rune) []rune {
		if len(l) == 0 {
			return nil
		}
		return append([]rune("  "), l...)
	})
}

func (m *Model) unindent() {
	a, b := m.selRows()
	m.mapRows(a, b, func(l []rune) []rune {
		n := 0
		for n < 2 && n < len(l) && l[n] == ' ' {
			n++
		}
		if n == 0 && len(l) > 0 && l[0] == '\t' {
			n = 1
		}
		if n == 0 {
			return nil
		}
		return l[n:]
	})
}
