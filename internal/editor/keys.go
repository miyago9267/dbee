package editor

import (
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

const wheelStep = 3

// Update 處理按鍵、貼上與滑鼠訊息；滑鼠座標需已換算成相對於編輯器左上角。
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd
	switch e := msg.(type) {
	case tea.KeyPressMsg:
		if !m.focus {
			return m, nil
		}
		cmd = m.key(e)
		m.ensureVisible()
	case tea.PasteMsg:
		if !m.focus {
			return m, nil
		}
		m.insert(e.Content)
		m.ensureVisible()
	case tea.MouseClickMsg, tea.MouseMotionMsg, tea.MouseReleaseMsg, tea.MouseWheelMsg:
		m.mouse(e.(tea.MouseMsg))
	default:
		return m, nil
	}
	if m.dirty {
		m.refresh()
	}
	return m, cmd
}

func typedText(k tea.KeyPressMsg) string {
	if k.Mod&(tea.ModCtrl|tea.ModAlt|tea.ModMeta|tea.ModSuper) != 0 {
		return ""
	}
	t := k.Text
	if s := k.String(); t == "" {
		switch {
		case s == "space":
			t = " "
		case utf8.RuneCountInString(s) == 1:
			t = s
		}
	}
	for _, r := range t {
		if !unicode.IsGraphic(r) {
			return ""
		}
	}
	return t
}

func (m *Model) key(k tea.KeyPressMsg) tea.Cmd {
	s := k.String()
	if m.comp.open {
		switch s {
		case "up":
			m.comp.idx = max(0, m.comp.idx-1)
			return nil
		case "down":
			m.comp.idx = min(len(m.comp.items)-1, m.comp.idx+1)
			return nil
		case "tab", "enter":
			m.accept()
			return nil
		case "esc":
			m.comp.open = false
			return nil
		}
	}
	if t := typedText(k); t != "" {
		m.typeText(t)
		return nil
	}
	wasOpen := m.comp.open
	m.comp.open, m.typing = false, false
	switch s {
	case "enter":
		m.newline()
	case "tab":
		if m.hasSel() {
			m.indent()
		} else {
			m.insert("  ")
		}
	case "shift+tab":
		m.unindent()
	case "backspace":
		m.backspace()
		m.reopenIf(wasOpen)
	case "delete":
		m.del()
	case "ctrl+backspace", "alt+backspace", "ctrl+w", "ctrl+h":
		m.deleteWord()
	case "ctrl+a":
		last := len(m.lines) - 1
		m.anchor, m.cur, m.sel, m.want = pos{}, pos{last, len(m.lines[last])}, true, -1
	case "ctrl+c":
		return m.copy(false)
	case "ctrl+x":
		return m.copy(true)
	case "ctrl+v":
		m.paste()
	case "ctrl+z":
		m.undoStep()
	case "ctrl+y", "ctrl+shift+z":
		m.redoStep()
	case "ctrl+/", "ctrl+_":
		m.toggleComment()
	case "ctrl+space", "ctrl+@":
		m.refresh()
		m.fetchCompletion()
	default:
		m.move(s)
	}
	return nil
}

// typeText 處理一般輸入：連續打字合併成一筆 undo，遇到空白、換行或游標跳開就斷開。
func (m *Model) typeText(t string) {
	r, _ := utf8.DecodeRuneInString(t)
	if !(m.typing && !m.hasSel() && m.cur == m.typeEnd && !unicode.IsSpace(r)) {
		m.pushUndo()
	}
	m.replaceSel(t)
	m.typing, m.typeEnd = true, m.cur
	m.refresh()
	if utf8.RuneCountInString(t) != 1 || !isIdent(r) {
		m.comp.open = false
		return
	}
	if n := len(m.prefix()); m.comp.open && n >= 1 || n == 2 && !unicode.IsDigit(m.prefix()[0]) {
		m.fetchCompletion()
	}
}

func (m *Model) newline() {
	from := m.cur
	if m.hasSel() {
		from, _ = m.selRange()
	}
	l := m.lines[from.row]
	i := 0
	for i < from.col && (l[i] == ' ' || l[i] == '\t') {
		i++
	}
	m.insert("\n" + string(l[:i]))
}

