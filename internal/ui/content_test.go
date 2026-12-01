package ui

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func insertRows(table string, n int) string {
	var b strings.Builder
	b.WriteString("INSERT INTO " + table + " VALUES ")
	for i := 1; i <= n; i++ {
		if i > 1 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, "(%d)", i)
	}
	return b.String()
}

// openAppDDL 連線、先跑 ddl 再把 session 換成計數版。
func openAppDDL(t *testing.T, ddl ...string) (App, *countSess) {
	t.Helper()
	a := connect(t, newApp(t), 0)
	for _, q := range ddl {
		a = run(t, a, q)
	}
	cs := &countSess{Session: a.sess}
	a.sess = cs
	a = send(t, a, loadSchemaMsg(t, a))
	return a, cs
}

func lastSQL(cs *countSess) string {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if len(cs.sqls) == 0 {
		return ""
	}
	return cs.sqls[len(cs.sqls)-1]
}

func TestOpenTableDefaultsToContentStructureFirst(t *testing.T) {
	a, cs := openApp(t, 0)
	a.ed.SetValue("keep me")
	a.setFocus(paneTree)
	a.treeList.cur = tableIdx(t, a, "st_t")
	m, cmd := a.Update(key("enter"))
	a = m.(App)
	if a.tv == nil || a.tv.page != pageContent || a.running || cmd == nil {
		t.Fatalf("Enter 應開內容頁，取結構期間不算執行中：tv=%+v running=%v", a.tv, a.running)
	}
	if a.tv.qid == 0 || a.tv.cid == 0 || a.tv.id == 0 || a.tv.pkKnown {
		t.Errorf("三個編號都要有、主鍵尚未知：%+v", a.tv)
	}
	msg := cmd()
	if _, ok := msg.(structMsg); !ok || cs.execs.Load() != 0 {
		t.Fatalf("頁查詢要在 structMsg 之後：%T execs=%d", msg, cs.execs.Load())
	}
	a = send(t, a, msg)
	if cs.structs.Load() != 1 || cs.execs.Load() != 1 || a.tv.content != loadDone || a.ed.Value() != "keep me" {
		t.Errorf("structs=%d execs=%d tv=%+v", cs.structs.Load(), cs.execs.Load(), a.tv)
	}
	if !a.tv.pkKnown || len(a.tv.pk) != 1 || a.tv.pk[0] != "id" {
		t.Errorf("主鍵要記下：%+v", a.tv.pk)
	}
	a = send(t, a, key("s"))
	a.setFocus(paneResult)
	a = send(t, a, key("s"))
	if cs.structs.Load() != 1 || a.tv.page != pageStruct || a.tv.stLoad != loadDone {
		t.Errorf("切到結構頁不重抓：structs=%d tv=%+v", cs.structs.Load(), a.tv)
	}
}

func TestPageQueryLimitHasNextAndNoTruncatedNote(t *testing.T) {
	a, cs := openAppDDL(t, "CREATE TABLE p1001 (id INT PRIMARY KEY)", insertRows("p1001", 1001),
		"CREATE TABLE p1000 (id INT PRIMARY KEY)", insertRows("p1000", 1000))
	a = enterTable(t, a, "p1001")
	sql := lastSQL(cs)
	if !strings.Contains(sql, "LIMIT 1001 OFFSET 0") || !strings.Contains(sql, "ORDER BY `id`") {
		t.Errorf("第 1 頁 SQL：%q", sql)
	}
	if cs.limits[len(cs.limits)-1] != 1001 {
		t.Errorf("Exec limit：%v", cs.limits)
	}
	if len(a.res.rows) != 1000 || !a.tv.hasNext {
		t.Errorf("畫面 1000 筆且有下一頁：rows=%d hasNext=%v", len(a.res.rows), a.tv.hasNext)
	}
	if !strings.Contains(a.status, "第 1 頁") || !strings.Contains(a.status, "1000 筆") || strings.Contains(a.status, "只顯示前") {
		t.Errorf("狀態列：%q", a.status)
	}
	counts := len(cs.counts)
	m, cmd := a.startPage(pageReq{pageNo: 2})
	a = settle(t, m.(App), cmd)
	if sql := lastSQL(cs); !strings.Contains(sql, "LIMIT 1001 OFFSET 1000") {
		t.Errorf("第 2 頁 SQL：%q", sql)
	}
	if len(a.res.rows) != 1 || a.tv.hasNext || a.tv.pageNo != 2 || !strings.Contains(a.status, "第 2 頁") {
		t.Errorf("第 2 頁 1 筆：rows=%d tv=%+v status=%q", len(a.res.rows), a.tv, a.status)
	}
	if len(cs.counts) != counts {
		t.Error("翻頁不該重跑 COUNT")
	}
	a = enterTable(t, a, "p1000")
	if len(a.res.rows) != 1000 || a.tv.hasNext {
		t.Errorf("剛好 1000 筆沒有下一頁：rows=%d hasNext=%v", len(a.res.rows), a.tv.hasNext)
	}
}

