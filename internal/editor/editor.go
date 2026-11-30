// Package editor 是自寫的 SQL 編輯器 Bubble Tea 元件（支援選取、undo、補全）。
package editor

import (
	tea "charm.land/bubbletea/v2"
	_ "github.com/alecthomas/chroma/v2"
)

// Candidate 是一個補全候選。Kind 例如 keyword、table、column。
type Candidate struct{ Text, Kind string }

// CompletionSource 依目前前綴、全文與游標 offset 回傳候選。
type CompletionSource func(prefix string, text string, offset int) []Candidate

// Model 是編輯器狀態；使用 VSCode 風格、不分模式的按鍵。
type Model struct {
	text   string
	cursor int
	focus  bool
	source CompletionSource
}

// New 建立空的編輯器。
func New() Model { return Model{} }

// Value 回傳全文。
func (m Model) Value() string { return m.text }

// SetValue 取代全文並把游標移到結尾。
func (m *Model) SetValue(s string) {
	m.text = s
	m.cursor = len(s)
}

// CursorOffset 回傳游標的 byte offset。
func (m Model) CursorOffset() int { return m.cursor }

// SelectedText 回傳選取文字；沒有選取時 ok 為 false。
func (m Model) SelectedText() (string, bool) { return "", false }

// SetCompletionSource 設定補全來源。
func (m *Model) SetCompletionSource(s CompletionSource) { m.source = s }

// Focus 讓編輯器接收按鍵。
func (m *Model) Focus() { m.focus = true }

// Blur 讓編輯器停止接收按鍵。
func (m *Model) Blur() { m.focus = false }

// Update 處理訊息。
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) { return m, nil }

// View 回傳畫面字串。
func (m Model) View() string { return m.text }
