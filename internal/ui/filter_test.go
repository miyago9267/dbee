package ui

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/miyago9267/dbee/internal/db"
)

func ukey(code rune, mod tea.KeyMod) tea.Msg { return tea.KeyPressMsg{Code: code, Mod: mod} }

// tick 讓每次讀時鐘都前進 1 秒，連續點同一格不會被穿透保護或多擊計數吃掉。
func tick(a App) App {
	var t time.Time
	a.now = func() time.Time { t = t.Add(time.Second); return t }
	return a
}

func plainView(a App) string { return ansi.Strip(a.View().Content) }

func typeBar(t *testing.T, a App, s string) App {
	t.Helper()
	for _, r := range s {
		a = send(t, a, key(string(r)))
	}
	return a
}

func regionOf(t *testing.T, a App, kind regionKind, idx int) region {
	t.Helper()
	for _, r := range a.regions() {
		if r.kind == kind && r.idx == idx {
			return r
		}
	}
	t.Fatalf("找不到區域 kind=%d idx=%d", kind, idx)
	return region{}
}

func clickAt(t *testing.T, a App, x, y int) App {
	t.Helper()
	m, cmd := a.Update(lclick(x, y))
	return settle(t, m.(App), cmd)
}

func clickRegion(t *testing.T, a App, kind regionKind, idx int) App {
	r := regionOf(t, a, kind, idx).r
	return clickAt(t, a, r.x+r.w-1, r.y)
}

// cellXY 是結果表第 row 列（-1 為表頭）、第 col 欄的點擊座標；內容頁的表格區在輸入列下面。
func cellXY(t *testing.T, a App, row, col int) (int, int) {
	t.Helper()
	if !a.res.isTable() {
		t.Fatalf("結果區不是表格：%q status=%q", a.res.text, a.status)
	}
	g := regionOf(t, a, regResGrid, 0).r
	x := g.x
	for c := a.res.leftCol; c < col; c++ {
		x += a.res.colW(c) + 1
	}
	return x, g.y + 1 + row
}

func pickItem(t *testing.T, a App, label string) App {
	t.Helper()
	for i, it := range a.menu.items {
		if it.label == label {
			m, cmd := a.menuRun(i)
			return settle(t, m, cmd)
		}
	}
	t.Fatalf("選單沒有 %q：%v", label, labels(a))
	return a
}

// filterApp 開好 ft 表（3 列）並把焦點放在結果區。
func filterApp(t *testing.T) (App, *countSess) {
	a, cs := openAppDDL(t,
		"CREATE TABLE IF NOT EXISTS ft (id INT PRIMARY KEY, name VARCHAR(100), note VARCHAR(100))", "DELETE FROM ft",
		"INSERT INTO ft VALUES (1,'a','x'),(2,'b',NULL),(3,'it''s','z')",
		"CREATE TABLE IF NOT EXISTS tc (id INT PRIMARY KEY, hotel_id INT, home INT, `we ird` INT)")
	a = tick(a)
	a = enterTable(t, a, "ft")
	a.setFocus(paneResult)
	return a, cs
}

func TestSlashFocusesBarAndSwallowsKeys(t *testing.T) {
	a, cs := filterApp(t)
	execs := cs.execs.Load()
	if a.tv.barFocus {
		t.Fatal("一開始沒有焦點")
	}
	a = send(t, a, key("/"))
	if !a.tv.barFocus {
		t.Fatal("/ 要聚焦輸入列")
	}
	for _, k := range []string{"d", "s", "/", "[", "]", "1"} {
		a = send(t, a, key(k))
	}
	if a.tv.bar != "ds/[]1" || a.tv.page != pageContent || a.tv.pageNo != 1 || cs.execs.Load() != execs {
		t.Errorf("無修飾鍵都進輸入列：bar=%q page=%v pageNo=%d", a.tv.bar, a.tv.page, a.tv.pageNo)
	}
	a = send(t, a, tea.PasteMsg{Content: "a\r\nb\nc"})
	if a.tv.bar != "ds/[]1a b c" {
		t.Errorf("貼上換行轉空白：%q", a.tv.bar)
	}
	m, cmd := a.Update(ukey('q', tea.ModCtrl))
	_ = m
	if cmd == nil {
		t.Error("Ctrl+Q 仍要離開程式")
	} else if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("Ctrl+Q 要送出 QuitMsg")
	}
	a = send(t, a, ukey('2', tea.ModAlt))
	if a.tv.barFocus || a.tv.bar != "" || a.focus != paneEditor {
		t.Errorf("Alt+2 離開焦點並還原：%+v focus=%v", a.tv, a.focus)
	}
}

