package ui

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"
)

// uiState 是 ui.json 的格式；比例為 0 表示沒存過，用預設公式。
type uiState struct {
	Version   int     `json:"version"`
	LeftRatio float64 `json:"left_ratio,omitempty"`
	EditRatio float64 `json:"edit_ratio,omitempty"`
}

type uiSavedMsg struct{ err error }

func validRatio(r float64) bool { return r > 0 && r < 1 && !math.IsNaN(r) }

// loadUI 讀 ui.json；檔案不存在、壞掉、版本不符或比例不合法都回傳 0（用預設），不報錯。
func loadUI(path string) (left, edit float64) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, 0
	}
	var s uiState
	if json.Unmarshal(b, &s) != nil || s.Version != 1 {
		return 0, 0
	}
	if validRatio(s.LeftRatio) {
		left = s.LeftRatio
	}
	if validRatio(s.EditRatio) {
		edit = s.EditRatio
	}
	return
}

func saveUICmd(path string, left, edit float64) tea.Cmd {
	return func() tea.Msg { return uiSavedMsg{saveUI(path, left, edit)} }
}

func saveUI(path string, left, edit float64) error {
	b, err := json.Marshal(uiState{1, left, edit})
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".ui-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

func clamp(v, lo, hi int) int { return min(max(v, lo), hi) }

// resizeTo 依拖曳中的指標位置更新比例；回傳是否有變動。
func (a *App) resizeTo(x, y int) bool {
	l, ok := a.layout()
	if !ok {
		return false
	}
	bh := a.h - 2
	switch a.drag {
	case dragResizeV:
		lw := clamp(x-a.dragOff, 20, a.w-30)
		if lw == l.conns.w {
			return false
		}
		a.leftRatio = float64(lw) / float64(a.w)
	case dragResizeH:
		eh := clamp(y-a.dragOff-l.edit.y, 5, bh-5)
		if eh == l.edit.h {
			return false
		}
		a.editRatio = float64(eh) / float64(bh)
	}
	a.resize()
	return true
}
