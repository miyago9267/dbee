package ui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/miyago9267/dbee/internal/db"
)

// totalPages 是 ceil(總筆數/頁大小)，0 筆為 1 頁。
func totalPages(n int64) int {
	if n <= 0 {
		return 1
	}
	return int((n + int64(rowLimit) - 1) / int64(rowLimit))
}

// pagerLabel 是上框的 ◀ 第 N/總頁 ▶；總數未知或計數失敗時總頁為 ?。
func pagerLabel(t *tableView) string {
	tot := "?"
	if t.totalSt == totalKnown {
		tot = strconv.Itoa(totalPages(t.total))
	}
	return "◀ 第 " + strconv.Itoa(t.pageOf()) + "/" + tot + " ▶"
}

// pageGate 在主鍵未知或有查詢執行中時顯示原因並回傳 false。
func (a *App) pageGate() bool {
	switch {
	case !a.tv.pkKnown:
		a.setStatus("結構載入中", true)
	case a.running:
		a.setStatus("查詢執行中，Esc 可取消", true)
	default:
		return true
	}
	return false
}

// tvPage 翻 d 頁（-1 或 1）；不能翻時不動作。
func (a App) tvPage(d int) (tea.Model, tea.Cmd) {
	if a.tv == nil || a.tv.page != pageContent || a.sess == nil || !a.pageGate() {
		return a, nil
	}
	t := *a.tv
	if d < 0 && t.pageOf() == 1 || d > 0 && !t.hasNext {
		return a, nil
	}
	return a.startPage(pageReq{where: t.where, pageNo: t.pageOf() + d, sortCol: t.sortCol, sortDir: t.sortDir})
}

// tvSort 點內容頁欄名：升冪、降冪、回主鍵順序循環，送到資料庫並回第 1 頁。
func (a App) tvSort(col int) (tea.Model, tea.Cmd) {
	if a.tv == nil || a.sess == nil || col < 0 || col >= len(a.res.cols) || !a.pageGate() {
		return a, nil
	}
	t, name := *a.tv, a.res.cols[col]
	dir := sortAsc
	if t.sortDir != sortNone && t.sortCol == name {
		dir = (t.sortDir + 1) % 3
	}
	if dir == sortNone {
		name = ""
	}
	return a.startPage(pageReq{where: t.where, pageNo: 1, sortCol: name, sortDir: dir})
}

// pkOrder 取出主鍵欄：欄位依 Key == "PRI" 排，主鍵索引（兩種資料庫都排在索引段第一個）
// 的欄位集合與之相同時改用索引內順序。
func pkOrder(st *db.TableStructure) []string {
	if st == nil {
		return nil
	}
	var pk []string
	set := map[string]bool{}
	for _, c := range st.Columns {
		if c.Key == "PRI" {
			pk = append(pk, c.Name)
			set[c.Name] = true
		}
	}
	if len(pk) == 0 || len(st.Indexes) == 0 || len(st.Indexes[0].Columns) != len(pk) {
		return pk
	}
	ord := make([]string, len(pk))
	for i, c := range st.Indexes[0].Columns {
		c = strings.Trim(c, "`\"")
		if !set[c] {
			return pk
		}
		delete(set, c)
		ord[i] = c
	}
	return ord
}

// pagerSpan 回傳頁碼區塊 " ◀ 第 N/總頁 ▶ " 在上框的起點（相對結果區左邊）與寬度；
// 放不進分頁標籤右邊時 ok 為 false（先隱藏頁碼，保留標籤）。
func pagerSpan(w int, tabs []tabSpan, label string) (x, bw int, ok bool) {
	end := 2
	if len(tabs) > 0 {
		last := tabs[len(tabs)-1]
		end = last.x + last.w
	}
	bw = ansi.StringWidth(label) + 2
	x = w - 2 - bw
	return x, bw, x >= end+1
}
