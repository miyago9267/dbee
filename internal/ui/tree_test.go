package ui

import (
	"fmt"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/miyago9267/dbee/internal/db"
)

// treeApp 造一個有 orders（2 欄）與 users（3 欄）的資料庫樹。
func treeApp(t *testing.T) App {
	a := tableApp(t, 100, 30)
	a.schema = &db.Schema{Current: "x", Databases: []string{"x"}, Tables: map[string][]string{
		"orders": {"id", "total"}, "users": {"id", "name", "mail"}}}
	return a
}

func treePos(a App, item int) (int, int) {
	l := mustLayout(a)
	return l.tree.x + 3, l.tree.y + 1 + a.rowOf(item) - a.treeList.top
}

func TestTableClickTogglesExpand(t *testing.T) {
	a, clk := withClock(treeApp(t))
	x, y := treePos(a, 1)
	clk.add(1000)
	a, cmd := press(a, x, y)
	if cmd != nil || a.treeList.cur != 1 || a.focus != paneTree || !a.expanded["orders"] {
		t.Fatalf("單擊資料表應選取並展開：cur=%d focus=%v exp=%v", a.treeList.cur, a.focus, a.expanded)
	}
	if got := a.treeRows(); len(got) != 5 || got[2].col != 0 || got[3].col != 1 || got[2].item != 1 {
		t.Fatalf("treeRows=%+v", got)
	}
	v := screen(a)[y+1]
	if !strings.Contains(v, "id") || !strings.Contains(textAt(a, x-3, y, 12), "- orders") {
		t.Errorf("展開後畫面不對：%q / %q", v, textAt(a, x-3, y, 12))
	}
	clk.add(1000)
	a, _ = press(a, x, y)
	if a.expanded["orders"] {
		t.Error("再點一次應收合")
	}
}

func TestColumnRowClickOnlyFocuses(t *testing.T) {
	a, clk := withClock(treeApp(t))
	a.expanded = map[string]bool{"orders": true}
	a.treeList.cur = 2
	a.setFocus(paneEditor)
	l := mustLayout(a)
	clk.add(1000)
	b, cmd := press(a, l.tree.x+4, l.tree.y+1+2) // 第 2 顯示列 = orders 的第一個欄位
	if cmd != nil || b.focus != paneTree || b.treeList.cur != 2 || len(b.expanded) != 1 {
		t.Errorf("欄位列只該聚焦：focus=%v cur=%d", b.focus, b.treeList.cur)
	}
	if r, ok := a.hit(l.tree.x+4, l.tree.y+1+2); !ok || r.kind != regTreeCol {
		t.Errorf("命中 %+v", r)
	}
}

func TestTableDoubleClickOpensContentWithoutTouchingEditor(t *testing.T) {
	a := connect(t, newApp(t), 0)
	a = run(t, a, "CREATE TABLE IF NOT EXISTS mt (id INT PRIMARY KEY)")
	a, clk := withClock(a)
	a.ed.SetValue("keep me")
	if a.schema == nil || a.schema.Tables["mt"] == nil {
		t.Fatal("schema 沒有 mt")
	}
	var item int
	for i, it := range a.tree {
		if it.table == "mt" {
			item = i
		}
	}
	x, y := treePos(a, item)
	clk.add(1000)
	a, cmd := press(a, x, y)
	if cmd != nil || !a.expanded["mt"] {
		t.Fatal("第一下只展開")
	}
	clk.add(100)
	a, cmd = press(a, x, y)
	if cmd == nil || a.running || !a.expanded["mt"] || a.tv == nil || a.tv.page != pageContent {
		t.Fatalf("第二下應開內容頁且不再切換展開：running=%v exp=%v", a.running, a.expanded)
	}
	if a.guard.x != x || a.guard.y != y {
		t.Error("開表後應立 guard，第三下不再觸發")
	}
	a = settle(t, a, cmd)
	if a.tv == nil || a.tv.stLoad != loadDone || a.tv.err != "" || a.ed.Value() != "keep me" {
		t.Errorf("開表後狀態不對 tv=%+v editor=%q status=%q", a.tv, a.ed.Value(), a.status)
	}
}

func bigTree(a App, n int) App {
	a.tree = []treeItem{{db: "x"}}
	for i := 0; i < n; i++ {
		a.tree = append(a.tree, treeItem{db: "x", table: fmt.Sprint("t", i)})
	}
	a.schema = &db.Schema{Current: "x", Tables: map[string][]string{}}
	return a
}

