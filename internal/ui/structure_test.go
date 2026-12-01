package ui

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"

	"github.com/miyago9267/dbee/internal/db"
)

// countSess 包住真的 Session，計算 Structure 與 Exec 的呼叫次數，並可注入結構錯誤。
type countSess struct {
	db.Session
	structs, execs atomic.Int32
	fail           error

	mu     sync.Mutex
	sqls   []string
	limits []int
	counts []string
}

func (c *countSess) CountRows(ctx context.Context, table, where string) (int64, error) {
	c.mu.Lock()
	c.counts = append(c.counts, table+"|"+where)
	c.mu.Unlock()
	return c.Session.CountRows(ctx, table, where)
}

func (c *countSess) Structure(ctx context.Context, t string) (*db.TableStructure, error) {
	c.structs.Add(1)
	if c.fail != nil {
		return nil, c.fail
	}
	return c.Session.Structure(ctx, t)
}

func (c *countSess) Exec(ctx context.Context, q string, limit int) (*db.Result, error) {
	c.execs.Add(1)
	c.mu.Lock()
	c.sqls = append(c.sqls, q)
	c.limits = append(c.limits, limit)
	c.mu.Unlock()
	return c.Session.Exec(ctx, q, limit)
}

func tableIdx(t *testing.T, a App, name string) int {
	t.Helper()
	for i, it := range a.tree {
		if it.table == name {
			return i
		}
	}
	t.Fatalf("樹上沒有 %s", name)
	return 0
}

// openApp 連線、建一張表並把 session 換成計數版；回傳 App 與計數器。
func openApp(t *testing.T, conn int) (App, *countSess) {
	t.Helper()
	a := connect(t, newApp(t), 0)
	a = run(t, a, "CREATE TABLE IF NOT EXISTS st_t (id INT PRIMARY KEY, name VARCHAR(20) NOT NULL DEFAULT 'x' COMMENT 'nm')")
	if conn != 0 {
		a = connect(t, a, conn)
	}
	cs := &countSess{Session: a.sess}
	a.sess = cs
	a = send(t, a, loadSchemaMsg(t, a))
	return a, cs
}

