// Package ui 組合各元件成完整畫面。
package ui

import (
	_ "charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	_ "charm.land/lipgloss/v2"
)

// App 是頂層 Bubble Tea model。
type App struct{}

// New 建立 App。
func New() App { return App{} }

// Init 實作 tea.Model。
func (a App) Init() tea.Cmd { return nil }

// Update 實作 tea.Model；Ctrl+Q 離開。
func (a App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok && k.String() == "ctrl+q" {
		return a, tea.Quit
	}
	return a, nil
}

// View 實作 tea.Model。
func (a App) View() tea.View {
	return tea.NewView("dbee v0.1 開發中")
}
