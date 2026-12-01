package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// 單行輸入元件：文字以 rune 為單位、游標是 rune 索引；換行一律轉成空白。

var oneLineIn = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ")

func runesWidth(rs []rune) int { return ansi.StringWidth(string(rs)) }

// inputEdit 套用一個按鍵，回傳新文字、新游標與是否已處理。帶 Ctrl／Alt 的鍵只認 Ctrl+U。
func inputEdit(text string, cur int, m tea.KeyPressMsg) (string, int, bool) {
	rs := []rune(text)
	cur = min(max(cur, 0), len(rs))
	if m.Text != "" && m.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
		return inputInsert(rs, cur, m.Text)
	}
	switch m.String() {
	case "left":
		cur = max(cur-1, 0)
	case "right":
		cur = min(cur+1, len(rs))
	case "home":
		cur = 0
	case "end":
		cur = len(rs)
	case "backspace":
		if cur > 0 {
			rs, cur = append(rs[:cur-1], rs[cur:]...), cur-1
		}
	case "delete":
		if cur < len(rs) {
			rs = append(rs[:cur], rs[cur+1:]...)
		}
	case "ctrl+u":
		rs, cur = rs[cur:], 0
	default:
		return text, cur, false
	}
	return string(rs), cur, true
}

func inputInsert(rs []rune, cur int, s string) (string, int, bool) {
	ins := []rune(oneLineIn.Replace(s))
	out := make([]rune, 0, len(rs)+len(ins))
	out = append(append(append(out, rs[:cur]...), ins...), rs[cur:]...)
	return string(out), cur + len(ins), true
}

// inputStart 回傳可見視窗的第一個 rune：游標所在格要放得進寬度 w。
func inputStart(rs []rune, cur, w int) int {
	start := 0
	for start < cur && runesWidth(rs[start:cur]) > w-1 {
		start++
	}
	return start
}

// inputAt 把視窗內的欄位置 col 換成 rune 索引（點在文字之外就是尾端）。
func inputAt(text string, cur, w, col int) int {
	rs := []rune(text)
	cur = min(max(cur, 0), len(rs))
	acc := 0
	for i := inputStart(rs, cur, w); i < len(rs); i++ {
		acc += ansi.StringWidth(string(rs[i]))
		if col < acc {
			return i
		}
	}
	return len(rs)
}

// inputView 畫出寬度剛好 w 的一行；focused 時游標那格反白。
func inputView(text string, cur, w int, focused bool) string {
	rs := []rune(text)
	cur = min(max(cur, 0), len(rs))
	start := inputStart(rs, cur, w)
	line := string(rs[start:cur])
	if focused {
		at, rest := " ", ""
		if cur < len(rs) {
			at, rest = string(rs[cur]), string(rs[cur+1:])
		}
		line += reverse.Render(at) + rest
	} else {
		line += string(rs[cur:])
	}
	return fit(ansi.Truncate(line, w, ""), w)
}
