package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/miyago9267/dbee/internal/config"
	"github.com/miyago9267/dbee/internal/db"
)

func rclick(a App, x, y int) App {
	m, _ := a.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseRight})
	return m.(App)
}

func clipOf(cmd tea.Cmd) string {
	if cmd == nil {
		return ""
	}
	return fmt.Sprint(cmd())
}

func itemPos(t *testing.T, a App, i int) (int, int) {
	t.Helper()
	for _, r := range a.regions() {
		if r.kind == regMenuItem && r.idx == i {
			return r.r.x + 1, r.r.y
		}
	}
	t.Fatalf("找不到選單項目 %d", i)
	return 0, 0
}

func labels(a App) []string {
	var out []string
	for _, it := range a.menu.items {
		out = append(out, it.label)
	}
	return out
}

func cellPos(a App, row, col int) (int, int) {
	in := mustLayout(a).res.inner()
	x := in.x + 1
	for c := 0; c < col; c++ {
		x += a.res.widths[c] + 1
	}
	return x, in.y + 1 + row
}

func clickItem(t *testing.T, a App, clk *fakeClock, i int) (App, tea.Cmd) {
	t.Helper()
	clk.add(1000)
	x, y := itemPos(t, a, i)
	return press(a, x, y)
}

func TestMenuTargets(t *testing.T) {
	a := treeApp(t)
	l := mustLayout(a)
	in := l.res.inner()
	a = rclick(a, in.x+1, in.y+1)
	if !a.menu.open || a.focus != paneResult || a.res.cr != 0 || a.res.cc != 0 {
		t.Fatalf("儲存格右鍵：%+v focus=%v", a.menu.open, a.focus)
	}
	if got := strings.Join(labels(a), "|"); got != "複製值|複製整列（JSON）|複製欄名|複製全部（CSV）|複製全部（JSON）" {
		t.Errorf("儲存格選單：%s", got)
	}
	a.menu = menu{}
	if a = rclick(a, in.x+1, in.y); strings.Join(labels(a), "|") != "複製欄名|複製全部（CSV）|複製全部（JSON）" {
		t.Errorf("表頭選單：%v", labels(a))
	}
	a.menu = menu{}
	tx, ty := treePos(a, 1)
	if a = rclick(a, tx, ty); strings.Join(labels(a), "|") != "預覽前 100 筆|看結構|複製表名|在編輯區插入 SELECT 範本|重新載入 schema" || a.treeList.cur != 1 {
		t.Errorf("資料表選單：%v", labels(a))
	}
	a.menu = menu{}
	cx, cy := l.conns.inner().x+2, l.conns.inner().y+1
	if a = rclick(a, cx, cy); strings.Join(labels(a), "|") != "連線|複製名稱" || a.connList.cur != 1 {
		t.Errorf("連線選單：%v", labels(a))
	}
	a.menu = menu{}
	if a = rclick(a, l.edit.x+3, l.edit.y+1); strings.Join(labels(a), "|") != "剪下|複製|貼上|全選|執行選取範圍" || a.focus != paneEditor {
		t.Errorf("編輯區選單：%v", labels(a))
	}
	// 不彈選單：資料庫列、欄位列、結果區空白、文字結果
	for name, f := range map[string]func(App) (App, int, int, pane){
		"資料庫列": func(a App) (App, int, int, pane) { x, y := treePos(a, 0); return a, x, y, paneTree },
		"欄位列": func(a App) (App, int, int, pane) {
			a.expanded = map[string]bool{"orders": true}
			x, y := treePos(a, 1)
			return a, x, y + 1, paneTree
		},
		"空白": func(a App) (App, int, int, pane) { return a, in.x + 1, in.y + 9, paneResult },
		"文字結果": func(a App) (App, int, int, pane) {
			a.res.setText("影響 1 筆", false)
			return a, in.x + 1, in.y + 1, paneResult
		},
	} {
		b, x, y, p := f(a)
		b.menu, b.focus = menu{}, paneConns
		if b = rclick(b, x, y); b.menu.open || b.focus != p {
			t.Errorf("%s：menu=%v focus=%v", name, b.menu.open, b.focus)
		}
	}
}