func TestBarEditingKeys(t *testing.T) {
	a, _ := filterApp(t)
	a = typeBar(t, send(t, a, key("/")), "abc")
	a = send(t, a, ukey(tea.KeyLeft, 0))
	a = send(t, a, ukey(tea.KeyLeft, 0))
	a = typeBar(t, a, "X")
	if a.tv.bar != "aXbc" || a.tv.barCur != 2 {
		t.Fatalf("游標插入：%q %d", a.tv.bar, a.tv.barCur)
	}
	a = send(t, a, ukey(tea.KeyHome, 0))
	a = send(t, a, ukey(tea.KeyDelete, 0))
	a = send(t, a, ukey(tea.KeyEnd, 0))
	a = send(t, a, ukey(tea.KeyBackspace, 0))
	if a.tv.bar != "Xb" {
		t.Errorf("Home/Delete/End/Backspace：%q", a.tv.bar)
	}
	a = typeBar(t, a, "中文")
	a = send(t, a, ukey(tea.KeyLeft, 0))
	a = send(t, a, ukey(tea.KeyBackspace, 0))
	if a.tv.bar != "Xb文" {
		t.Errorf("寬字元刪除：%q", a.tv.bar)
	}
	a = send(t, a, ukey('u', tea.ModCtrl))
	if a.tv.bar != "文" || a.tv.barCur != 0 {
		t.Errorf("Ctrl+U 刪到行首：%q %d", a.tv.bar, a.tv.barCur)
	}
}

func TestBarClickFocusesAndSetsCursor(t *testing.T) {
	a, _ := filterApp(t)
	a.tv.bar = "abcdef"
	bar := regionOf(t, a, regResBar, 0).r
	a = clickAt(t, a, bar.x+barLabelW+2, bar.y)
	if !a.tv.barFocus || a.tv.barCur != 2 || a.focus != paneResult {
		t.Errorf("單擊依位置定游標：%+v", a.tv)
	}
	v := plainView(a)
	if !strings.Contains(v, "WHERE ") || !strings.Contains(v, "✗") {
		t.Errorf("輸入列要顯示 WHERE 與 ✗：\n%s", v)
	}
	in := mustLayout(a).res.inner()
	if g := regionOf(t, a, regResGrid, 0).r; g.y != in.y+1 || g.h != in.h-1 || a.res.h != in.h-1 {
		t.Errorf("表格區要少一列：%+v res.h=%d inner=%+v", g, a.res.h, in)
	}
}

func TestBarEnterAppliesAndEmptyCancels(t *testing.T) {
	a, cs := filterApp(t)
	execs, counts := cs.execs.Load(), len(cs.counts)
	a = typeBar(t, send(t, a, key("/")), "id > 1")
	a = send(t, a, key("enter"))
	if a.tv.where != "id > 1" || a.tv.pageNo != 1 || cs.execs.Load() != execs+1 || len(cs.counts) != counts+1 || len(a.res.rows) != 2 {
		t.Fatalf("Enter 套用：%+v execs=%d counts=%v", a.tv, cs.execs.Load(), cs.counts)
	}
	if !strings.Contains(lastSQL(cs), "WHERE (\nid > 1\n)") || !strings.HasSuffix(cs.counts[len(cs.counts)-1], "|id > 1") {
		t.Errorf("組句：%q %v", lastSQL(cs), cs.counts)
	}
	a = send(t, a, key("/"))
	a = send(t, a, ukey('u', tea.ModCtrl))
	a = send(t, a, key("enter"))
	if a.tv.where != "" || len(a.res.rows) != 3 || a.tv.bar != "" {
		t.Errorf("清空 Enter 取消篩選：%+v rows=%d", a.tv, len(a.res.rows))
	}
}

