package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/miyago9267/dbee/internal/db"
)

func rowsTable(t *testing.T, names map[string]int) (App, *countSess) {
	t.Helper()
	var ddl []string
	for n, c := range names {
		var b strings.Builder
		fmt.Fprintf(&b, "INSERT INTO %s VALUES ", n)
		for i := 1; i <= c; i++ {
			if i > 1 {
				b.WriteString(",")
			}
			fmt.Fprintf(&b, "(%d,'l%d')", i, i%7)
		}
		ddl = append(ddl, "CREATE TABLE IF NOT EXISTS "+n+" (id INT PRIMARY KEY, label VARCHAR(10))", "DELETE FROM "+n, b.String())
	}
	a, cs := openAppDDL(t, ddl...)
	return tick(a), cs
}

func TestTotalPages(t *testing.T) {
	for _, c := range []struct {
		n    int64
		want int
	}{{0, 1}, {1, 1}, {1000, 1}, {1001, 2}, {2500, 3}} {
		if got := totalPages(c.n); got != c.want {
			t.Errorf("totalPages(%d)=%d 要 %d", c.n, got, c.want)
		}
	}
}

func TestPagerLabelCountsAndEmptyFilter(t *testing.T) {
	a, _ := rowsTable(t, map[string]int{"r1000": 1000, "r1001": 1001, "r2500": 2500})
	for n, want := range map[string]string{"r1000": "◀ 第 1/1 ▶", "r1001": "◀ 第 1/2 ▶", "r2500": "◀ 第 1/3 ▶"} {
		b := enterTable(t, a, n)
		if v := plainView(b); !strings.Contains(v, want) {
			t.Errorf("%s 要有 %q\n%s", n, want, v)
		}
	}
	a = enterTable(t, a, "r2500")
	a.tv.totalSt = totalUnknown
	if v := plainView(a); !strings.Contains(v, "第 1/?") {
		t.Error("COUNT 未回要顯示 1/?")
	}
	a.tv.totalSt = totalFailed
	a.setFocus(paneResult)
	a = send(t, a, key("]"))
	if v := plainView(a); !strings.Contains(v, "第 2/?") {
		t.Error("失敗一直是 ?")
	}
	a.setFocus(paneResult)
	a = typeBar(t, send(t, a, key("/")), "id > 99999")
	a = send(t, a, key("enter"))
	if v := plainView(a); !strings.Contains(v, "第 1/1") || len(a.res.rows) != 0 {
		t.Errorf("0 筆為 1 頁：rows=%d", len(a.res.rows))
	}
}

func TestPagerHiddenWhenNarrowTabsRemain(t *testing.T) {
	a, _ := rowsTable(t, map[string]int{"r2500": 2500})
	a = enterTable(t, a, "r2500")
	a = send(t, a, tea.WindowSizeMsg{Width: 50, Height: 20})
	v := plainView(a)
	if strings.Contains(v, "◀") || !strings.Contains(v, "[ 內容") {
		t.Errorf("窄時隱藏頁碼、保留標籤：\n%s", v)
	}
	for _, r := range a.regions() {
		if r.kind == regResPage {
			t.Error("隱藏時不該有頁碼區域")
		}
	}
	a.setFocus(paneResult)
	a = send(t, a, key("]"))
	if a.tv.pageNo != 2 {
		t.Error("隱藏時 ] 仍可用")
	}
}

func TestPagingKeysAndBounds(t *testing.T) {
	a, cs := rowsTable(t, map[string]int{"r1001": 1001})
	a = enterTable(t, a, "r1001")
	a.setFocus(paneResult)
	execs, qid := cs.execs.Load(), a.tv.qid
	a = send(t, a, key("["))
	if cs.execs.Load() != execs || a.tv.pageNo != 1 {
		t.Error("第 1 頁按 [ 不動作")
	}
	counts := len(cs.counts)
	a = send(t, a, key("]"))
	if a.tv.pageNo != 2 || a.tv.qid == qid || cs.execs.Load() != execs+1 || len(a.res.rows) != 1 || len(cs.counts) != counts {
		t.Fatalf("] 下一頁、換 qid、不重算：%+v", a.tv)
	}
	execs = cs.execs.Load()
	a = send(t, a, key("]"))
	if cs.execs.Load() != execs || a.tv.pageNo != 2 {
		t.Error("沒有下一頁按 ] 不動作")
	}
	a = typeBar(t, send(t, a, key("/")), "[]")
	if a.tv.pageNo != 2 || a.tv.bar != "[]" {
		t.Error("輸入列有焦點時 [ ] 是文字")
	}
}