func TestMenuRectStaysOnScreen(t *testing.T) {
	m := menu{items: []menuItem{{label: "複製值"}, {label: "複製全部（JSON）"}}}
	for _, p := range [][2]int{{0, 0}, {99, 29}, {99, 0}, {0, 29}, {50, 28}} {
		m.x, m.y = p[0], p[1]
		r := menuRect(m, 100, 30)
		if r.x < 0 || r.y < 0 || r.x+r.w > 100 || r.y+r.h > 30 {
			t.Errorf("%v 超出畫面：%+v", p, r)
		}
		if p == [2]int{0, 0} && (r.x != 0 || r.y != 0) {
			t.Errorf("左上角應在點擊處：%+v", r)
		}
		if p == [2]int{99, 29} && (r.x+r.w-1 != 99 || r.y+r.h-1 != 29) {
			t.Errorf("右下角應翻到另一側：%+v", r)
		}
	}
}

func TestMenuCellActions(t *testing.T) {
	a, clk := withClock(treeApp(t))
	in := mustLayout(a).res.inner()
	x, y := in.x+1, in.y+1
	a = rclick(a, x, y)
	want := []string{"alpha", `{"id": "alpha", "name": "beta"}`, "id", a.res.csv(), a.res.json()}
	for i, w := range want {
		b, cmd := clickItem(t, a, clk, i)
		if got := clipOf(cmd); got != w || b.menu.open || !strings.Contains(b.status, "已複製") {
			t.Errorf("項目 %d：剪貼簿 %q，預期 %q，open=%v", i, got, w, b.menu.open)
		}
	}
	a.menu = menu{}
	a = rclick(a, x, in.y)
	b, cmd := clickItem(t, a, clk, 0)
	if clipOf(cmd) != "id" || b.menu.open {
		t.Errorf("表頭複製欄名：%q", clipOf(cmd))
	}
}

func TestMenuOutsideClickClosesWithoutPenetration(t *testing.T) {
	a, clk := withClock(treeApp(t))
	in := mustLayout(a).res.inner()
	a = rclick(a, in.x+1, in.y+1)
	clk.add(1000)
	l := mustLayout(a)
	b, cmd := press(a, l.conns.inner().x+2, l.conns.inner().y+1) // 選單外的連線列
	if b.menu.open || cmd != nil || b.connList.cur != 0 || b.focus != paneResult {
		t.Fatalf("點選單外：open=%v cur=%d focus=%v", b.menu.open, b.connList.cur, b.focus)
	}
	// 右鍵放開事件不會觸發項目
	a.menu = menu{}
	a2 := rclick(a, in.x+1, in.y+1)
	x, y := itemPos(t, a2, 0)
	m, _ := a2.Update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseRight})
	if !m.(App).menu.open {
		t.Error("右鍵放開不該關閉選單")
	}
}

func TestMenuKeyboardModal(t *testing.T) {
	a := treeApp(t)
	a = rclick(a, mustLayout(a).edit.x+3, mustLayout(a).edit.y+1)
	if a.menu.cur != 0 {
		t.Fatalf("起始應在第一個可用項目：%d", a.menu.cur)
	}
	for _, step := range []struct {
		k    string
		want int
	}{{"down", 1}, {"down", 3}, {"down", 3}, {"up", 1}, {"up", 0}, {"up", 0}} {
		a = send(t, a, key(step.k))
		if a.menu.cur != step.want {
			t.Fatalf("%s 後 cur=%d，預期 %d（貼上與執行選取範圍是暗色）", step.k, a.menu.cur, step.want)
		}
	}
	before := a.ed.Value()
	for _, k := range []string{"x", "ctrl+r", "tab", "alt+3"} {
		a = send(t, a, key(k))
	}
	if !a.menu.open || a.ed.Value() != before || a.running || a.focus != paneEditor {
		t.Fatalf("其他按鍵應被吞掉：open=%v focus=%v", a.menu.open, a.focus)
	}
	if _, cmd := a.Update(tea.KeyPressMsg{Code: 'q', Mod: tea.ModCtrl}); cmd == nil {
		t.Error("ctrl+q 仍要離開")
	}
	if a = send(t, a, key("esc")); a.menu.open {
		t.Error("Esc 關閉選單")
	}
	a = rclick(a, mustLayout(a).edit.x+3, mustLayout(a).edit.y+1)
	a.ed.SetValue("abc")
	a = send(t, a, key("down"))
	a = send(t, a, key("enter")) // 複製
	if a.menu.open || !a.ed.HasClip() {
		t.Errorf("Enter 執行項目並關閉：open=%v clip=%v", a.menu.open, a.ed.HasClip())
	}
}