func (m *Model) copy(cut bool) tea.Cmd {
	if m.hasSel() {
		a, b := m.selRange()
		m.clip, m.clipLine = m.textBetween(a, b), false
		if cut {
			m.pushUndo()
			m.edit(a, b, "")
		}
	} else {
		r := m.cur.row
		m.clip, m.clipLine = string(m.lines[r])+"\n", true
		if cut {
			m.pushUndo()
			m.deleteRow(r)
		}
	}
	return tea.SetClipboard(m.clip)
}

func (m *Model) paste() {
	switch {
	case m.clip == "":
	case m.clipLine && !m.hasSel():
		m.pushUndo()
		row, col := m.cur.row, m.cur.col
		m.edit(pos{row, 0}, pos{row, 0}, m.clip)
		m.cur = pos{row + 1, col}
	default:
		m.insert(m.clip)
	}
}

func (m *Model) posAt(x, y int) pos {
	row := min(max(m.top+y, 0), len(m.lines)-1)
	return pos{row, m.colAt(row, max(x-m.gutterWidth()+m.left, 0))}
}

func (m *Model) mouse(msg tea.MouseMsg) {
	e := msg.Mouse()
	if m.popupMouse(msg) {
		return
	}
	switch msg.(type) {
	case tea.MouseClickMsg:
		switch e.Button {
		case tea.MouseLeft:
			m.cur = m.posAt(e.X, e.Y)
			m.anchor, m.sel, m.dragging, m.typing, m.want = m.cur, true, true, false, -1
			m.comp.open = false
			m.ensureVisible()
		}
	case tea.MouseMotionMsg:
		if m.dragging && e.Button == tea.MouseLeft {
			m.cur = m.posAt(e.X, e.Y)
			m.ensureVisible()
		}
	case tea.MouseReleaseMsg:
		m.dragging = false
	case tea.MouseWheelMsg:
		switch e.Button {
		case tea.MouseWheelUp:
			m.top = max(m.top-wheelStep, 0)
		case tea.MouseWheelDown:
			m.top = max(min(m.top+wheelStep, len(m.lines)-m.h), 0)
		case tea.MouseWheelLeft:
			m.left = max(m.left-wheelStep, 0)
		case tea.MouseWheelRight:
			m.left += wheelStep
		}
	}
}

// popupMouse 處理補全視窗上的單擊（接受候選）與滾輪（移動候選）；回傳是否已處理。
func (m *Model) popupMouse(msg tea.MouseMsg) bool {
	x, y, w, h, ok := m.PopupRect()
	e := msg.Mouse()
	if !ok || e.X < x || e.X >= x+w || e.Y < y || e.Y >= y+h {
		return false
	}
	switch msg.(type) {
	case tea.MouseClickMsg:
		if e.Button != tea.MouseLeft {
			return false
		}
		p, _ := m.popupLayout()
		m.comp.idx = p.first + e.Y - y
		m.accept()
		m.ensureVisible()
		return true
	case tea.MouseWheelMsg:
		switch e.Button {
		case tea.MouseWheelUp:
			m.comp.idx = max(0, m.comp.idx-1)
			return true
		case tea.MouseWheelDown:
			m.comp.idx = min(len(m.comp.items)-1, m.comp.idx+1)
			return true
		}
	}
	return false
}

func (m *Model) ensureVisible() {
	if m.h <= 0 {
		return
	}
	if m.cur.row < m.top {
		m.top = m.cur.row
	} else if m.cur.row >= m.top+m.h {
		m.top = m.cur.row - m.h + 1
	}
	tw := m.w - m.gutterWidth()
	if tw <= 0 {
		return
	}
	cx, cw := m.dispCol(m.cur), 1
	if l := m.lines[m.cur.row]; m.cur.col < len(l) {
		cw = max(cellW(l[m.cur.col]), 1)
	}
	if cx < m.left {
		m.left = cx
	} else if cx+cw > m.left+tw {
		m.left = cx + cw - tw
	}
}
