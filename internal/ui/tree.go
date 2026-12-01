package ui

import "maps"

// treeRow 是資料庫窗格的一個顯示列：col 為 -1 是項目列（a.tree[item]），否則是該資料表的第 col 個欄位列。
type treeRow struct{ item, col int }

// hidden 表示該項目因使用中資料庫收合而不顯示。
func (a App) hidden(i int) bool { return a.treeCollapsed && a.tree[i].table != "" }

func (a App) tableCols(i int) []string {
	if it := a.tree[i]; it.table != "" && a.expanded[it.table] && a.schema != nil && !a.hidden(i) {
		return a.schema.Tables[it.table]
	}
	return nil
}

func (a App) treeRows() []treeRow {
	rows := make([]treeRow, 0, len(a.tree))
	for i := range a.tree {
		if a.hidden(i) {
			continue
		}
		rows = append(rows, treeRow{i, -1})
		for c := range a.tableCols(i) {
			rows = append(rows, treeRow{i, c})
		}
	}
	return rows
}

// rowOf 把項目索引換成顯示列；treeList.top 以顯示列計，所有捲動都走這個換算。
func (a App) rowOf(i int) int {
	n := 0
	for j := 0; j < i && j < len(a.tree); j++ {
		if !a.hidden(j) {
			n += 1 + len(a.tableCols(j))
		}
	}
	return n
}

func (a App) totalRows() int { return a.rowOf(len(a.tree)) }

func (a App) treeH() int {
	l, _ := a.layout()
	return l.tree.h - 2
}

// treeFix 讓游標所在的顯示列落在可見視窗內，並把 top 限制在內容範圍。
func (a *App) treeFix() {
	h, t := a.treeH(), &a.treeList.top
	if h <= 0 {
		return
	}
	r := a.rowOf(a.treeList.cur)
	*t = min(*t, r)
	if r >= *t+h {
		*t = r - h + 1
	}
	*t = max(min(*t, a.totalRows()-h), 0)
}

// toggleCollapse 切換使用中資料庫的收合；收合時游標落在被藏起的列就移到資料庫列。
func (a *App) toggleCollapse() {
	a.treeCollapsed = !a.treeCollapsed
	if a.treeCollapsed && a.treeList.cur < len(a.tree) && a.hidden(a.treeList.cur) {
		for i, it := range a.tree {
			if it.table == "" && a.schema != nil && it.db == a.schema.Current {
				a.treeList.cur = i
			}
		}
	}
	a.treeFix()
}

func (a *App) toggleExpand(table string) {
	m := maps.Clone(a.expanded)
	if m == nil {
		m = map[string]bool{}
	}
	if m[table] {
		delete(m, table)
	} else {
		m[table] = true
	}
	a.expanded = m
	a.treeFix()
}

// pruneExpanded 只留下仍存在於 schema 的展開表。
func (a *App) pruneExpanded() {
	m := map[string]bool{}
	for t := range a.expanded {
		if _, ok := a.schema.Tables[t]; ok {
			m[t] = true
		}
	}
	a.expanded = m
}