func TestMenuEditorDisabledAndActions(t *testing.T) {
	a, clk := withClock(treeApp(t))
	l := mustLayout(a)
	a.ed.SetValue("SELECT 1")
	a = rclick(a, l.edit.x+3, l.edit.y+1)
	if a.menu.items[2].enabled || a.menu.items[4].enabled {
		t.Fatal("無選取、剪貼簿空時貼上與執行選取範圍要暗色")
	}
	b, cmd := clickItem(t, a, clk, 4)
	if !b.menu.open || cmd != nil || b.ov.kind != ovNone {
		t.Fatalf("暗色項目點了無效且選單不關：open=%v", b.menu.open)
	}
	b, cmd = clickItem(t, a, clk, 3) // 全選
	if s, _ := b.ed.SelectedText(); s != "SELECT 1" || b.menu.open {
		t.Fatalf("全選：%q", s)
	}
	b = rclick(b, l.edit.x+3, l.edit.y+1) // 保留選取
	if s, _ := b.ed.SelectedText(); s != "SELECT 1" || !b.menu.items[4].enabled {
		t.Fatalf("右鍵保留選取：%q", s)
	}
	b, cmd = clickItem(t, b, clk, 0) // 剪下
	if b.ed.Value() != "" || clipOf(cmd) != "SELECT 1" || !b.ed.HasClip() {
		t.Fatalf("剪下：%q clip=%q", b.ed.Value(), clipOf(cmd))
	}
	b = rclick(b, l.edit.x+3, l.edit.y+1)
	b, _ = clickItem(t, b, clk, 2) // 貼上
	if b.ed.Value() != "SELECT 1" {
		t.Fatalf("貼上：%q", b.ed.Value())
	}
}

func TestMenuOpensCloseCompletionAndEscOrder(t *testing.T) {
	a := connect(t, newApp(t), 0)
	a.setFocus(paneEditor)
	a = send(t, a, key("s"))
	a = send(t, a, key("e"))
	if !a.ed.CompletionOpen() {
		t.Skip("補全視窗未自動叫出")
	}
	called := false
	a.running, a.cancel = true, func() { called = true }
	l := mustLayout(a)
	a = rclick(a, l.edit.x+3, l.edit.y+3)
	if a.ed.CompletionOpen() || !a.menu.open {
		t.Fatalf("開選單先關補全：comp=%v menu=%v", a.ed.CompletionOpen(), a.menu.open)
	}
	if a = send(t, a, key("esc")); a.menu.open || called {
		t.Fatalf("第一個 Esc 只關選單：menu=%v called=%v", a.menu.open, called)
	}
	if a = send(t, a, key("esc")); !called {
		t.Fatal("第二個 Esc 取消查詢")
	}
}

func TestMenuProdExecuteSelectionDoubleClickSwallowed(t *testing.T) {
	a, clk := withClock(connect(t, sized(t, newApp(t), 100, 30), 1))
	a.ed.SetValue("DELETE FROM t WHERE id = 1")
	a.ed.SelectAll()
	l := mustLayout(a)
	a = rclick(a, l.edit.x+3, l.edit.y+1)
	clk.add(1000)
	x, y := itemPos(t, a, 4)
	a, cmd := press(a, x, y)
	if a.ov.kind != ovConfirm || cmd != nil || a.running {
		t.Fatalf("正式庫應出現確認視窗：ov=%v running=%v", a.ov.kind, a.running)
	}
	clk.add(100)
	a, cmd = press(a, x, y)
	if a.running || cmd != nil || a.ov.kind != ovConfirm {
		t.Fatalf("第二下應被吞掉：running=%v ov=%v", a.running, a.ov.kind)
	}
	yes, _ := a.confirmButtons()
	clk.add(100)
	if a, cmd = press(a, yes.x+1, yes.y); a.running || cmd != nil {
		t.Fatal("開啟 400ms 內的「是」要忽略")
	}
}