func TestBarEscRestoresAndCancelsRunningFirst(t *testing.T) {
	a, _ := filterApp(t)
	a = typeBar(t, send(t, a, key("/")), "id > 1")
	a = send(t, a, key("enter"))
	a = typeBar(t, send(t, a, key("/")), "zz")
	a = send(t, a, key("esc"))
	if a.tv.barFocus || a.tv.bar != "id > 1" {
		t.Errorf("Esc 還原成已套用條件：%+v", a.tv)
	}
	a = typeBar(t, send(t, a, key("/")), "q")
	cancelled := false
	a.running, a.cancel = true, func() { cancelled = true }
	a = send(t, a, key("esc"))
	if !cancelled || !a.tv.barFocus {
		t.Fatalf("執行中第一次 Esc 取消查詢、仍在輸入列：cancelled=%v focus=%v", cancelled, a.tv.barFocus)
	}
	a.running = false
	a = send(t, a, key("esc"))
	if a.tv.barFocus || a.tv.bar != "id > 1" {
		t.Errorf("第二次 Esc 才離開：%+v", a.tv)
	}
}

func TestBarTabCompletion(t *testing.T) {
	a, _ := filterApp(t)
	a = enterTable(t, a, "tc")
	a.setFocus(paneResult)
	a = typeBar(t, send(t, a, key("/")), "ho")
	a = send(t, a, key("tab"))
	if a.tv.bar != "hotel_id" {
		t.Fatalf("第一個符合：%q", a.tv.bar)
	}
	a = send(t, a, key("tab"))
	if a.tv.bar != "home" {
		t.Errorf("再按換下一個：%q", a.tv.bar)
	}
	a = send(t, a, key("tab"))
	if a.tv.bar != "hotel_id" {
		t.Errorf("循環：%q", a.tv.bar)
	}
	a = send(t, a, ukey(tea.KeyTab, tea.ModShift))
	if a.tv.bar != "home" {
		t.Errorf("Shift+Tab 反向：%q", a.tv.bar)
	}
	a = send(t, a, ukey('u', tea.ModCtrl))
	a = typeBar(t, a, "id = 1 AND we")
	a = send(t, a, key("tab"))
	if a.tv.bar != "id = 1 AND `we ird`" {
		t.Errorf("非單純識別字要引號：%q", a.tv.bar)
	}
	a = send(t, a, ukey('u', tea.ModCtrl))
	a = typeBar(t, a, "zz")
	a = send(t, a, key("tab"))
	if a.tv.bar != "zz" {
		t.Errorf("沒有符合不動：%q", a.tv.bar)
	}
}

func TestBarClearButton(t *testing.T) {
	a, cs := filterApp(t)
	a = typeBar(t, send(t, a, key("/")), "id > 1")
	a = send(t, a, key("enter"))
	a = send(t, a, key("]"))
	counts := len(cs.counts)
	a = clickRegion(t, a, regResBar, 1)
	if a.tv.where != "" || a.tv.bar != "" || a.tv.pageNo != 1 || len(a.res.rows) != 3 || len(cs.counts) != counts+1 {
		t.Errorf("✗ 清除篩選：%+v", a.tv)
	}
	for _, r := range a.regions() {
		if r.kind == regResBar && r.idx == 1 {
			t.Error("沒有文字也沒有篩選時 ✗ 不顯示")
		}
	}
}

func TestFilterErrorKeepsBarAndState(t *testing.T) {
	a, cs := filterApp(t)
	cid, counts := a.tv.cid, len(cs.counts)
	a = typeBar(t, send(t, a, key("/")), "id >")
	a = send(t, a, key("enter"))
	if !a.res.isErr || a.tv.bar != "id >" || a.tv.where != "" || a.tv.pageNo != 1 || a.tv.cid != cid || len(cs.counts) != counts || !a.tv.barFocus {
		t.Fatalf("失敗保留原文字與狀態：%+v err=%v", a.tv, a.res.isErr)
	}
	a = send(t, a, key("esc"))
	if a.tv.bar != "" || a.tv.barFocus {
		t.Errorf("Esc 還原：%+v", a.tv)
	}
}