func TestPagerClicks(t *testing.T) {
	a, cs := rowsTable(t, map[string]int{"r1001": 1001})
	a = enterTable(t, a, "r1001")
	execs := cs.execs.Load()
	a = clickRegion(t, a, regResPage, 0)
	if cs.execs.Load() != execs || a.tv.pageNo != 1 {
		t.Error("第 1 頁 ◀ 不動作")
	}
	a = clickRegion(t, a, regResPage, 1)
	if a.tv.pageNo != 2 || a.focus != paneResult || !strings.Contains(lastSQL(cs), "OFFSET 1000") {
		t.Fatalf("▶ 翻頁並聚焦結果區：%+v", a.tv)
	}
	execs = cs.execs.Load()
	a = clickRegion(t, a, regResPage, 1)
	if cs.execs.Load() != execs {
		t.Error("沒有下一頁 ▶ 不動作")
	}
	a = clickRegion(t, a, regResPage, 0)
	if a.tv.pageNo != 1 {
		t.Error("◀ 回上一頁")
	}
}

func TestPagingKeepsFilterAndSort(t *testing.T) {
	a, cs := rowsTable(t, map[string]int{"r1001": 1001})
	a = enterTable(t, a, "r1001")
	a.setFocus(paneResult)
	a = typeBar(t, send(t, a, key("/")), "id > 0")
	a = send(t, a, key("enter"))
	x, y := cellXY(t, a, -1, 1)
	a = clickAt(t, a, x, y)
	a = send(t, a, key("]"))
	if sql := lastSQL(cs); !strings.Contains(sql, "WHERE (\nid > 0\n)") || !strings.Contains(sql, "ORDER BY `label` ASC, `id`") || !strings.Contains(sql, "OFFSET 1000") {
		t.Errorf("翻頁沿用條件與排序：%q", sql)
	}
}

func TestHeaderClickSortsInDatabaseAndCycles(t *testing.T) {
	a, cs := rowsTable(t, map[string]int{"r1001": 1001})
	a = enterTable(t, a, "r1001")
	a.setFocus(paneResult)
	a = send(t, a, key("]"))
	x, y := cellXY(t, a, -1, 1)
	want := []string{"ORDER BY `label` ASC, `id` LIMIT", "ORDER BY `label` DESC, `id` LIMIT", "ORDER BY `id` LIMIT"}
	for i, w := range want {
		qid, execs := a.tv.qid, cs.execs.Load()
		a = clickAt(t, a, x, y)
		if sql := lastSQL(cs); !strings.Contains(sql, w) || !strings.Contains(sql, "OFFSET 0") || a.tv.pageNo != 1 || a.tv.qid == qid || cs.execs.Load() != execs+1 {
			t.Fatalf("第 %d 下：%q tv=%+v", i+1, lastSQL(cs), a.tv)
		}
		if i == 0 && !strings.Contains(plainView(a), "label ^") {
			t.Error("升冪表頭要有 ^")
		}
		if i == 1 && !strings.Contains(plainView(a), "label v") {
			t.Error("降冪表頭要有 v")
		}
	}
	if a.tv.sortCol != "" || a.tv.sortDir != sortNone {
		t.Errorf("第三下回主鍵順序：%+v", a.tv)
	}
	x0, y0 := cellXY(t, a, -1, 0)
	a = clickAt(t, a, x0, y0)
	if sql := lastSQL(cs); !strings.Contains(sql, "ORDER BY `id` ASC LIMIT") {
		t.Errorf("排序欄是主鍵不重複：%q", sql)
	}
	a = clickAt(t, a, x, y)
	if sql := lastSQL(cs); !strings.Contains(sql, "ORDER BY `label` ASC, `id`") {
		t.Errorf("換欄從升冪開始：%q", sql)
	}
}