func TestPageOrderByPrimaryKeyOrder(t *testing.T) {
	a, cs := openAppDDL(t, "CREATE TABLE cpk (a INT, b INT, c INT, PRIMARY KEY (a, b))")
	a = enterTable(t, a, "cpk")
	if sql := lastSQL(cs); !strings.Contains(sql, "ORDER BY `a`, `b`") {
		t.Errorf("複合主鍵依欄位順序：%q", sql)
	}
	if strings.Contains(a.status, "沒有主鍵") {
		t.Errorf("有主鍵不提示：%q", a.status)
	}
}

func TestNoPrimaryKeyHintSurvivesExecDone(t *testing.T) {
	a, cs := openAppDDL(t, "CREATE TABLE npk (x INT)")
	a = enterTable(t, a, "npk")
	if sql := lastSQL(cs); strings.Contains(sql, "ORDER BY") {
		t.Errorf("沒有主鍵不加 ORDER BY：%q", sql)
	}
	const hint = "沒有主鍵，翻頁順序可能不穩定"
	if !strings.Contains(a.status, hint) || !strings.Contains(a.status, "第 1 頁") {
		t.Errorf("狀態列：%q", a.status)
	}
	m, cmd := a.startPage(pageReq{pageNo: 2})
	a = settle(t, m.(App), cmd)
	if !strings.Contains(a.status, hint) {
		t.Errorf("每次頁查詢完成都要附加提示：%q", a.status)
	}
	// 取結構失敗同一條路
	b, cs2 := openApp(t, 0)
	cs2.fail = errors.New("boom")
	b = enterTable(t, b, "st_t")
	if strings.Contains(lastSQL(cs2), "ORDER BY") || !strings.Contains(b.status, hint) || b.tv.content != loadDone {
		t.Errorf("取結構失敗：sql=%q status=%q", lastSQL(cs2), b.status)
	}
}

func TestCountOnlyAfterSuccessfulFirstPageWithFreshCid(t *testing.T) {
	a, cs := openApp(t, 0)
	a.setFocus(paneTree)
	a.treeList.cur = tableIdx(t, a, "st_t")
	m, cmd := a.Update(key("enter"))
	a = m.(App)
	cid0 := a.tv.cid
	a = settle(t, a, cmd)
	if len(cs.counts) != 1 || !strings.HasSuffix(cs.counts[0], "|") {
		t.Fatalf("開表恰好一次 COUNT、條件為空：%v", cs.counts)
	}
	if a.tv.cid == cid0 || a.tv.totalSt != totalKnown {
		t.Errorf("頁查詢成功後才換 cid 並取得總數：cid %d -> %d state=%v", cid0, a.tv.cid, a.tv.totalSt)
	}
	// 頁查詢失敗：不算總數、cid 與已套用狀態不變
	cid1, counts := a.tv.cid, len(cs.counts)
	m, cmd = a.startPage(pageReq{where: "id >", pageNo: 1, recount: true})
	a = settle(t, m.(App), cmd)
	if len(cs.counts) != counts || a.tv.cid != cid1 || a.tv.where != "" || a.tv.pageNo != 1 || a.tv.req != nil {
		t.Errorf("失敗要維持原狀：tv=%+v counts=%d", a.tv, len(cs.counts))
	}
	if !a.res.isErr {
		t.Error("結果區要顯示錯誤")
	}
	// 成功：套用條件並重算
	m, cmd = a.startPage(pageReq{where: "id > 0", pageNo: 1, recount: true})
	a = settle(t, m.(App), cmd)
	if len(cs.counts) != counts+1 || !strings.HasSuffix(cs.counts[len(cs.counts)-1], "|id > 0") || a.tv.where != "id > 0" || a.tv.cid == cid1 {
		t.Errorf("成功才併回條件並重算：tv=%+v counts=%v", a.tv, cs.counts)
	}
}

