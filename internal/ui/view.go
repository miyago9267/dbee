package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

var redRev = lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Reverse(true)

// View 實作 tea.Model。
func (a App) View() tea.View {
	var s string
	if l, ok := a.layout(); !ok {
		s = "視窗太小，請放大到至少 50x14"
	} else {
		bh := a.h - 2
		left := append(box("1 連線", a.connLines(l.conns.w-2), l.conns.w, l.conns.h, a.focus == paneConns),
			box("1 資料庫", a.treeLines(l.tree.w-2), l.tree.w, l.tree.h, a.focus == paneTree)...)
		right := append(box("2 編輯區", strings.Split(a.ed.View(), "\n"), l.edit.w, l.edit.h, a.focus == paneEditor),
			a.resBox(l.res)...)
		rows := append(make([]string, 0, a.h), a.toolbarLine())
		for i := 0; i < bh; i++ {
			rows = append(rows, left[i]+right[i])
		}
		rows = append(rows, a.statusLine())
		if ob := a.ov.render(a.w, bh); ob != nil {
			r := a.overlayRect()
			overlayAt(rows, ob, r.x, r.y)
		}
		if a.menu.open {
			r := menuRect(a.menu, a.w, a.h)
			overlayAt(rows, a.menu.render(r), r.x, r.y)
		}
		s = strings.Join(rows, "\n")
	}
	v := tea.NewView(s)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeAllMotion
	return v
}

func (a App) connLines(w int) []string {
	var out []string
	for i, c := range a.conns {
		mark := "  "
		if i == a.active {
			mark = "* "
		}
		sel := i == a.connList.cur && a.focus == paneConns
		name, tag := mark+c.Name, ""
		if c.Prod {
			tag = " 正式"
		}
		switch {
		case sel:
			out = append(out, reverse.Render(fit(name, w-ansi.StringWidth(tag)))+redRev.Render(tag))
		case c.Prod:
			out = append(out, fit(name, w-ansi.StringWidth(tag))+red.Render(tag))
		default:
			out = append(out, name)
		}
	}
	return window(out, a.connList.top)
}

func (a App) treeLines(w int) []string {
	var out []string
	for _, tr := range a.treeRows() {
		it := a.tree[tr.item]
		var l string
		switch {
		case tr.col >= 0:
			out = append(out, dim.Render("      "+a.schema.Tables[it.table][tr.col]))
			continue
		case it.table != "" && a.expanded[it.table]:
			l = "  - " + it.table
		case it.table != "":
			l = "  + " + it.table
		case a.schema != nil && it.db == a.schema.Current && a.treeCollapsed:
			l = "+ " + it.db
		case a.schema != nil && it.db == a.schema.Current:
			l = "- " + it.db
		default:
			l = "+ " + it.db
		}
		if tr.item == a.treeList.cur && a.focus == paneTree {
			l = reverse.Render(fit(l, w))
		}
		out = append(out, l)
	}
	if len(out) == 0 {
		out = []string{dim.Render(" 連線後顯示")}
	}
	return window(out, a.treeList.top)
}

func window(lines []string, top int) []string {
	if top > len(lines) {
		return nil
	}
	return lines[top:]
}

func (a App) statusLine() string {
	st := a.status
	if a.sess != nil && a.active >= 0 {
		name := a.conns[a.active].Name
		if a.schema != nil {
			name += "/" + a.schema.Current
		}
		st = "[" + name + "] " + st
	}
	if a.statusErr {
		return red.Render(fit(st, a.w))
	}
	return dim.Render(fit(st, a.w))
}