func TestFilterRejectedBeforeSending(t *testing.T) {
	a, cs := filterApp(t)
	hist, _ := os.ReadFile(a.histPath)
	execs, counts := cs.execs.Load(), len(cs.counts)
	for cond, want := range map[string]string{
		"1=1; DROP TABLE ft":         "條件不是唯讀查詢，已拒絕",
		"1=1 FOR UPDATE":             "條件不是唯讀查詢，已拒絕",
		"(1=1":                       "條件不是唯讀查詢，已拒絕",
		"1=1 /* x":                   "條件不可含 /* 註解",
		"id = 1 /*! x */":            "條件不可含 /* 註解",
		"1) INTO OUTFILE '/tmp/x' (": "條件不是唯讀查詢，已拒絕",
	} {
		b := send(t, a, key("/"))
		b = typeBar(t, b, cond)
		b = send(t, b, key("enter"))
		if !strings.Contains(b.status, want) || !strings.Contains(b.res.text, want) || b.tv.where != "" || b.tv.pageNo != 1 {
			t.Errorf("%q：status=%q res=%q", cond, b.status, b.res.text)
		}
		if cs.execs.Load() != execs || len(cs.counts) != counts {
			t.Errorf("%q 不該送出", cond)
		}
	}
	if after, _ := os.ReadFile(a.histPath); string(after) != string(hist) {
		t.Error("歷史檔不變")
	}
}

type failExec struct {
	db.Session
	err error
}

func (f failExec) Exec(_ context.Context, q string, limit int) (*db.Result, error) { return nil, f.err }

func TestFilterErrorIsSanitized(t *testing.T) {
	a, _ := filterApp(t)
	url := a.conns[a.active].URL
	a.sess = failExec{a.sess, errors.New("dial failed " + url)}
	a = typeBar(t, send(t, a, key("/")), "id = 1")
	a = send(t, a, key("enter"))
	if !a.res.isErr || strings.Contains(a.res.text, url) || strings.Contains(a.status, url) {
		t.Errorf("錯誤要遮蔽連線資訊：%q | %q", a.res.text, a.status)
	}
}

func TestBusyBlocksFilterActions(t *testing.T) {
	a, cs := filterApp(t)
	a = typeBar(t, send(t, a, key("/")), "id > 1")
	a = send(t, a, key("enter"))
	a = send(t, a, key("]")) // 只有一頁，無作用
	a = typeBar(t, send(t, a, key("/")), " AND 1=1")
	bar := a.tv.bar
	execs := cs.execs.Load()
	a.running, a.cancel = true, func() {}
	check := func(name string, b App) {
		t.Helper()
		if !strings.Contains(b.status, "查詢執行中") || b.tv.bar != bar || b.tv.where != "id > 1" || cs.execs.Load() != execs {
			t.Errorf("%s：status=%q tv=%+v", name, b.status, b.tv)
		}
	}
	check("Enter", send(t, a, key("enter")))
	check("✗", clickRegion(t, a, regResBar, 1))
	b := a
	b.tv.barFocus = false
	check("]", send(t, b, key("]")))
	check("[", send(t, b, key("[")))
	x, y := cellXY(t, b, -1, 1)
	check("表頭", clickAt(t, b, x, y))
	x, y = cellXY(t, b, 0, 1)
	b = rclick(b, x, y)
	check("右鍵篩選", pickItem(t, b, "篩選等於此值"))
	b = rclick(a, x, y)
	check("右鍵清除", pickItem(t, b, "清除篩選"))
}