func TestStaleCountMsgDropped(t *testing.T) {
	a, _ := openApp(t, 0)
	a = enterTable(t, a, "st_t")
	n := a.tv.total
	a = send(t, a, countMsg{cid: a.tv.cid - 1, n: 99999})
	if a.tv.total != n {
		t.Error("舊 cid 的 countMsg 要丟棄")
	}
	a = send(t, a, countMsg{cid: a.tv.cid, err: errors.New("x")})
	if a.tv.totalSt != totalFailed {
		t.Errorf("失敗顯示 ?：%v", a.tv.totalSt)
	}
	a.tv = nil
	a = send(t, a, countMsg{cid: 1})
	if a.tv != nil {
		t.Error("沒有開表時不套用")
	}
}

func TestOpenTableDoesNotWriteHistory(t *testing.T) {
	a, cs := openApp(t, 0)
	before, _ := os.ReadFile(a.histPath)
	a = enterTable(t, a, "st_t")
	m, cmd := a.startPage(pageReq{pageNo: 2})
	a = settle(t, m.(App), cmd)
	after, _ := os.ReadFile(a.histPath)
	if cs.execs.Load() != 2 || string(before) != string(after) {
		t.Errorf("自動查詢不寫歷史：execs=%d", cs.execs.Load())
	}
	a = run(t, a, "SELECT 1 AS n")
	again, _ := os.ReadFile(a.histPath)
	if len(again) <= len(after) {
		t.Error("編輯區執行仍要寫歷史")
	}
}

func TestReopenResetsState(t *testing.T) {
	a, _ := openApp(t, 0)
	a = enterTable(t, a, "st_t")
	t0 := *a.tv
	a.tv.where, a.tv.pageNo, a.tv.sortCol, a.tv.sortDir, a.tv.bar, a.tv.total = "id > 3", 4, "name", sortDesc, "id > 3", 77
	a = enterTable(t, a, "st_t")
	if a.tv.where != "" || a.tv.pageNo != 1 || a.tv.sortCol != "" || a.tv.sortDir != sortNone || a.tv.bar != "" || a.tv.total == 77 || a.tv.id == t0.id {
		t.Errorf("重新開表要重設：%+v", a.tv)
	}
	sc := *a.schema
	a.tv.where = "keep"
	a = send(t, a, schemaMsg{sess: a.sess, sc: &sc})
	if a.tv == nil || a.tv.where != "keep" {
		t.Error("schema 重載且表仍在要保留")
	}
}

func TestStaleQidClearsTabsButStructMsgStillApplies(t *testing.T) {
	a, _ := openApp(t, 0)
	a.setFocus(paneTree)
	a.treeList.cur = tableIdx(t, a, "st_t")
	m, cmd := a.Update(key("enter"))
	a = m.(App)
	a.tv.qid += 5 // 翻頁換了 qid，結構訊息還在路上
	a = settle(t, a, cmd)
	if a.tv == nil || a.tv.stLoad != loadDone || !a.tv.pkKnown {
		t.Errorf("id 相同的 structMsg 仍要套用：%+v", a.tv)
	}
	a = send(t, a, execDoneMsg{sess: a.sess, previewID: a.tv.qid + 9, n: 1})
	if a.tv != nil {
		t.Error("qid 不符要清掉 a.tv")
	}
}