func TestMenuTableActions(t *testing.T) {
	a, clk := withClock(connect(t, sized(t, newApp(t), 100, 30), 0))
	a.schema = &db.Schema{Current: "testdb", Databases: []string{"testdb"}, Tables: map[string][]string{"orders": {"id", "total"}}}
	a.tree = []treeItem{{db: "testdb"}, {db: "testdb", table: "orders"}}
	a.ed.SetValue("")
	x, y := treePos(a, 1)
	a = rclick(a, x, y)
	b, cmd := clickItem(t, a, clk, 0)
	if cmd == nil || !b.running || b.ed.Value() != "" || b.tv == nil || b.tv.page != pageContent {
		t.Errorf("預覽：cmd=%v running=%v 編輯區=%q", cmd != nil, b.running, b.ed.Value())
	}
	if b, cmd = clickItem(t, a, clk, 1); cmd == nil || b.running || b.tv == nil || b.tv.page != pageStruct {
		t.Errorf("看結構：cmd=%v running=%v", cmd != nil, b.running)
	}
	if _, cmd = clickItem(t, a, clk, 2); clipOf(cmd) != "orders" {
		t.Errorf("複製表名：%q", clipOf(cmd))
	}
	b, _ = clickItem(t, a, clk, 3)
	if !strings.Contains(b.ed.Value(), "SELECT `id`, `total` FROM `orders` LIMIT 100") || b.focus != paneEditor {
		t.Errorf("範本：%q", b.ed.Value())
	}
	b, cmd = clickItem(t, a, clk, 4)
	if cmd == nil {
		t.Error("重新載入 schema 要送出 loadSchema")
	}
	if strings.Contains(b.status, "…") {
		t.Errorf("狀態列不該帶 …：%q", b.status)
	}
}

func TestMenuConnActions(t *testing.T) {
	a, clk := withClock(treeApp(t))
	cx, cy := mustLayout(a).conns.inner().x+2, mustLayout(a).conns.inner().y
	a = rclick(a, cx, cy+1)
	if !a.menu.items[0].enabled {
		t.Fatal("非使用中連線可連線")
	}
	if b, cmd := clickItem(t, a, clk, 0); cmd == nil || b.connSeq != a.connSeq+1 || b.connList.cur != 1 {
		t.Errorf("連線：seq=%d", b.connSeq)
	}
	if _, cmd := clickItem(t, a, clk, 1); clipOf(cmd) != a.conns[1].Name {
		t.Errorf("複製名稱：%q", clipOf(cmd))
	}
	a.active, a.menu = 1, menu{}
	a = rclick(a, cx, cy+1)
	if a.menu.items[0].enabled {
		t.Error("使用中連線的「連線」要暗色")
	}
}

func TestMenuCopyNameOverConnRowSwallowsSecondClick(t *testing.T) {
	a, clk := withClock(treeApp(t))
	a.conns = append(a.conns, config.Connection{ID: "x", Name: "third", Type: "mysql", URL: "x"})
	in := mustLayout(a).conns.inner()
	a = rclick(a, in.x+2, in.y)
	x, y := itemPos(t, a, 1) // 「複製名稱」在第三筆連線列上
	if y != in.y+2 {
		t.Fatalf("測試座標不對：%d", y)
	}
	clk.add(1000)
	a, _ = press(a, x, y)
	seq, cur := a.connSeq, a.connList.cur
	clk.add(100)
	a, cmd := press(a, x, y)
	if cmd != nil || a.connSeq != seq || a.connList.cur != cur {
		t.Fatalf("第二下應被吞掉：cur=%d→%d seq=%d", cur, a.connList.cur, a.connSeq)
	}
	clk.add(1000)
	if a, _ = press(a, x, y); a.connList.cur != 2 {
		t.Error("超過 400ms 後照常處理")
	}
}

func bigResult(n int) *db.Result {
	r := &db.Result{Columns: []string{"id"}, IsQuery: true}
	for i := 0; i < n; i++ {
		v := fmt.Sprintf("v%d", i)
		r.Rows = append(r.Rows, []*string{&v})
	}
	return r
}