func TestRightClickFilterEqualUsesRawValue(t *testing.T) {
	long := strings.Repeat("x", 60)
	a, cs := openAppDDL(t, "CREATE TABLE IF NOT EXISTS rv (id INT PRIMARY KEY, name VARCHAR(100), note VARCHAR(100))",
		"DELETE FROM rv", "INSERT INTO rv VALUES (1,'"+long+"','a'),(2,'a\\nb',NULL),(3,'it''s','z')")
	a = tick(a)
	a = enterTable(t, a, "rv")
	a.setFocus(paneResult)
	x, y := cellXY(t, a, 0, 1)
	a = rclick(a, x, y)
	if ls := strings.Join(labels(a), "|"); !strings.Contains(ls, "篩選等於此值") || strings.Contains(ls, "清除篩選") {
		t.Fatalf("選單：%s", ls)
	}
	a = pickItem(t, a, "篩選等於此值")
	if a.tv.where != "`name` = '"+long+"'" || a.tv.bar != a.tv.where || len(a.res.rows) != 1 || !strings.Contains(lastSQL(cs), long) {
		t.Errorf("用原始值（不是被截斷的顯示字串）：%+v", a.tv)
	}
	a = pickItem(t, rclickCell(t, a, 0, 0), "清除篩選")
	x, y = cellXY(t, a, 1, 1)
	a = pickItem(t, rclick(a, x, y), "篩選等於此值")
	if a.tv.where != "`name` = 'a\nb'" || len(a.res.rows) != 1 {
		t.Errorf("含換行：%q", a.tv.where)
	}
	a = pickItem(t, rclickCell(t, a, 0, 0), "清除篩選")
	x, y = cellXY(t, a, 1, 2)
	a = pickItem(t, rclick(a, x, y), "篩選等於此值")
	if a.tv.where != "`note` IS NULL" || len(a.res.rows) != 1 {
		t.Errorf("NULL 組 IS NULL：%q", a.tv.where)
	}
}

func rclickCell(t *testing.T, a App, row, col int) App {
	t.Helper()
	x, y := cellXY(t, a, row, col)
	return rclick(a, x, y)
}

func TestFilterItemOnlyOnContentPage(t *testing.T) {
	a, _ := filterApp(t)
	b := run(t, a, "SELECT * FROM ft")
	b.setFocus(paneResult)
	in := mustLayout(b).res.inner()
	if b = rclick(b, in.x+1, in.y+1); strings.Contains(strings.Join(labels(b), "|"), "篩選") {
		t.Errorf("自由查詢不出現：%v", labels(b))
	}
	c := send(t, a, key("s"))
	c = rclick(c, in.x+1, in.y+1)
	if c.menu.open {
		t.Error("結構頁沒有儲存格選單")
	}
}

func TestMergeConditions(t *testing.T) {
	a, _ := filterApp(t)
	set := func(a App, w string) App {
		a = send(t, a, key("/"))
		a = send(t, a, ukey('u', tea.ModCtrl))
		return send(t, typeBar(t, a, w), key("enter"))
	}
	a = set(a, "id = 1")
	a = pickItem(t, rclickCell(t, a, 0, 1), "篩選等於此值")
	if a.tv.where != "id = 1 AND `name` = 'a'" {
		t.Errorf("AND 接上：%q", a.tv.where)
	}
	a = set(a, "id = 1 or id = 2")
	a = pickItem(t, rclickCell(t, a, 0, 1), "篩選等於此值")
	if a.tv.where != "(id = 1 or id = 2) AND `name` = 'a'" {
		t.Errorf("OR 加括號：%q", a.tv.where)
	}
	a = set(a, "id = 1 -- x")
	cid := a.tv.cid
	a = pickItem(t, rclickCell(t, a, 0, 1), "篩選等於此值")
	if a.tv.where != "id = 1 -- x" || a.tv.cid != cid || !strings.Contains(a.status, "註解記號") {
		t.Errorf("含註解不合併：%q status=%q", a.tv.where, a.status)
	}
}

func TestClearFilterMenuItem(t *testing.T) {
	a, _ := filterApp(t)
	a = rclickCell(t, a, 0, 0)
	if strings.Contains(strings.Join(labels(a), "|"), "清除篩選") {
		t.Error("沒有篩選不出現清除篩選")
	}
	a.menu = menu{}
	a = pickItem(t, rclickCell(t, a, 0, 1), "篩選等於此值")
	hx, hy := cellXY(t, a, -1, 0)
	a = rclick(a, hx, hy)
	if !strings.Contains(strings.Join(labels(a), "|"), "清除篩選") {
		t.Fatalf("表頭選單要有清除篩選：%v", labels(a))
	}
	a = pickItem(t, a, "清除篩選")
	if a.tv.where != "" || a.tv.bar != "" || a.tv.pageNo != 1 || len(a.res.rows) != 3 {
		t.Errorf("清除：%+v", a.tv)
	}
}