func TestStructMsgWhileRunningSendsNoPage(t *testing.T) {
	a, cs := openApp(t, 0)
	a.setFocus(paneTree)
	a.treeList.cur = tableIdx(t, a, "st_t")
	m, cmd := a.Update(key("enter"))
	a = m.(App)
	msg := cmd()
	a.running = true // 取結構期間在編輯區 Ctrl+R
	m, cmd = a.Update(msg)
	a = m.(App)
	if cmd != nil || cs.execs.Load() != 0 || a.tv == nil || a.tv.content != loadBusy || !a.tv.pkKnown {
		t.Fatalf("不送頁查詢：execs=%d tv=%+v", cs.execs.Load(), a.tv)
	}
	a.setFocus(paneResult)
	m, cmd = a.Update(key("d"))
	a = m.(App)
	if cmd != nil || cs.execs.Load() != 0 {
		t.Error("內容頁按 d 不送任何查詢")
	}
	a = send(t, a, execDoneMsg{sess: a.sess, n: 1})
	if a.tv != nil {
		t.Error("previewID 為 0 的 execDone 要清掉 a.tv")
	}
}

func TestOpenTableWhileRunningRejected(t *testing.T) {
	a, cs := openApp(t, 0)
	a.running = true
	a.setFocus(paneTree)
	a.treeList.cur = tableIdx(t, a, "st_t")
	m, cmd := a.Update(key("enter"))
	a = m.(App)
	if cmd != nil || a.tv != nil || !strings.Contains(a.status, "查詢執行中") || cs.structs.Load() != 0 {
		t.Errorf("執行中不開表：tv=%+v status=%q", a.tv, a.status)
	}
}

func TestDAfterStructureThreeStates(t *testing.T) {
	// 已快取
	a, cs := openApp(t, 0)
	m, cmd := a.openTable("st_t", pageStruct)
	a = settle(t, m.(App), cmd)
	a.setFocus(paneResult)
	a = send(t, a, key("d"))
	if cs.structs.Load() != 1 || cs.execs.Load() != 1 || len(cs.counts) != 1 || a.tv.content != loadDone || a.tv.page != pageContent {
		t.Errorf("已快取直接送頁查詢與 COUNT：structs=%d execs=%d counts=%v", cs.structs.Load(), cs.execs.Load(), cs.counts)
	}
	// 載入中
	b, cs := openApp(t, 0)
	m, cmd = b.openTable("st_t", pageStruct)
	b = m.(App)
	b.setFocus(paneResult)
	m, c2 := b.Update(key("d"))
	b = m.(App)
	if c2 != nil || b.running || cs.execs.Load() != 0 || b.tv.content != loadBusy || b.tv.page != pageContent {
		t.Fatalf("結構載入中等它回來：execs=%d tv=%+v", cs.execs.Load(), b.tv)
	}
	b = settle(t, b, cmd)
	if cs.execs.Load() != 1 || b.tv.content != loadDone || cs.structs.Load() != 1 {
		t.Errorf("structMsg 回來才送：execs=%d structs=%d", cs.execs.Load(), cs.structs.Load())
	}
	// 失敗
	c, cs := openApp(t, 0)
	cs.fail = errors.New("boom")
	m, cmd = c.openTable("st_t", pageStruct)
	c = settle(t, m.(App), cmd)
	c.setFocus(paneResult)
	c = send(t, c, key("d"))
	if strings.Contains(lastSQL(cs), "ORDER BY") || cs.execs.Load() != 1 || !strings.Contains(c.status, "沒有主鍵") {
		t.Errorf("結構失敗走沒有主鍵：sql=%q status=%q", lastSQL(cs), c.status)
	}
}

func TestStartPageWaitsForPrimaryKey(t *testing.T) {
	a, cs := openApp(t, 0)
	a.tv = &tableView{id: 1, qid: 2, cid: 3, table: "st_t", page: pageContent, content: loadDone}
	m, cmd := a.startPage(pageReq{pageNo: 2})
	a = m.(App)
	if cmd != nil || cs.execs.Load() != 0 || !strings.Contains(a.status, "結構載入中") || a.tv.qid != 2 {
		t.Errorf("pkKnown 為 false 不動作：status=%q", a.status)
	}
}

var _ tea.Msg = countMsg{}
