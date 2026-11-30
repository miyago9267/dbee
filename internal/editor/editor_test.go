package editor

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/miyago9267/dbee/internal/sqlparse"
)

func newEd() Model {
	m := New()
	m.Focus()
	m.SetSize(40, 8)
	return m
}

func send(m Model, msgs ...tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd
	for _, msg := range msgs {
		m, cmd = m.Update(msg)
	}
	return m, cmd
}

func key(s string) tea.KeyPressMsg {
	switch s {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "shift+tab":
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "delete":
		return tea.KeyPressMsg{Code: tea.KeyDelete}
	case "left", "right", "up", "down", "home", "end", "pgup", "pgdown":
		codes := map[string]rune{"left": tea.KeyLeft, "right": tea.KeyRight, "up": tea.KeyUp, "down": tea.KeyDown,
			"home": tea.KeyHome, "end": tea.KeyEnd, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown}
		return tea.KeyPressMsg{Code: codes[s]}
	}
	// 修飾鍵組合，例如 ctrl+shift+left、ctrl+a
	k := tea.KeyPressMsg{}
	parts := strings.Split(s, "+")
	base := parts[len(parts)-1]
	for _, p := range parts[:len(parts)-1] {
		switch p {
		case "ctrl":
			k.Mod |= tea.ModCtrl
		case "shift":
			k.Mod |= tea.ModShift
		case "alt":
			k.Mod |= tea.ModAlt
		}
	}
	switch base {
	case "left":
		k.Code = tea.KeyLeft
	case "right":
		k.Code = tea.KeyRight
	case "home":
		k.Code = tea.KeyHome
	case "end":
		k.Code = tea.KeyEnd
	case "up":
		k.Code = tea.KeyUp
	case "down":
		k.Code = tea.KeyDown
	case "pgup":
		k.Code = tea.KeyPgUp
	case "pgdown":
		k.Code = tea.KeyPgDown
	case "backspace":
		k.Code = tea.KeyBackspace
	case "space":
		k.Code = tea.KeySpace
	default:
		k.Code = []rune(base)[0]
	}
	return k
}

func keys(m Model, ks ...string) Model {
	for _, s := range ks {
		m, _ = m.Update(key(s))
	}
	return m
}