func TestFreeQueryHeaderKeepsLocalSort(t *testing.T) {
	a, cs := rowsTable(t, map[string]int{"r1001": 3})
	a = run(t, a, "SELECT id, label FROM r1001")
	a.setFocus(paneResult)
	execs := cs.execs.Load()
	in := mustLayout(a).res.inner()
	a = clickAt(t, a, in.x+1, in.y)
	if cs.execs.Load() != execs || a.res.sortDir != sortAsc {
		t.Errorf("自由查詢維持本地排序：sortDir=%v", a.res.sortDir)
	}
}

func TestPrimaryKeyUnknownBlocksPagingSortApply(t *testing.T) {
	a, cs := rowsTable(t, map[string]int{"r1001": 3})
	a = run(t, a, "SELECT id, label FROM r1001")
	a.tv = &tableView{id: 1, qid: 2, cid: 3, table: "r1001", page: pageContent, content: loadDone}
	a.setFocus(paneResult)
	execs := cs.execs.Load()
	busy := func(name string, b App) {
		t.Helper()
		if !strings.Contains(b.status, "結構載入中") || cs.execs.Load() != execs {
			t.Errorf("%s：status=%q", name, b.status)
		}
		b.status = ""
	}
	busy("]", send(t, a, key("]")))
	busy("[", send(t, a, key("[")))
	x, y := cellXY(t, a, -1, 1)
	busy("表頭", clickAt(t, a, x, y))
	b := typeBar(t, send(t, a, key("/")), "id > 1")
	if b.tv.bar != "id > 1" {
		t.Error("輸入列仍可打字")
	}
	busy("Enter", send(t, b, key("enter")))
}

// go-mysql-server 不回索引段，所以把真實結構換成「表定義 (b, a) 但 PRIMARY KEY(a, b)」的結構。
func TestCompositePrimaryKeyUsesIndexOrder(t *testing.T) {
	a, cs := openAppDDL(t, "CREATE TABLE IF NOT EXISTS ro (b INT, a INT, c INT, PRIMARY KEY (a, b))")
	m, cmd := a.openTable("ro", pageContent)
	msg := cmd().(structMsg)
	msg.st = &db.TableStructure{
		Columns: []db.ColumnInfo{{Name: "b", Key: "PRI"}, {Name: "a", Key: "PRI"}, {Name: "c"}},
		Indexes: []db.IndexInfo{{Name: "PRIMARY", Columns: []string{"a", "b"}, Unique: true}},
	}
	a = settle(t, m.(App), func() tea.Msg { return msg })
	if sql := lastSQL(cs); !strings.Contains(sql, "ORDER BY `a`, `b` LIMIT") {
		t.Errorf("依索引欄位順序：%q", sql)
	}
}

func TestPkOrder(t *testing.T) {
	cols := []db.ColumnInfo{{Name: "b", Key: "PRI"}, {Name: "a", Key: "PRI"}, {Name: "c"}}
	idx := func(cs ...string) []db.IndexInfo {
		return []db.IndexInfo{{Name: "t_pkey", Columns: cs, Unique: true}}
	}
	for _, c := range []struct {
		name string
		st   *db.TableStructure
		want string
	}{
		{"索引順序", &db.TableStructure{Columns: cols, Indexes: idx("a", "b")}, "a,b"},
		{"PG 引號", &db.TableStructure{Columns: cols, Indexes: idx(`"a"`, `"b"`)}, "a,b"},
		{"無索引維持欄位順序", &db.TableStructure{Columns: cols}, "b,a"},
		{"索引對不上維持欄位順序", &db.TableStructure{Columns: cols, Indexes: idx("a", "z")}, "b,a"},
		{"無主鍵", &db.TableStructure{Columns: []db.ColumnInfo{{Name: "x"}}, Indexes: idx("x")}, ""},
		{"nil", nil, ""},
	} {
		if got := strings.Join(pkOrder(c.st), ","); got != c.want {
			t.Errorf("%s：%q 要 %q", c.name, got, c.want)
		}
	}
}
