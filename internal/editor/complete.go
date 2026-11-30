package editor

import "strings"

const maxPopup = 8

type completion struct {
	open  bool
	items []Candidate
	idx   int
	start int // 前綴在游標所在行的起始字元欄
}

// prefix 回傳游標前連續的識別字字元（字母、數字、_）；遇到點號就停，所以 t.us 的前綴是 us。
func (m *Model) prefix() []rune {
	l := m.lines[m.cur.row]
	i := m.cur.col
	for i > 0 && isIdent(l[i-1]) {
		i--
	}
	return l[i:m.cur.col]
}

func (m *Model) fetchCompletion() {
	m.comp.open = false
	if m.source == nil {
		return
	}
	p := string(m.prefix())
	var items []Candidate
	for _, c := range m.source(p, m.text, m.offset(m.cur)) {
		if p == "" || !strings.EqualFold(c.Text, p) {
			items = append(items, c)
		}
	}
	if len(items) > 0 {
		m.comp = completion{open: true, items: items, start: m.cur.col - len([]rune(p))}
	}
}

// reopenIf 在補全已開著時，於刪除字元後依新的前綴重新取候選。
func (m *Model) reopenIf(was bool) {
	if !was {
		return
	}
	m.refresh()
	if len(m.prefix()) > 0 {
		m.fetchCompletion()
	}
}

func (m *Model) accept() {
	c := m.comp.items[m.comp.idx]
	from := pos{m.cur.row, m.comp.start}
	m.comp.open, m.typing = false, false
	m.pushUndo()
	m.edit(from, m.cur, c.Text)
}