func loadSchemaMsg(t *testing.T, a App) tea.Msg {
	t.Helper()
	sc, err := a.sess.Schema(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return schemaMsg{sess: a.sess, sc: sc}
}

func enterTable(t *testing.T, a App, name string) App {
	t.Helper()
	a.setFocus(paneTree)
	a.treeList.cur = tableIdx(t, a, name)
	return send(t, a, key("enter"))
}

// enterTableStruct 走「看結構」路徑開表：停在結構頁，內容頁第一次切到才載入。
func enterTableStruct(t *testing.T, a App, name string) App {
	t.Helper()
	m, cmd := a.openTable(name, pageStruct)
	return settle(t, m.(App), cmd)
}

func TestEnterOpensContentTab(t *testing.T) {
	a, cs := openApp(t, 0)
	a.ed.SetValue("keep me")
	a.setFocus(paneTree)
	a.treeList.cur = tableIdx(t, a, "st_t")
	m, cmd := a.Update(key("enter"))
	a = m.(App)
	if a.running || a.tv == nil || a.tv.page != pageContent || a.tv.stLoad != loadBusy || cmd == nil {
		t.Fatalf("Enter 應開內容頁並先取結構：running=%v tv=%+v", a.running, a.tv)
	}
	if !strings.Contains(a.View().Content, "載入中…") {
		t.Error("載入中應顯示「載入中…」")
	}
	a = settle(t, a, cmd)
	a.setFocus(paneResult)
	a = send(t, a, key("s"))
	v := a.View().Content
	for _, w := range range3("[ 內容 d ]", "[ 結構 s ]", "欄位 (2)", "索引 (", "外鍵 (0)", "（無）", "name", "VARCHAR", "nm") {
		if !strings.Contains(strings.ToUpper(v), strings.ToUpper(w)) {
			t.Errorf("畫面缺少 %q\n%s", w, v)
		}
	}
	if cs.structs.Load() != 1 || cs.execs.Load() != 1 || a.ed.Value() != "keep me" {
		t.Errorf("structs=%d execs=%d editor=%q", cs.structs.Load(), cs.execs.Load(), a.ed.Value())
	}
}

func range3(s ...string) []string { return s }

func TestTabsSwitchAndCache(t *testing.T) {
	a, cs := openApp(t, 0)
	execs := cs.execs.Load()
	a = enterTableStruct(t, a, "st_t")
	a = send(t, a, key("alt+3"))
	a = send(t, a, key("d"))
	if cs.execs.Load() != execs+1 || a.tv.page != pageContent || a.tv.content != loadDone || !a.res.isTable() {
		t.Fatalf("d 應跑一次預覽：execs=%d tv=%+v", cs.execs.Load(), a.tv)
	}
	if !strings.Contains(a.View().Content, "[ 內容 d ]") || a.tv == nil {
		t.Error("預覽結果回來後分頁列仍在")
	}
	a = send(t, a, key("s"))
	a = send(t, a, key("d"))
	a = send(t, a, key("s"))
	if cs.structs.Load() != 1 || cs.execs.Load() != execs+1 {
		t.Errorf("切回不該重抓：structs=%d execs=%d", cs.structs.Load(), cs.execs.Load())
	}
	a = enterTableStruct(t, a, "st_t")
	if cs.structs.Load() != 2 || a.tv.content != loadNone || a.tv.page != pageStruct {
		t.Errorf("重新開表要重抓並重置：structs=%d tv=%+v", cs.structs.Load(), a.tv)
	}
	a = send(t, a, key("alt+3"))
	a = send(t, a, key("d"))
	if cs.execs.Load() != execs+2 {
		t.Error("重新開表後內容頁要重跑")
	}
}

func TestSDKeysIdleWithoutTabs(t *testing.T) {
	a, cs := openApp(t, 0)
	a = run(t, a, "SELECT 1 AS n")
	a = send(t, a, key("alt+3"))
	before := a.status
	for _, k := range []string{"s", "d"} {
		a = send(t, a, key(k))
	}
	if a.tv != nil || a.status != before || cs.structs.Load() != 0 || a.focus != paneResult {
		t.Errorf("沒有分頁列時 s/d 不該動作：tv=%v status=%q", a.tv, a.status)
	}
}

func TestPreviewWhileRunningKeepsPage(t *testing.T) {
	a, cs := openApp(t, 0)
	a = enterTableStruct(t, a, "st_t")
	a.running = true
	a = send(t, a, key("alt+3"))
	a = send(t, a, key("d"))
	if a.tv.page != pageStruct || a.tv.content != loadNone || !strings.Contains(a.status, "查詢執行中") || cs.execs.Load() != 0 {
		t.Errorf("執行中切內容頁應維持原頁：tv=%+v status=%q", a.tv, a.status)
	}
}

func TestStaleStructMsgDropped(t *testing.T) {
	a, _ := openApp(t, 0)
	a = enterTable(t, a, "st_t")
	id := a.tv.id
	a.openSeq = id + 5
	a = send(t, a, structMsg{id: id - 1, err: errors.New("old")})
	if a.tv.err != "" {
		t.Error("過期的 structMsg 要丟棄")
	}
	a.tv = nil
	a = send(t, a, structMsg{id: id})
	if a.tv != nil {
		t.Error("沒有開表時不套用")
	}
}

func TestOtherResultsClearTabs(t *testing.T) {
	a, _ := openApp(t, 0)
	a = enterTable(t, a, "st_t")
	a = run(t, a, "SELECT 1 AS n")
	if a.tv != nil || strings.Contains(a.View().Content, "[ 結構 s ]") || !strings.Contains(a.View().Content, "3 結果") {
		t.Fatalf("編輯區執行後分頁列要消失：tv=%v", a.tv)
	}
	// previewID 不符：A 表預覽回來時使用者已開 B 表結構
	a = enterTable(t, a, "st_t")
	a = send(t, a, execDoneMsg{sess: a.sess, previewID: a.tv.qid + 9, n: 1})
	if a.tv != nil {
		t.Error("previewID 不符要清除分頁列")
	}
	a = enterTable(t, a, "st_t")
	a = connect(t, a, 0)
	if a.tv != nil || a.treeCollapsed {
		t.Error("連線成功要清除分頁列")
	}
}

func TestSchemaReloadKeepsOrClearsTab(t *testing.T) {
	a, _ := openApp(t, 0)
	a = enterTable(t, a, "st_t")
	sc := *a.schema
	a = send(t, a, schemaMsg{sess: a.sess, sc: &sc})
	if a.tv == nil {
		t.Fatal("表仍在，重載後要保留")
	}
	gone := db.Schema{Current: sc.Current, Databases: sc.Databases, Tables: map[string][]string{"other": {"x"}}}
	a = send(t, a, schemaMsg{sess: a.sess, sc: &gone})
	if a.tv != nil {
		t.Error("表不在新 schema 要清除")
	}
}

func TestStructErrorRedAndMasked(t *testing.T) {
	a, cs := openApp(t, 0)
	cs.fail = errors.New(`dial root:S3cr3t@tcp(127.0.0.1:1)/testdb refused`)
	a = enterTableStruct(t, a, "st_t")
	v := a.View().Content
	if !strings.Contains(v, "錯誤：") || strings.Contains(v, "S3cr3t") || strings.Contains(a.status, "S3cr3t") {
		t.Errorf("錯誤要顯示且遮蔽密碼：%q", v)
	}
	if a.tv.stLoad != loadDone || a.tv.err == "" {
		t.Errorf("tv=%+v", a.tv)
	}
}

func TestProdStructureNoConfirmButPreviewGated(t *testing.T) {
	a, cs := openApp(t, 1)
	hist := a.histPath
	a = enterTableStruct(t, a, "st_t")
	if a.ov.kind != ovNone || a.tv == nil || a.tv.stLoad != loadDone || cs.structs.Load() != 1 {
		t.Fatalf("正式庫開結構不該確認：ov=%v", a.ov.kind)
	}
	if _, err := os.Stat(hist); err == nil {
		b, _ := os.ReadFile(hist)
		if strings.Contains(string(b), "st_t") && strings.Contains(string(b), "information_schema") {
			t.Error("結構查詢不該進歷史")
		}
	}
	a = send(t, a, key("alt+3"))
	a = send(t, a, key("d"))
	if a.tv.content != loadDone || cs.execs.Load() != 1 {
		t.Errorf("唯讀預覽仍照既有路徑：execs=%d", cs.execs.Load())
	}
}

func fakeStruct() *db.TableStructure {
	def := "NULL"
	return &db.TableStructure{
		Columns: []db.ColumnInfo{
			{Name: "id", Type: "int", Key: "PRI", Extra: "auto_increment"},
			{Name: "name", Type: "varchar(20)", Nullable: true, Default: &def, Comment: "名稱"},
		},
		Indexes: []db.IndexInfo{{Name: "PRIMARY", Columns: []string{"id"}, Unique: true, Type: "BTREE"},
			{Name: "idx_ab", Columns: []string{"a", "b"}, Type: "BTREE"}},
	}
}

func structApp(t *testing.T, w, h int) App {
	a := sized(t, newApp(t), w, h)
	a.sess = nil
	a.tv = &tableView{id: 1, table: "t", page: pageStruct, stLoad: loadDone, sv: newStructView(fakeStruct())}
	a.setFocus(paneResult)
	return a
}

func TestStructViewSegmentsAndCursor(t *testing.T) {
	a := structApp(t, 120, 40)
	v := ansi.Strip(a.View().Content)
	for _, w := range range3("欄位 (2)", "索引 (2)", "外鍵 (0) （無）", "ON UPDATE", "idx_ab", "a, b", "auto_increment", "NULL") {
		if w == "ON UPDATE" {
			if strings.Contains(v, w) {
				t.Error("空的外鍵段不該畫表頭")
			}
			continue
		}
		if !strings.Contains(v, w) {
			t.Errorf("缺少 %q", w)
		}
	}
	sv := a.tv.sv
	if l := sv.lns[sv.cl]; l.seg != 0 || l.row != 0 {
		t.Fatalf("游標起點 %+v", l)
	}
	for i := 0; i < 5; i++ {
		a = send(t, a, key("down"))
	}
	if l := a.tv.sv.lns[a.tv.sv.cl]; l.seg != 1 || l.row != 1 {
		t.Errorf("游標應停在最後一個資料列（不進外鍵的（無））：%+v", l)
	}
	a = send(t, a, key("up"))
	a = send(t, a, key("up"))
	if l := a.tv.sv.lns[a.tv.sv.cl]; l.seg != 0 || l.row != 1 {
		t.Errorf("往上要跳過索引段的標題與表頭：%+v", l)
	}
	a = send(t, a, key("right"))
	a = send(t, a, key("right"))
	if c, _ := a.tv.sv.cell(); c != "YES" {
		t.Errorf("name 的 NULL 欄：%q", c)
	}
}

func TestStructCopyAndCell(t *testing.T) {
	a := structApp(t, 120, 40)
	a = send(t, a, key("down"))
	for i := 0; i < 4; i++ {
		a = send(t, a, key("right"))
	}
	_, cmd := a.Update(key("c"))
	if got := clipOf(cmd); got != "NULL" {
		t.Errorf("c：%q", got)
	}
	_, cmd = a.Update(key("C"))
	if got := clipOf(cmd); !strings.HasPrefix(got, "名稱,型別,NULL,鍵,預設,Extra,註解\n") || !strings.Contains(got, "name,varchar(20),YES,,NULL,,名稱") {
		t.Errorf("C：%q", got)
	}
	_, cmd = a.Update(key("J"))
	if got := clipOf(cmd); !strings.Contains(got, `"名稱": "name"`) || !strings.Contains(got, `"預設": "NULL"`) {
		t.Errorf("J：%q", got)
	}
	a = send(t, a, key("enter"))
	if a.ov.kind != ovCell || a.ov.text != "NULL" {
		t.Errorf("Enter：%+v", a.ov)
	}
}

func TestStructMouse(t *testing.T) {
	a, clk := withClock(structApp(t, 120, 40))
	in := mustLayout(a).res.inner()
	clk.add(1000)
	// 第 0 行標題、1 表頭、2 第一個資料列、3 第二列
	a, _ = press(a, in.x+1, in.y+3)
	if a.tv.sv.cl != 3 || a.tv.sv.cc != 0 || a.focus != paneResult {
		t.Errorf("單擊儲存格：%+v", a.tv.sv)
	}
	clk.add(1000)
	a.setFocus(paneEditor)
	b, _ := press(a, in.x+1, in.y+1)
	if b.tv.sv.cl != 3 || b.focus != paneResult {
		t.Errorf("單擊表頭只聚焦不改選取：%+v", b.tv.sv.cl)
	}
	b = rclick(b, in.x+1, in.y+1)
	if b.menu.open {
		t.Error("結構頁右鍵不彈選單")
	}
	b = rclick(b, in.x+1, in.y+3)
	if b.menu.open {
		t.Error("結構頁右鍵不彈選單")
	}
	// 滾輪
	small := structApp(t, 80, 16)
	l := mustLayout(small)
	m, _ := small.Update(tea.MouseWheelMsg{X: l.res.x + 3, Y: l.res.y + 2, Button: tea.MouseWheelDown})
	if m.(App).tv.sv.top == 0 {
		t.Error("滾輪應捲動結構頁")
	}
}

func TestTabClickAndRegions(t *testing.T) {
	a, clk := withClock(structApp(t, 120, 40))
	a.tv.stLoad, a.tv.content = loadDone, loadDone
	l := mustLayout(a)
	if got := textAt(a, l.res.x, l.res.y, 40); !strings.Contains(got, "[ 內容 d ] [ 結構 s ]") {
		t.Fatalf("上框：%q", got)
	}
	for _, r := range a.regions() {
		if r.kind == regResTab {
			want := []string{"[ 內容 d ]", "[ 結構 s ]"}[r.idx]
			if got := textAt(a, r.r.x, r.r.y, r.r.w); got != want {
				t.Errorf("標籤區 %d 畫面是 %q", r.idx, got)
			}
		}
	}
	a.setFocus(paneEditor)
	clk.add(1000)
	x := l.res.x + 4
	a, _ = press(a, x, l.res.y)
	if a.tv.page != pageContent || a.focus != paneResult {
		t.Errorf("單擊內容標籤：page=%v focus=%v", a.tv.page, a.focus)
	}
	pg := a.tv
	clk.add(100)
	a, _ = press(a, x, l.res.y)
	if a.tv.page != pageContent || pg.id != a.tv.id {
		t.Error("連點不該重複動作")
	}
}

func TestTabsNarrowDropHints(t *testing.T) {
	a := structApp(t, 50, 14)
	l := mustLayout(a)
	top := textAt(a, l.res.x, l.res.y, l.res.w)
	if !strings.Contains(top, "[ 內容 ] [ 結構 ]") || strings.Contains(top, " d ]") {
		t.Errorf("窄版要去掉提示：%q", top)
	}
	if got := resTabs(10, pageStruct); len(got) != 1 || got[0].idx != int(pageStruct) {
		t.Errorf("極窄只留目前頁：%+v", got)
	}
	if got := resTabs(4, pageStruct); got != nil {
		t.Errorf("放不下就不畫：%+v", got)
	}
	_ = a.View()
}

func TestStructViewNilAndEmpty(t *testing.T) {
	v := newStructView(&db.TableStructure{})
	if v.cl != -1 {
		t.Error("全空沒有游標")
	}
	v.move(1, 1, 30, 5)
	if _, ok := v.cell(); ok {
		t.Error("全空沒有儲存格")
	}
	if got := strings.Join(v.lines(30, 8), "\n"); strings.Count(got, "（無）") != 3 {
		t.Errorf("三段都該是（無）：%q", got)
	}
}