func typeText(m Model, s string) Model {
	for _, r := range s {
		switch r {
		case '\n':
			m, _ = m.Update(key("enter"))
		case ' ':
			m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
		default:
			m, _ = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
	return m
}

func withText(s string) Model {
	m := newEd()
	m.SetValue(s)
	return m
}

func TestTypingAndNewline(t *testing.T) {
	m := typeText(newEd(), "select 1\n")
	if m.Value() != "select 1\n" {
		t.Fatalf("got %q", m.Value())
	}
	m = typeText(m, "from t")
	if m.Value() != "select 1\nfrom t" || m.CursorOffset() != len(m.Value()) {
		t.Fatalf("got %q off=%d", m.Value(), m.CursorOffset())
	}
}

func TestEnterKeepsIndent(t *testing.T) {
	m := withText("  foo")
	m = keys(m, "enter")
	if m.Value() != "  foo\n  " {
		t.Fatalf("got %q", m.Value())
	}
	// 游標在縮排中間只帶游標左邊的縮排
	m = withText("    x")
	m = keys(m, "home", "right", "right", "enter")
	if m.Value() != "  \n  "+"  x" {
		t.Fatalf("got %q", m.Value())
	}
}

func TestMovementKeys(t *testing.T) {
	m := withText("ab\ncde\nf")
	m = keys(m, "ctrl+home")
	if m.CursorOffset() != 0 {
		t.Fatal("ctrl+home")
	}
	m = keys(m, "down", "end")
	if m.CursorOffset() != 6 {
		t.Fatalf("down,end: %d", m.CursorOffset())
	}
	m = keys(m, "up")
	if m.CursorOffset() != 2 { // 目標欄 3 超過第一行長度，貼齊行尾
		t.Fatalf("up: %d", m.CursorOffset())
	}
	m = keys(m, "right")
	if m.CursorOffset() != 3 {
		t.Fatalf("right wraps: %d", m.CursorOffset())
	}
	m = keys(m, "left", "left")
	if m.CursorOffset() != 1 {
		t.Fatalf("left: %d", m.CursorOffset())
	}
	m = keys(m, "home")
	if m.CursorOffset() != 0 {
		t.Fatal("home")
	}
	m = keys(m, "ctrl+end")
	if m.CursorOffset() != len(m.Value()) {
		t.Fatal("ctrl+end")
	}
	m = keys(m, "pgup")
	if m.CursorOffset() != 0 { // 往上超過第一行就到文件開頭
		t.Fatalf("pgup: %d", m.CursorOffset())
	}
	m = keys(m, "pgdown")
	if m.CursorOffset() != len(m.Value()) {
		t.Fatalf("pgdown: %d", m.CursorOffset())
	}
}

func TestStickyColumnOnVerticalMove(t *testing.T) {
	m := withText("abcdef\nx\nabcdef")
	m = keys(m, "ctrl+home", "right", "right", "right", "down", "down")
	if m.CursorOffset() != 7+2+3 {
		t.Fatalf("got %d", m.CursorOffset())
	}
}

func TestWordMovement(t *testing.T) {
	m := withText("foo bar_1  baz")
	m = keys(m, "ctrl+home", "ctrl+right")
	if m.CursorOffset() != 4 {
		t.Fatalf("ctrl+right: %d", m.CursorOffset())
	}
	m = keys(m, "ctrl+right")
	if m.CursorOffset() != 11 {
		t.Fatalf("ctrl+right 2: %d", m.CursorOffset())
	}
	m = keys(m, "ctrl+left")
	if m.CursorOffset() != 4 {
		t.Fatalf("ctrl+left: %d", m.CursorOffset())
	}
}

func TestShiftSelection(t *testing.T) {
	m := withText("hello world")
	m = keys(m, "ctrl+home", "shift+right", "shift+right")
	if s, ok := m.SelectedText(); !ok || s != "he" {
		t.Fatalf("got %q %v", s, ok)
	}
	if a, b, ok := m.SelectedSpan(); !ok || a != 0 || b != 2 {
		t.Fatalf("span %d %d %v", a, b, ok)
	}
	m = keys(m, "ctrl+shift+right")
	if s, _ := m.SelectedText(); s != "hello " {
		t.Fatalf("word select %q", s)
	}
	m = keys(m, "shift+end")
	if s, _ := m.SelectedText(); s != "hello world" {
		t.Fatalf("%q", s)
	}
	m = keys(m, "left")
	if _, ok := m.SelectedText(); ok || m.CursorOffset() != 0 {
		t.Fatal("left should collapse to selection start")
	}
	m = keys(m, "shift+down")
	m = keys(m, "ctrl+shift+home")
	if _, ok := m.SelectedText(); ok {
		t.Fatal("empty selection should be none")
	}
}

func TestShiftSelectBackwardAndMultiline(t *testing.T) {
	m := withText("ab\ncd")
	m = keys(m, "shift+left", "shift+left", "shift+left")
	if s, ok := m.SelectedText(); !ok || s != "\ncd" {
		t.Fatalf("%q", s)
	}
	if a, b, _ := m.SelectedSpan(); a != 2 || b != 5 {
		t.Fatalf("span %d %d", a, b)
	}
	m = keys(m, "ctrl+a")
	if s, _ := m.SelectedText(); s != "ab\ncd" {
		t.Fatalf("select all %q", s)
	}
	m = keys(m, "ctrl+home", "shift+pgdown")
	if s, _ := m.SelectedText(); s != "ab\ncd" {
		t.Fatalf("shift+pgdown %q", s)
	}
}

func TestTypingReplacesSelection(t *testing.T) {
	m := withText("hello world")
	m = keys(m, "ctrl+a")
	m = typeText(m, "x")
	if m.Value() != "x" {
		t.Fatalf("got %q", m.Value())
	}
	m = keys(m, "ctrl+z")
	if m.Value() != "hello world" {
		t.Fatalf("undo got %q", m.Value())
	}
}

func TestBackspaceDelete(t *testing.T) {
	m := withText("ab\ncd")
	m = keys(m, "home", "backspace")
	if m.Value() != "abcd" || m.CursorOffset() != 2 {
		t.Fatalf("join: %q %d", m.Value(), m.CursorOffset())
	}
	m = keys(m, "delete")
	if m.Value() != "abd" {
		t.Fatalf("delete: %q", m.Value())
	}
	m = keys(m, "ctrl+a", "delete")
	if m.Value() != "" {
		t.Fatalf("delete selection: %q", m.Value())
	}
	m = withText("ab\ncd")
	m = keys(m, "ctrl+home", "end", "delete")
	if m.Value() != "abcd" {
		t.Fatalf("delete joins: %q", m.Value())
	}
}

func TestDeleteWord(t *testing.T) {
	m := withText("select foo_bar")
	m = keys(m, "ctrl+backspace")
	if m.Value() != "select " {
		t.Fatalf("ctrl+backspace: %q", m.Value())
	}
	m = keys(m, "ctrl+w")
	if m.Value() != "" {
		t.Fatalf("ctrl+w: %q", m.Value())
	}
	m = withText("a\nb")
	m = keys(m, "home", "ctrl+w")
	if m.Value() != "ab" {
		t.Fatalf("ctrl+w joins: %q", m.Value())
	}
	m = withText("a b")
	m = keys(m, "ctrl+h")
	if m.Value() != "a " {
		t.Fatalf("legacy ctrl+h: %q", m.Value())
	}
}

func TestCopyCutPaste(t *testing.T) {
	m := withText("hello world")
	m = keys(m, "ctrl+home", "shift+right", "shift+right", "shift+right", "shift+right", "shift+right")
	m, cmd := send(m, key("ctrl+c"))
	if cmd == nil || fmt.Sprint(cmd()) != "hello" {
		t.Fatalf("copy cmd: %v", cmd)
	}
	m = keys(m, "ctrl+end", "ctrl+v")
	if m.Value() != "hello worldhello" {
		t.Fatalf("paste: %q", m.Value())
	}
	m = keys(m, "ctrl+a")
	m, cmd = send(m, key("ctrl+x"))
	if m.Value() != "" || cmd == nil || fmt.Sprint(cmd()) != "hello worldhello" {
		t.Fatalf("cut: %q", m.Value())
	}
	m = keys(m, "ctrl+v")
	if m.Value() != "hello worldhello" {
		t.Fatalf("paste after cut: %q", m.Value())
	}
}

func TestCopyLineWithoutSelection(t *testing.T) {
	m := withText("one\ntwo\nthree")
	m = keys(m, "ctrl+home", "down", "right")
	m, cmd := send(m, key("ctrl+c"))
	if cmd == nil || fmt.Sprint(cmd()) != "two\n" {
		t.Fatalf("copy line: %v", cmd)
	}
	m = keys(m, "ctrl+v")
	if m.Value() != "one\ntwo\ntwo\nthree" {
		t.Fatalf("line paste goes above: %q", m.Value())
	}
	m = withText("one\ntwo\nthree")
	m = keys(m, "ctrl+home", "down")
	m, cmd = send(m, key("ctrl+x"))
	if m.Value() != "one\nthree" || fmt.Sprint(cmd()) != "two\n" {
		t.Fatalf("cut line: %q", m.Value())
	}
}

func TestPasteMsg(t *testing.T) {
	m := withText("a")
	m, _ = send(m, tea.PasteMsg{Content: "b\r\nc"})
	if m.Value() != "ab\nc" {
		t.Fatalf("got %q", m.Value())
	}
	m = keys(m, "ctrl+z")
	if m.Value() != "a" {
		t.Fatalf("undo paste: %q", m.Value())
	}
	m, _ = send(m, tea.PasteMsg{Content: "ZZ"})
	m = keys(m, "ctrl+a")
	m, _ = send(m, tea.PasteMsg{Content: "Q"})
	if m.Value() != "Q" {
		t.Fatalf("paste replaces selection: %q", m.Value())
	}
}

func TestInternalClipboardPreferred(t *testing.T) {
	m := withText("abc")
	m = keys(m, "ctrl+a", "ctrl+c", "ctrl+end", "ctrl+v")
	if m.Value() != "abcabc" {
		t.Fatalf("got %q", m.Value())
	}
}

func TestUndoRedoMerge(t *testing.T) {
	m := typeText(newEd(), "ab cd")
	m = keys(m, "ctrl+z")
	if m.Value() != "ab" {
		t.Fatalf("undo 1: %q", m.Value())
	}
	m = keys(m, "ctrl+z")
	if m.Value() != "" {
		t.Fatalf("undo 2: %q", m.Value())
	}
	m = keys(m, "ctrl+y")
	if m.Value() != "ab" {
		t.Fatalf("redo: %q", m.Value())
	}
	m = keys(m, "ctrl+shift+z")
	if m.Value() != "ab cd" {
		t.Fatalf("ctrl+shift+z redo: %q", m.Value())
	}
	if m.CursorOffset() != 5 {
		t.Fatalf("cursor restored %d", m.CursorOffset())
	}
}

func TestUndoBreaksOnCursorJumpAndNewline(t *testing.T) {
	m := typeText(newEd(), "abc")
	m = keys(m, "left")
	m = typeText(m, "X")
	m = keys(m, "ctrl+z")
	if m.Value() != "abc" {
		t.Fatalf("jump should break: %q", m.Value())
	}
	m = typeText(withText(""), "ab\ncd")
	m = keys(m, "ctrl+z")
	if m.Value() != "ab\n" {
		t.Fatalf("newline should break: %q", m.Value())
	}
}

func TestRedoClearedByEdit(t *testing.T) {
	m := typeText(newEd(), "ab")
	m = keys(m, "ctrl+z")
	m = typeText(m, "z")
	m = keys(m, "ctrl+y")
	if m.Value() != "z" {
		t.Fatalf("got %q", m.Value())
	}
}

func TestUndoLimit(t *testing.T) {
	m := newEd()
	for i := 0; i < 300; i++ {
		m = typeText(m, " ")
	}
	n := 0
	for ; n < 400; n++ {
		before := m.Value()
		m = keys(m, "ctrl+z")
		if m.Value() == before {
			break
		}
	}
	if n != 200 {
		t.Fatalf("undo depth %d, want 200", n)
	}
}

func TestCommentToggle(t *testing.T) {
	for _, k := range []string{"ctrl+/", "ctrl+_"} {
		m := withText("select 1")
		m = keys(m, k)
		if m.Value() != "-- select 1" {
			t.Fatalf("%s on: %q", k, m.Value())
		}
		m = keys(m, k)
		if m.Value() != "select 1" {
			t.Fatalf("%s off: %q", k, m.Value())
		}
	}
}

func TestCommentToggleMultiline(t *testing.T) {
	m := withText("a\nb\n-- c\nd")
	m = keys(m, "ctrl+home", "shift+down", "shift+down", "shift+down")
	m = keys(m, "ctrl+/")
	if m.Value() != "-- a\n-- b\n-- -- c\nd" {
		t.Fatalf("mixed -> comment all: %q", m.Value())
	}
	m = keys(m, "ctrl+/")
	if m.Value() != "a\nb\n-- c\nd" {
		t.Fatalf("uncomment: %q", m.Value())
	}
	// 選取結束在下一行行首時不含那一行
	m = withText("a\nb")
	m = keys(m, "ctrl+home", "shift+down", "ctrl+/")
	if m.Value() != "-- a\nb" {
		t.Fatalf("exclude trailing line: %q", m.Value())
	}
	if _, _, ok := m.SelectedSpan(); !ok {
		t.Fatal("selection kept")
	}
	m = keys(m, "ctrl+z")
	if m.Value() != "a\nb" {
		t.Fatalf("undo comment is one step: %q", m.Value())
	}
}

func TestCommentToggleVSCodeStyle(t *testing.T) {
	tests := []struct {
		name, in, once string
		back           bool // 再切換一次要回到原文
	}{
		{"min indent is used", "  a\n    b", "  -- a\n  --   b", true},
		{"blank lines skipped", "a\n\n  \nb", "-- a\n\n  \n-- b", true},
		{"already indented comment toggles off", "  -- a\n    -- b", "  a\n    b", false},
		{"comment without space", "  --a", "  a", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := keys(withText(tt.in), "ctrl+home", "ctrl+shift+end", "ctrl+/")
			if m.Value() != tt.once {
				t.Fatalf("got %q want %q", m.Value(), tt.once)
			}
			if got := keys(m, "ctrl+/").Value(); tt.back && got != tt.in {
				t.Fatalf("toggle back: %q want %q", got, tt.in)
			}
		})
	}
}

func TestCommentKeepsCursorOnText(t *testing.T) {
	m := withText("select 1")
	m = keys(m, "home", "right")
	m = keys(m, "ctrl+/")
	if m.CursorOffset() != 4 {
		t.Fatalf("got %d", m.CursorOffset())
	}
	m = keys(m, "ctrl+/")
	if m.CursorOffset() != 1 {
		t.Fatalf("got %d", m.CursorOffset())
	}
}

func TestIndent(t *testing.T) {
	m := withText("ab")
	m = keys(m, "home", "tab")
	if m.Value() != "  ab" || m.CursorOffset() != 2 {
		t.Fatalf("tab: %q %d", m.Value(), m.CursorOffset())
	}
	m = keys(m, "shift+tab")
	if m.Value() != "ab" || m.CursorOffset() != 0 {
		t.Fatalf("shift+tab: %q %d", m.Value(), m.CursorOffset())
	}
	m = keys(m, "shift+tab")
	if m.Value() != "ab" {
		t.Fatalf("shift+tab nothing to remove: %q", m.Value())
	}
}

func TestIndentMultiline(t *testing.T) {
	m := withText("a\n\nb")
	m = keys(m, "ctrl+a", "tab")
	if m.Value() != "  a\n\n  b" {
		t.Fatalf("indent: %q", m.Value())
	}
	if s, ok := m.SelectedText(); !ok || s != "  a\n\n  b" {
		t.Fatalf("selection follows: %q", s)
	}
	m = keys(m, "shift+tab")
	if m.Value() != "a\n\nb" {
		t.Fatalf("unindent: %q", m.Value())
	}
}

func TestChineseWidthAndByteOffset(t *testing.T) {
	m := withText("你好a")
	m = keys(m, "ctrl+home", "right")
	if m.CursorOffset() != 3 {
		t.Fatalf("offset %d", m.CursorOffset())
	}
	m = keys(m, "shift+right")
	if a, b, ok := m.SelectedSpan(); !ok || a != 3 || b != 6 {
		t.Fatalf("span %d %d", a, b)
	}
	m = withText("中文\n日本")
	m = keys(m, "up", "end")
	if m.CursorOffset() != 6 {
		t.Fatalf("offset %d", m.CursorOffset())
	}
	m = keys(m, "down")
	// 顯示欄 4 在第二行也是行尾
	if m.CursorOffset() != 7+6 {
		t.Fatalf("down %d", m.CursorOffset())
	}
	if got := m.Value()[:m.CursorOffset()]; got != "中文\n日本" {
		t.Fatalf("prefix %q", got)
	}
}

func TestViewWidth(t *testing.T) {
	m := newEd()
	m.SetSize(20, 3)
	m.SetValue("你好世界\nselect 'x' -- hi")
	lines := strings.Split(m.View(), "\n")
	if len(lines) != 3 {
		t.Fatalf("rows %d", len(lines))
	}
	for i, l := range lines {
		if w := ansi.StringWidth(l); w != 20 {
			t.Fatalf("row %d width %d", i, w)
		}
	}
	first := ansi.Strip(lines[0])
	if !strings.Contains(first, "你好世界") || !strings.HasPrefix(first, " 1 ") {
		t.Fatalf("first row %q", first)
	}
}

func TestViewHorizontalScroll(t *testing.T) {
	m := newEd()
	m.SetSize(12, 2)
	m.SetValue("你好世界你好世界") // 16 欄寬，文字區 9 欄
	lines := strings.Split(ansi.Strip(m.View()), "\n")
	if w := ansi.StringWidth(lines[0]); w != 12 {
		t.Fatalf("width %d", w)
	}
	if !strings.Contains(lines[0], "界") || strings.Contains(lines[0], "你好世界你好世界") {
		t.Fatalf("scrolled row %q", lines[0])
	}
}

func TestViewVerticalScrollAndWheel(t *testing.T) {
	m := newEd()
	m.SetSize(20, 3)
	m.SetValue("1\n2\n3\n4\n5\n6")
	v := ansi.Strip(m.View())
	if !strings.Contains(v, "6") || strings.Contains(v, " 1 1") {
		t.Fatalf("cursor line should be visible: %q", v)
	}
	m, _ = send(m, tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	rows := strings.Split(ansi.Strip(m.View()), "\n")
	if !strings.HasPrefix(strings.TrimSpace(rows[0]), "1") {
		t.Fatalf("wheel up should scroll to top: %q", rows)
	}
	m, _ = send(m, tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	rows = strings.Split(ansi.Strip(m.View()), "\n")
	if !strings.HasPrefix(strings.TrimSpace(rows[0]), "4") {
		t.Fatalf("wheel down: %q", rows)
	}
}

func TestSyntaxStyles(t *testing.T) {
	m := newEd()
	m.SetValue("SELECT 'a', 4242 -- c\n+")
	v := m.View()
	for _, tok := range []string{"SELECT", "'a'", "4242", "-- c", "+"} {
		if !strings.Contains(v, tok) {
			t.Fatalf("missing %q in %q", tok, ansi.Strip(v))
		}
	}
	// 每種 token 類別的樣式互不相同
	seen := map[string]string{}
	for class, s := range map[string]string{"kw": "SELECT", "str": "'a'", "num": "4242", "cmt": "-- c", "op": "+"} {
		i := strings.Index(v, s)
		j := strings.LastIndex(v[:i], "\x1b[")
		if i < 0 || j < 0 {
			t.Fatalf("%s: no style before %q", class, s)
		}
		seq := v[j:i]
		if prev, dup := seen[seq]; dup {
			t.Fatalf("%s and %s share style %q", class, prev, seq)
		}
		seen[seq] = class
	}
	if got := ansi.Strip(m.View()); !strings.Contains(got, "SELECT 'a', 4242 -- c") {
		t.Fatalf("text intact: %q", got)
	}
}

func TestDialectLexers(t *testing.T) {
	m := newEd()
	m.SetDialect(sqlparse.Postgres)
	m.SetValue("select $$a$$")
	if ansi.Strip(m.View()) == "" || m.lexer == nil {
		t.Fatal("postgres lexer missing")
	}
	m.SetDialect(sqlparse.MySQL)
	if m.lexer == nil {
		t.Fatal("mysql lexer missing")
	}
}

func TestLexOncePerChange(t *testing.T) {
	m := typeText(newEd(), "a")
	n := m.lexRuns
	m.View()
	m.View()
	if m.lexRuns != n {
		t.Fatal("View must not re-lex")
	}
	m = keys(m, "left")
	if m.lexRuns != n {
		t.Fatal("cursor move must not re-lex")
	}
	m = withText("a\nb\nc")
	n = m.lexRuns
	m = keys(m, "ctrl+a", "ctrl+/")
	if m.lexRuns != n+1 {
		t.Fatalf("multi-line edit lexed %d times", m.lexRuns-n)
	}
}

func TestSelectionBackground(t *testing.T) {
	m := newEd()
	m.SetValue("abcd")
	plain := m.View()
	m = keys(m, "shift+left", "shift+left")
	if m.View() == plain {
		t.Fatal("selection should change rendering")
	}
	if ansi.Strip(m.View()) != ansi.Strip(plain) {
		t.Fatal("selection must not change text")
	}
}

func TestMouse(t *testing.T) {
	m := newEd()
	m.SetSize(30, 5)
	m.SetValue("hello\n你好吗")
	g := m.gutterWidth()
	m, _ = send(m, tea.MouseClickMsg{X: g + 2, Y: 0, Button: tea.MouseLeft})
	if m.CursorOffset() != 2 {
		t.Fatalf("click: %d", m.CursorOffset())
	}
	m, _ = send(m, tea.MouseMotionMsg{X: g + 4, Y: 1, Button: tea.MouseLeft})
	if s, ok := m.SelectedText(); !ok || s != "llo\n你好" {
		t.Fatalf("drag: %q %v", s, ok)
	}
	m, _ = send(m, tea.MouseReleaseMsg{X: g + 4, Y: 1, Button: tea.MouseLeft})
	m, _ = send(m, tea.MouseMotionMsg{X: 0, Y: 0, Button: tea.MouseLeft})
	if s, _ := m.SelectedText(); s != "llo\n你好" {
		t.Fatal("motion after release must not extend selection")
	}
	// 點在寬字元右半邊與超出行尾
	m, _ = send(m, tea.MouseClickMsg{X: g + 3, Y: 1, Button: tea.MouseLeft})
	if m.CursorOffset() != 6+6 {
		t.Fatalf("click wide: %d", m.CursorOffset())
	}
	m, _ = send(m, tea.MouseClickMsg{X: g + 20, Y: 9, Button: tea.MouseLeft})
	if m.CursorOffset() != len(m.Value()) {
		t.Fatalf("click past end: %d", m.CursorOffset())
	}
	if _, ok := m.SelectedText(); ok {
		t.Fatal("click clears selection")
	}
}

func TestBlurIgnoresKeys(t *testing.T) {
	m := newEd()
	m.Blur()
	m = typeText(m, "x")
	if m.Value() != "" {
		t.Fatal("blurred editor must ignore keys")
	}
}

func TestInsertText(t *testing.T) {
	m := withText("ab")
	m.InsertText("X\nY")
	if m.Value() != "abX\nY" {
		t.Fatalf("got %q", m.Value())
	}
	m = keys(m, "ctrl+z")
	if m.Value() != "ab" {
		t.Fatalf("undo: %q", m.Value())
	}
}

func TestSetValueResetsHistory(t *testing.T) {
	m := typeText(newEd(), "abc")
	m.SetValue("zzz")
	m = keys(m, "ctrl+z")
	if m.Value() != "zzz" {
		t.Fatalf("got %q", m.Value())
	}
}

// ---- 補全 ----

func kwSource(prefix, text string, offset int) []Candidate {
	return KeywordCandidates(prefix, sqlparse.MySQL)
}

func compEd() Model {
	m := newEd()
	m.SetCompletionSource(kwSource)
	return m
}

func TestKeywordCandidates(t *testing.T) {
	got := KeywordCandidates("sel", sqlparse.MySQL)
	if len(got) == 0 || got[0].Text != "SELECT" || got[0].Kind != "keyword" {
		t.Fatalf("%v", got)
	}
	if len(KeywordCandidates("zzzz", sqlparse.MySQL)) != 0 {
		t.Fatal("no match expected")
	}
	if len(KeywordCandidates("", sqlparse.Postgres)) < 50 {
		t.Fatal("empty prefix lists all")
	}
	hasPG := false
	for _, c := range KeywordCandidates("ret", sqlparse.Postgres) {
		hasPG = hasPG || c.Text == "RETURNING"
	}
	if !hasPG {
		t.Fatal("RETURNING for postgres")
	}
}

func TestCompletionAutoOpenOnSecondChar(t *testing.T) {
	m := compEd()
	m = typeText(m, "s")
	if m.CompletionOpen() {
		t.Fatal("1 char should not open")
	}
	m = typeText(m, "e")
	if !m.CompletionOpen() {
		t.Fatal("2nd char should open")
	}
	v := ansi.Strip(m.View())
	if !strings.Contains(v, "SELECT") || !strings.Contains(v, "keyword") {
		t.Fatalf("popup missing: %q", v)
	}
}

func TestCompletionAcceptReplacesPrefix(t *testing.T) {
	for _, accept := range []string{"tab", "enter"} {
		m := compEd()
		m = typeText(m, "x sel")
		m = keys(m, accept)
		if m.Value() != "x SELECT" || m.CompletionOpen() {
			t.Fatalf("%s: %q open=%v", accept, m.Value(), m.CompletionOpen())
		}
		if m.CursorOffset() != len("x SELECT") {
			t.Fatal("cursor after accept")
		}
		m = keys(m, "ctrl+z")
		if m.Value() != "x sel" {
			t.Fatalf("undo accept: %q", m.Value())
		}
	}
}

func TestCompletionNavigation(t *testing.T) {
	m := compEd()
	m = typeText(m, "se")
	first := KeywordCandidates("se", sqlparse.MySQL)
	if len(first) < 2 {
		t.Skip("need 2 candidates")
	}
	m = keys(m, "down", "tab")
	if m.Value() != first[1].Text {
		t.Fatalf("got %q want %q", m.Value(), first[1].Text)
	}
	m = compEd()
	m = typeText(m, "se")
	m = keys(m, "down", "up", "tab")
	if m.Value() != first[0].Text {
		t.Fatalf("got %q", m.Value())
	}
	m = compEd()
	m = typeText(m, "se")
	m = keys(m, "up", "tab") // 不繞回，停在第一筆
	if m.Value() != first[0].Text {
		t.Fatalf("up at top: %q", m.Value())
	}
}

func TestCompletionEscAndClosing(t *testing.T) {
	m := compEd()
	m = typeText(m, "se")
	m = keys(m, "esc")
	if m.CompletionOpen() || m.Value() != "se" {
		t.Fatalf("esc: open=%v %q", m.CompletionOpen(), m.Value())
	}
	m = typeText(m, "l")
	if m.CompletionOpen() {
		t.Fatal("only the 2nd char auto-opens")
	}
	m = typeText(compEd(), "se")
	m = typeText(m, " ")
	if m.CompletionOpen() {
		t.Fatal("space closes")
	}
	m = typeText(compEd(), "se")
	m = keys(m, "left")
	if m.CompletionOpen() {
		t.Fatal("cursor move closes")
	}
	m = typeText(compEd(), "sel")
	m = keys(m, "backspace")
	if !m.CompletionOpen() {
		t.Fatal("backspace keeps open while prefix remains")
	}
	m = keys(m, "backspace", "backspace")
	if m.CompletionOpen() {
		t.Fatal("empty prefix closes")
	}
}

func TestCompletionNarrowsWithTyping(t *testing.T) {
	m := compEd()
	m = typeText(m, "sel")
	m = keys(m, "tab")
	if m.Value() != "SELECT" {
		t.Fatalf("got %q", m.Value())
	}
}

func TestCompletionManualTriggers(t *testing.T) {
	for _, k := range []string{"ctrl+space", "ctrl+@"} {
		m := compEd()
		m = typeText(m, "s")
		m = keys(m, k)
		if !m.CompletionOpen() {
			t.Fatalf("%s should open", k)
		}
	}
}

func TestCompletionDotPrefixAndSourceArgs(t *testing.T) {
	var gotPrefix, gotText string
	var gotOff int
	m := newEd()
	m.SetCompletionSource(func(p, text string, off int) []Candidate {
		gotPrefix, gotText, gotOff = p, text, off
		return []Candidate{{"user_id", "column"}, {"user_name", "column"}}
	})
	m = typeText(m, "select 中.us")
	if !m.CompletionOpen() || gotPrefix != "us" || gotText != "select 中.us" || gotOff != len("select 中.us") {
		t.Fatalf("prefix=%q text=%q off=%d open=%v", gotPrefix, gotText, gotOff, m.CompletionOpen())
	}
	m = keys(m, "tab")
	if m.Value() != "select 中.user_id" {
		t.Fatalf("got %q", m.Value())
	}
	m = keys(m, "ctrl+z")
	m = typeText(m, "")
	m = keys(m, "ctrl+a", "delete")
	m = typeText(m, "t.")
	m = keys(m, "ctrl+space")
	if gotPrefix != "" || !m.CompletionOpen() {
		t.Fatalf("manual after dot: prefix=%q", gotPrefix)
	}
}

func TestCompletionMaxEightAndNoSource(t *testing.T) {
	m := newEd()
	m = typeText(m, "se")
	if m.CompletionOpen() {
		t.Fatal("no source -> never open")
	}
	m = compEd()
	m.SetSize(40, 20)
	m = typeText(m, "")
	m = keys(m, "ctrl+space")
	rows := 0
	for _, l := range strings.Split(ansi.Strip(m.View()), "\n") {
		if strings.Contains(l, "keyword") {
			rows++
		}
	}
	if rows != 8 {
		t.Fatalf("popup rows %d, want 8", rows)
	}
}

func TestCompletionPopupFlipsAboveWhenNoRoom(t *testing.T) {
	m := compEd()
	m.SetSize(40, 10)
	m.SetValue("1\n2\n3\n4\n5\n6\n7\n8\n9\nse")
	m = keys(m, "ctrl+end", "ctrl+space")
	v := ansi.Strip(m.View())
	if n := len(strings.Split(v, "\n")); n != 10 {
		t.Fatalf("view rows %d", n)
	}
	if !strings.Contains(v, "keyword") {
		t.Fatal("popup should still be visible")
	}
}

func TestCompletionNoExactOnly(t *testing.T) {
	m := compEd()
	m = typeText(m, "from")
	// 已完整打出，候選只剩自己時不應攔截 enter
	m = keys(m, "enter")
	if m.Value() != "from\n" || m.CompletionOpen() {
		t.Fatalf("enter should insert newline: %q", m.Value())
	}
}

func click(x, y int) tea.MouseClickMsg { return tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft} }

func TestPopupRectAndClickAccept(t *testing.T) {
	m := compEd()
	if _, _, _, _, ok := m.PopupRect(); ok {
		t.Fatal("no popup yet")
	}
	m = typeText(m, "x ")
	m = keys(m, "ctrl+space")
	x, y, w, h, ok := m.PopupRect()
	if !ok || h < 2 || w <= 0 {
		t.Fatalf("rect %d %d %d %d %v", x, y, w, h, ok)
	}
	rows := strings.Split(ansi.Strip(m.View()), "\n")
	if !strings.Contains(rows[y+1], m.comp.items[1].Text) {
		t.Fatalf("row %q should show item 2", rows[y+1])
	}
	want := m.comp.items[1].Text
	m, _ = send(m, click(x+1, y+1))
	if m.Value() != "x "+want || m.CompletionOpen() {
		t.Fatalf("click accept: %q open=%v", m.Value(), m.CompletionOpen())
	}
}

func TestPopupWheelAndClickOutside(t *testing.T) {
	m := compEd()
	m.SetSize(40, 20)
	m = typeText(m, "")
	m = keys(m, "ctrl+space")
	x, y, _, _, _ := m.PopupRect()
	wheel := func(b tea.MouseButton) tea.MouseWheelMsg { return tea.MouseWheelMsg{X: x + 1, Y: y, Button: b} }
	m, _ = send(m, wheel(tea.MouseWheelDown))
	if m.comp.idx != 1 {
		t.Fatalf("idx %d", m.comp.idx)
	}
	for range 200 {
		m, _ = send(m, wheel(tea.MouseWheelDown))
	}
	if m.comp.idx != len(m.comp.items)-1 {
		t.Fatalf("idx should clamp at last: %d", m.comp.idx)
	}
	m, _ = send(m, wheel(tea.MouseWheelUp))
	if m.comp.idx != len(m.comp.items)-2 || !m.CompletionOpen() {
		t.Fatalf("wheel up idx %d", m.comp.idx)
	}
	m, _ = send(m, click(m.w-1, m.h-1))
	if m.CompletionOpen() {
		t.Fatal("click outside should close")
	}
}

func TestSelectWordAndLine(t *testing.T) {
	m := newEd()
	m.SetValue("SELECT user_id FROM  t\n你好 abc")
	g := m.gutterWidth()
	sel := func() string { s, _ := m.SelectedText(); return s }
	m.SelectWord(g+9, 0)
	if sel() != "user_id" {
		t.Fatalf("word %q", sel())
	}
	m.SelectWord(g+20, 0)
	if sel() != "  " {
		t.Fatalf("space %q", sel())
	}
	m.SelectWord(g+1, 1)
	if sel() != "你好" {
		t.Fatalf("cjk %q", sel())
	}
	m.SelectLine(g+3, 0)
	if sel() != "SELECT user_id FROM  t" {
		t.Fatalf("line %q", sel())
	}
	if !m.HasSelection() {
		t.Fatal("HasSelection")
	}
}

func TestClipboardMethods(t *testing.T) {
	m := newEd()
	m.SetValue("abc def")
	if m.HasSelection() || m.HasClip() {
		t.Fatal("fresh")
	}
	m.SelectAll()
	if cmd := m.Copy(); cmd == nil || !m.HasClip() {
		t.Fatal("copy")
	}
	if cmd := m.Cut(); cmd == nil || m.Value() != "" {
		t.Fatalf("cut %q", m.Value())
	}
	m.Paste()
	m.Paste()
	if m.Value() != "abc defabc def" {
		t.Fatalf("paste %q", m.Value())
	}
	m = keys(m, "ctrl+z")
	if m.Value() != "abc def" {
		t.Fatalf("undo %q", m.Value())
	}
}