func TestMenuSnapshotAndResultReplaced(t *testing.T) {
	for _, head := range []bool{false, true} {
		a, clk := withClock(treeApp(t))
		a.res.setTable(bigResult(10))
		a.resize()
		in := mustLayout(a).res.inner()
		y := in.y + 10
		if head {
			y = in.y
		}
		a = rclick(a, in.x+1, y)
		if !a.menu.open {
			t.Fatalf("head=%v 沒開選單", head)
		}
		// 選單開著結果被換掉：動作用的是快照
		b := a
		b.res.setTable(bigResult(1))
		if _, cmd := clickItem(t, b, clk, 0); (head && clipOf(cmd) != "id") || (!head && clipOf(cmd) != "v9") {
			t.Errorf("head=%v 快照：%q", head, clipOf(cmd))
		}
		for _, res := range []*db.Result{bigResult(1), {RowsAffected: 3}} {
			m, _ := a.Update(execDoneMsg{n: 1, total: 1, res: res})
			if m.(App).menu.open {
				t.Errorf("head=%v 結果換掉後選單要關閉", head)
			}
		}
	}
	var v resultView
	v.setTable(bigResult(2))
	if _, ok := v.val(5, 3); ok || v.row(9) != nil {
		t.Error("超出範圍要回傳空值")
	}
	v.cr, v.cc = 7, 7
	if _, ok := v.cell(); ok {
		t.Error("cell 超出範圍")
	}
}

func TestMenuHoverHighlightsEnabledItems(t *testing.T) {
	a := treeApp(t)
	l := mustLayout(a)
	a = rclick(a, l.edit.x+3, l.edit.y+1) // 貼上、執行選取範圍是暗色
	for i, want := range []int{3, 3, 1} {
		x, y := itemPos(t, a, []int{3, 2, 1}[i])
		m, _ := a.Update(tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseNone})
		a = m.(App)
		if a.menu.cur != want {
			t.Errorf("hover 第 %d 步：cur=%d，預期 %d（暗色項目不高亮）", i, a.menu.cur, want)
		}
	}
}

func TestMouseEdgeCases(t *testing.T) {
	a, clk := withClock(treeApp(t))
	for _, p := range [][2]int{{-1, -1}, {-5, 3}, {3, -5}, {500, 500}, {99, 500}} {
		for _, b := range []tea.MouseButton{tea.MouseLeft, tea.MouseRight, tea.MouseWheelDown} {
			clk.add(1000)
			var msg tea.Msg = tea.MouseClickMsg{X: p[0], Y: p[1], Button: b}
			if b == tea.MouseWheelDown {
				msg = tea.MouseWheelMsg{X: p[0], Y: p[1], Button: b}
			}
			m, _ := a.Update(msg)
			m, _ = m.(App).Update(tea.MouseMotionMsg{X: p[0], Y: p[1], Button: tea.MouseNone})
			_ = m.(App).View()
		}
	}
	// 查詢執行中點連線列、資料庫列顯示先取消；排序仍可
	a.running = true
	l := mustLayout(a)
	clk.add(1000)
	b, cmd := press(a, l.conns.inner().x+2, l.conns.inner().y+1)
	if cmd != nil || !strings.Contains(b.status, "Esc") {
		t.Errorf("執行中點連線列：%q", b.status)
	}
	in := l.res.inner()
	clk.add(1000)
	if b, _ = press(a, in.x+1, in.y); b.res.sortDir != sortAsc {
		t.Error("執行中仍可排序")
	}
	// 沒有連線：預覽、執行、右鍵資料表都不 panic
	a.running = false
	tx, ty := treePos(a, 1)
	clk.add(1000)
	if b, cmd = press(a, tx, ty); cmd != nil {
		t.Error("沒有連線不該預覽")
	}
	clk.add(1000)
	b, _ = press(b, tx, ty)
	if b.status == "" || b.sess != nil {
		t.Error("沒有連線")
	}
	b = rclick(b, tx, ty)
	b.menu = menu{}
	b.res.setText("影響 1 筆", false)
	b = rclick(b, in.x+1, in.y)
	if b.menu.open {
		t.Error("文字結果右鍵不彈選單")
	}
	m, _ := b.Update(tea.MouseClickMsg{X: in.x + 1, Y: in.y, Button: tea.MouseLeft})
	if m.(App).res.sortDir != sortNone {
		t.Error("文字結果不排序")
	}
}