func TestTreeWheelScrollsWithoutMovingCursor(t *testing.T) {
	a := bigTree(tableApp(t, 100, 30), 99)
	a.expanded = map[string]bool{"t0": true}
	a.schema.Tables["t0"] = make([]string, 10)
	h := mustLayout(a).tree.h - 2
	x, y := treePos(a, 5)
	cur := a.treeList.cur
	for i := 0; i < 200; i++ {
		a = send(t, a, tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelDown})
	}
	if want := a.totalRows() - h; a.treeList.top != want || a.treeList.cur != cur || a.totalRows() != 110 {
		t.Errorf("top=%d 預期 %d，cur=%d", a.treeList.top, want, a.treeList.cur)
	}
	a = send(t, a, tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelUp})
	if a.treeList.top != 110-h-3 {
		t.Errorf("up top=%d", a.treeList.top)
	}
	for i := 0; i < 200; i++ {
		a = send(t, a, tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelUp})
	}
	if a.treeList.top != 0 {
		t.Errorf("回頂 top=%d", a.treeList.top)
	}
}

func visible(t *testing.T, a App, what string) {
	t.Helper()
	h := mustLayout(a).tree.h - 2
	if r := a.rowOf(a.treeList.cur); r < a.treeList.top || r >= a.treeList.top+h {
		t.Fatalf("%s：游標顯示列 %d 不在 [%d,%d)", what, r, a.treeList.top, a.treeList.top+h)
	}
}

func TestTreeCursorStaysVisibleWithExpandedColumns(t *testing.T) {
	a := bigTree(tableApp(t, 100, 30), 6)
	a.expanded = map[string]bool{"t1": true, "t4": true}
	a.schema.Tables["t1"] = make([]string, 30) // 欄位數大於窗格高度
	a.schema.Tables["t4"] = make([]string, 30)
	a.setFocus(paneTree)
	a.treeList.cur = 0
	for i := 0; i < len(a.tree)+2; i++ {
		a = send(t, a, key("down"))
		visible(t, a, fmt.Sprint("down ", i))
	}
	for i := 0; i < len(a.tree)+2; i++ {
		a = send(t, a, tea.KeyPressMsg{Code: tea.KeyUp})
		visible(t, a, fmt.Sprint("up ", i))
	}
	a.treeList.cur = len(a.tree) - 1
	a.treeFix()
	a = sized(t, a, 100, 20)
	visible(t, a, "縮小視窗")
	a = sized(t, a, 100, 45)
	visible(t, a, "放大視窗")
	a.sess = nil
	a.schema = &db.Schema{Current: "x", Tables: map[string][]string{"t1": make([]string, 30)}}
	a.tree = a.tree[:3]
	a.treeList.cur = 2
	a.treeFix()
	visible(t, a, "tree 縮短")
}

func TestTreeClickAfterExpandedTableHitsRightItem(t *testing.T) {
	a, clk := withClock(treeApp(t))
	a.expanded = map[string]bool{"orders": true}
	l := mustLayout(a)
	clk.add(1000)
	// 顯示列：0 db、1 orders、2-3 欄位、4 users
	a, _ = press(a, l.tree.x+3, l.tree.y+1+4)
	if a.treeList.cur != 2 || !a.expanded["users"] {
		t.Errorf("點到 users 列：cur=%d exp=%v", a.treeList.cur, a.expanded)
	}
}

func TestExpandedPrunedOnSchemaReload(t *testing.T) {
	a := connect(t, newApp(t), 0)
	a.expanded = map[string]bool{"gone": true}
	a = send(t, a, schemaMsg{sess: a.sess, sc: &db.Schema{Current: "testdb", Databases: []string{"testdb"}, Tables: map[string][]string{"keep": {"a"}}}})
	if len(a.expanded) != 0 {
		t.Errorf("已不存在的表應移出展開集合：%v", a.expanded)
	}
	a.expanded = map[string]bool{"keep": true}
	a = send(t, a, schemaMsg{sess: a.sess, sc: &db.Schema{Current: "testdb", Databases: []string{"testdb"}, Tables: map[string][]string{"keep": {"a"}}}})
	if !a.expanded["keep"] {
		t.Error("仍存在的表應保留展開")
	}
}

func TestNoExpandedMatchesV01Scrolling(t *testing.T) {
	a := bigTree(tableApp(t, 100, 30), 40)
	a.setFocus(paneTree)
	h := mustLayout(a).tree.h - 2
	var l list
	for i := 0; i < 60; i++ {
		a = send(t, a, key("down"))
		l.move(1, len(a.tree), h)
		if a.treeList != l {
			t.Fatalf("第 %d 步 %+v 與 v0.1 的 %+v 不同", i, a.treeList, l)
		}
	}
	for i := 0; i < 60; i++ {
		a = send(t, a, tea.KeyPressMsg{Code: tea.KeyUp})
		l.move(-1, len(a.tree), h)
		if a.treeList != l {
			t.Fatalf("上移第 %d 步 %+v 與 v0.1 的 %+v 不同", i, a.treeList, l)
		}
	}
}

