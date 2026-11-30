// Package editor 是自寫的 SQL 編輯器 Bubble Tea 元件（支援選取、undo、補全）。
package editor

import (
	tea "charm.land/bubbletea/v2"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"

	"github.com/miyago9267/dbee/internal/sqlparse"
)

// Candidate 是一個補全候選。Kind 例如 keyword、table、column。
type Candidate struct{ Text, Kind string }

// CompletionSource 依目前前綴、全文與游標 offset 回傳候選。
type CompletionSource func(prefix string, text string, offset int) []Candidate

// Model 是編輯器狀態；使用 VSCode 風格、不分模式的按鍵。
// 文字一行一個 []rune，各行建立後不再原地修改，undo 快照因此只需複製行的切片。
type Model struct {
	lines  [][]rune
	cur    pos
	anchor pos
	sel    bool // anchor 有效；anchor == cur 時等於沒有選取
	want   int  // 上下移動時記住的顯示欄，-1 表示未設定

	top, left, w, h int

	focus    bool
	source   CompletionSource
	comp     completion
	dragging bool

	undo, redo []snapshot
	typing     bool // 目前處於連續打字，可合併進同一筆 undo
	typeEnd    pos

	clip     string
	clipLine bool // clip 是整行複製，貼上時放在游標所在行之前

	dialect sqlparse.Dialect
	lexer   chroma.Lexer

	// 每次內容變動時由 refresh 重建的快取。
	dirty    bool
	text     string
	rowStart []int
	classes  [][]byte
	lexRuns  int
}

// New 建立空的編輯器。
func New() Model {
	m := Model{lines: [][]rune{{}}, want: -1, w: 80, h: 10}
	m.SetDialect(sqlparse.MySQL)
	return m
}

// Value 回傳全文。
func (m Model) Value() string { return m.text }

// SetValue 取代全文、把游標移到結尾，並清空 undo 歷史。
func (m *Model) SetValue(s string) {
	m.lines = toLines(clean(s))
	m.cur = pos{len(m.lines) - 1, len(m.lines[len(m.lines)-1])}
	m.sel, m.typing, m.want = false, false, -1
	m.undo, m.redo = nil, nil
	m.comp.open = false
	m.refresh()
	m.top, m.left = 0, 0
	m.ensureVisible()
}

// InsertText 在游標處插入文字（有選取時取代選取），可用 undo 還原。
func (m *Model) InsertText(s string) {
	m.insert(s)
	m.refresh()
	m.ensureVisible()
}

// SetSize 設定元件的總寬高（含行號）。
func (m *Model) SetSize(w, h int) {
	m.w, m.h = w, h
	m.ensureVisible()
}

// SetDialect 決定語法上色使用的 lexer（MySQL 或 PostgreSQL）。
func (m *Model) SetDialect(d sqlparse.Dialect) {
	m.dialect = d
	name := "mysql"
	if d == sqlparse.Postgres {
		name = "postgresql"
	}
	m.lexer = lexers.Get(name)
	m.refresh()
}

// CursorOffset 回傳游標在 Value() 中的 byte offset。
func (m Model) CursorOffset() int { return m.offset(m.cur) }

// SetCursorOffset 把游標移到 Value() 中的 byte offset 並取消選取。
func (m *Model) SetCursorOffset(off int) {
	off = max(0, min(off, len(m.text)))
	row := sort.Search(len(m.rowStart), func(i int) bool { return m.rowStart[i] > off }) - 1
	m.cur = pos{row, utf8.RuneCountInString(m.text[m.rowStart[row]:off])}
	m.sel, m.typing, m.want = false, false, -1
	m.comp.open = false
	m.ensureVisible()
}

// SelectedText 回傳選取文字；沒有選取時 ok 為 false。
func (m Model) SelectedText() (string, bool) {
	if !m.hasSel() {
		return "", false
	}
	a, b := m.selRange()
	return m.textBetween(a, b), true
}

// SelectedSpan 回傳選取範圍在 Value() 中的 byte offset 區間 [start, end)。
func (m Model) SelectedSpan() (start, end int, ok bool) {
	if !m.hasSel() {
		return 0, 0, false
	}
	a, b := m.selRange()
	return m.offset(a), m.offset(b), true
}

// SetCompletionSource 設定補全來源。
func (m *Model) SetCompletionSource(s CompletionSource) { m.source = s }

// CompletionOpen 回報補全視窗是否開著；父元件據此判斷 esc 是否已被補全吃掉。
func (m Model) CompletionOpen() bool { return m.comp.open }

// Focus 讓編輯器接收按鍵。
func (m *Model) Focus() { m.focus = true }

// Blur 讓編輯器停止接收按鍵，並關閉補全視窗。
func (m *Model) Blur() { m.focus, m.comp.open = false, false }

func (m Model) offset(p pos) int { return m.rowStart[p.row] + len(string(m.lines[p.row][:p.col])) }

// refresh 重建全文字串、行起點與語法類別；每次內容變動只呼叫一次。
func (m *Model) refresh() {
	parts := make([]string, len(m.lines))
	m.rowStart = make([]int, len(m.lines))
	n := 0
	for i, l := range m.lines {
		parts[i] = string(l)
		m.rowStart[i] = n
		n += len(parts[i]) + 1
	}
	m.text = strings.Join(parts, "\n")
	m.classes = tokenize(m.lexer, m.text, m.lines)
	m.dirty = false
	m.lexRuns++
}

// HasSelection 回報目前是否有選取文字。
func (m Model) HasSelection() bool { return m.hasSel() }

// HasClip 回報內部剪貼簿是否有內容。
func (m Model) HasClip() bool { return m.clip != "" }

// SelectAll 選取全文。
func (m *Model) SelectAll() {
	last := len(m.lines) - 1
	m.anchor, m.cur, m.sel, m.want = pos{}, pos{last, len(m.lines[last])}, true, -1
	m.comp.open = false
	m.ensureVisible()
}

// SelectWord 選取相對於編輯器左上角 (x, y) 處依 wordClass 連續的一段。
func (m *Model) SelectWord(x, y int) {
	p := m.posAt(x, y)
	l := m.lines[p.row]
	if len(l) == 0 {
		m.setSel(p, p)
		return
	}
	i := min(p.col, len(l)-1)
	c := wordClass(l[i])
	a, b := i, i+1
	for a > 0 && wordClass(l[a-1]) == c {
		a--
	}
	for b < len(l) && wordClass(l[b]) == c {
		b++
	}
	m.setSel(pos{p.row, a}, pos{p.row, b})
}

// SelectLine 選取 (x, y) 所在的整行（不含換行）。
func (m *Model) SelectLine(x, y int) {
	r := m.posAt(x, y).row
	m.setSel(pos{r, 0}, pos{r, len(m.lines[r])})
}

func (m *Model) setSel(a, b pos) {
	m.anchor, m.cur, m.sel, m.typing, m.want = a, b, true, false, -1
	m.comp.open = false
	m.ensureVisible()
}

// Copy 複製選取（沒有選取時複製游標所在行）到內部與系統剪貼簿。
func (m *Model) Copy() tea.Cmd { return m.clipboard(false) }

// Cut 與 Copy 相同，但會刪除被複製的內容。
func (m *Model) Cut() tea.Cmd { return m.clipboard(true) }

// Paste 貼上內部剪貼簿。
func (m *Model) Paste() {
	m.comp.open = false
	m.paste()
	m.refresh()
	m.ensureVisible()
}

func (m *Model) clipboard(cut bool) tea.Cmd {
	cmd := m.copy(cut)
	m.comp.open = false
	m.refresh()
	m.ensureVisible()
	return cmd
}