// collapseApp 連線後換上假的樹：目前資料庫 x 底下有 orders、users，後面還有資料庫 y。
func collapseApp(t *testing.T) (App, *fakeClock) {
	a, clk := withClock(connect(t, sized(t, newApp(t), 100, 30), 0))
	a.schema = &db.Schema{Current: "x", Databases: []string{"x", "y"}, Tables: map[string][]string{"orders": {"id", "total"}, "users": {"id"}}}
	a.tree = []treeItem{{db: "x"}, {db: "x", table: "orders"}, {db: "x", table: "users"}, {db: "y"}}
	a.treeList = list{}
	return a, clk
}

func TestActiveDBRowClickCollapses(t *testing.T) {
	a, clk := collapseApp(t)
	a.expanded = map[string]bool{"orders": true}
	l := mustLayout(a)
	x, y := l.tree.x+3, l.tree.y+1
	clk.add(1000)
	a, cmd := press(a, x, y)
	if cmd != nil || !a.treeCollapsed || len(a.treeRows()) != 2 || a.totalRows() != 2 {
		t.Fatalf("單擊使用中資料庫應收合且不重載：cmd=%v rows=%v", cmd != nil, a.treeRows())
	}
	if !strings.Contains(textAt(a, l.tree.x, y, 6), "+ x") || strings.Contains(strings.Join(screen(a), "\n"), "orders") {
		t.Errorf("收合的符號與畫面：%q", textAt(a, l.tree.x, y, 6))
	}
	if !a.expanded["orders"] {
		t.Error("收合不改動展開欄位的狀態")
	}
	clk.add(100)
	if b, _ := press(a, x, y); !b.treeCollapsed {
		t.Error("連點第二下不該再切換")
	}
	clk.add(1000)
	a, _ = press(a, x, y)
	if a.treeCollapsed || a.totalRows() != 6 || !strings.Contains(textAt(a, l.tree.x, y, 6), "- x") {
		t.Errorf("再單擊要展開：rows=%d", a.totalRows())
	}
}

func TestCollapseKeyboardAndCursor(t *testing.T) {
	a, _ := collapseApp(t)
	a.setFocus(paneTree)
	a.treeList.cur = 2 // users
	a.toggleCollapse()
	if a.treeList.cur != 0 {
		t.Errorf("游標在被藏起的列時要移到資料庫列：%d", a.treeList.cur)
	}
	a = send(t, a, key("down"))
	if a.treeList.cur != 3 {
		t.Errorf("Down 要跳過被藏起的列：%d", a.treeList.cur)
	}
	a = send(t, a, key("up"))
	if a.treeList.cur != 0 {
		t.Errorf("Up 要跳過被藏起的列：%d", a.treeList.cur)
	}
	a = send(t, a, key("enter"))
	if a.treeCollapsed || a.status == "切換到 x…" {
		t.Error("Enter 使用中資料庫列要展開，不切換資料庫")
	}
	a = send(t, a, key("down"))
	if a.treeList.cur != 1 {
		t.Errorf("展開後 Down 回到資料表：%d", a.treeList.cur)
	}
}

func TestNonActiveDBStillSwitchesAndResets(t *testing.T) {
	a, _ := collapseApp(t)
	a.treeCollapsed = true
	a.setFocus(paneTree)
	a.treeList.cur = 3
	a, cmd := func() (App, tea.Cmd) { m, c := a.Update(key("enter")); return m.(App), c }()
	if cmd == nil || !strings.Contains(a.status, "切換到 y") {
		t.Fatalf("非使用中資料庫仍要切換：status=%q", a.status)
	}
	sc := &db.Schema{Current: "y", Databases: []string{"x", "y"}, Tables: map[string][]string{"t": {"id"}}}
	a = send(t, a, schemaMsg{sess: a.sess, sc: sc, used: "y"})
	if a.treeCollapsed {
		t.Error("切庫後要展開")
	}
}

func TestCollapseSurvivesSameDBReload(t *testing.T) {
	a, _ := collapseApp(t)
	a.treeCollapsed = true
	sc := *a.schema
	a = send(t, a, schemaMsg{sess: a.sess, sc: &sc})
	if !a.treeCollapsed || a.hidden(0) || !a.hidden(1) || a.treeList.cur != 0 {
		t.Errorf("重載同庫要保留收合，游標在資料庫列：collapsed=%v cur=%d", a.treeCollapsed, a.treeList.cur)
	}
	if _, err := os.Stat(a.uiPath); err == nil {
		t.Error("收合不該寫 ui.json")
	}
}

func TestRegionsMatchViewWhenCollapsed(t *testing.T) {
	a, _ := collapseApp(t)
	a.expanded = map[string]bool{"orders": true}
	a.treeCollapsed = true
	for _, r := range a.regions() {
		if r.kind != regTreeRow {
			continue
		}
		it := a.tree[r.idx]
		name := it.db
		if it.table != "" {
			name = it.table
		}
		if got := textAt(a, r.r.x, r.r.y, r.r.w); !strings.Contains(got, name) {
			t.Errorf("region %+v 畫面 %q 預期含 %q", r, got, name)
		}
	}
	if len(a.treeRows()) != 2 {
		t.Errorf("rows=%v", a.treeRows())
	}
}
