package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	sqle "github.com/dolthub/go-mysql-server"
	"github.com/dolthub/go-mysql-server/memory"
	"github.com/dolthub/go-mysql-server/server"
	gms "github.com/dolthub/go-mysql-server/sql"

	tea "charm.land/bubbletea/v2"

	"github.com/miyago9267/dbee/internal/config"
	"github.com/miyago9267/dbee/internal/db"
	"github.com/miyago9267/dbee/internal/history"
)

var (
	once    sync.Once
	mysqlDS string
)

func startMySQL(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("short mode")
	}
	once.Do(func() {
		pro := memory.NewDBProvider(memory.NewDatabase("testdb"))
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			panic(err)
		}
		srv, err := server.NewServer(server.Config{Protocol: "tcp", Listener: l}, sqle.NewDefault(pro), gms.NewContext, memory.NewSessionBuilder(pro), nil)
		if err != nil {
			panic(err)
		}
		go srv.Start()
		mysqlDS = fmt.Sprintf("root:S3cr3t@tcp(127.0.0.1:%d)/testdb", l.Addr().(*net.TCPAddr).Port)
	})
	return mysqlDS
}

// newApp 把 XDG 指到暫存目錄，寫入一般與正式兩個連線後建立 App。
func newApp(t *testing.T) App {
	t.Helper()
	ds := startMySQL(t)
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	conns := []config.Connection{
		{ID: "dev", Name: "dev", Type: "mysql", URL: ds},
		{ID: "prod", Name: "shop-prod", Type: "mysql", URL: ds, Prod: true},
	}
	b, _ := json.Marshal(conns)
	if err := os.MkdirAll(filepath.Dir(config.DefaultPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config.DefaultPath(), b, 0o600); err != nil {
		t.Fatal(err)
	}
	a := New()
	a = send(t, a, tea.WindowSizeMsg{Width: 160, Height: 45})
	return a
}

func key(s string) tea.Msg {
	switch s {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "ctrl+r":
		return tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl}
	case "ctrl+p":
		return tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl}
	case "alt+3":
		return tea.KeyPressMsg{Code: '3', Mod: tea.ModAlt}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	}
	return tea.KeyPressMsg{Code: []rune(s)[0], Text: s}
}

// send 送出訊息，並同步跑完產生的 cmd（含連鎖訊息）。
func send(t *testing.T, a App, msg tea.Msg) App {
	t.Helper()
	m, cmd := a.Update(msg)
	a = m.(App)
	return settle(t, a, cmd)
}

func settle(t *testing.T, a App, cmd tea.Cmd) App {
	t.Helper()
	if cmd == nil {
		return a
	}
	switch r := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range r {
			a = settle(t, a, c)
		}
	default:
		a = send(t, a, r)
	}
	return a
}

func connect(t *testing.T, a App, idx int) App {
	t.Helper()
	a.connList.cur = idx
	a.setFocus(paneConns)
	a = send(t, a, key("enter"))
	if a.sess == nil || a.active != idx {
		t.Fatalf("連線失敗: %s", a.status)
	}
	return a
}

func run(t *testing.T, a App, q string) App {
	t.Helper()
	a.ed.SetValue(q)
	a.setFocus(paneEditor)
	return send(t, a, key("ctrl+r"))
}

func TestConnectAndTree(t *testing.T) {
	a := newApp(t)
	a = connect(t, a, 0)
	if !strings.Contains(a.status, "已連線") || a.schema == nil || a.schema.Current != "testdb" {
		t.Fatalf("status=%q schema=%v", a.status, a.schema)
	}
	v := a.View().Content
	for _, want := range []string{"dev", "shop-prod", "正式", "testdb", "編輯區", "結果"} {
		if !strings.Contains(v, want) {
			t.Errorf("畫面缺少 %q", want)
		}
	}
	if strings.Contains(v, "S3cr3t") {
		t.Error("畫面出現密碼")
	}
}

func TestExecuteShowsResult(t *testing.T) {
	a := connect(t, newApp(t), 0)
	a = run(t, a, "SELECT 1 AS n, NULL AS z; SELECT 7 AS answer")
	// 游標在末尾，只跑最後一句。
	if !a.res.isTable() || a.res.cols[0] != "answer" || *a.res.rows[0][0] != "7" {
		t.Fatalf("結果不符: %+v %s", a.res.cols, a.status)
	}
	if !strings.Contains(a.status, "共跑 1 句") {
		t.Errorf("status=%q", a.status)
	}
	a.ed.SetValue("SELECT 1 AS n, NULL AS z; SELECT 2 AS m")
	a.setFocus(paneEditor)
	a = send(t, a, tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl})
	a = send(t, a, key("ctrl+r"))
	if !strings.Contains(a.status, "共跑 2 句") || a.res.cols[0] != "m" {
		t.Fatalf("選取執行 status=%q cols=%v", a.status, a.res.cols)
	}
	a = send(t, a, key("alt+3"))
	if a.focus != paneResult || !strings.Contains(a.View().Content, "answer") && !strings.Contains(a.View().Content, "m") {
		t.Fatal("alt+3 應聚焦結果區")
	}
}

func TestProdConfirmBlocksWrite(t *testing.T) {
	a := connect(t, newApp(t), 0)
	a = run(t, a, "CREATE TABLE guard (id INT PRIMARY KEY, v INT)")
	a = run(t, a, "INSERT INTO guard VALUES (1, 10)")
	a = connect(t, a, 1)

	a = run(t, a, "UPDATE guard SET v = 99")
	if a.ov.kind != ovConfirm || a.running {
		t.Fatalf("應跳出確認視窗，kind=%v running=%v", a.ov.kind, a.running)
	}
	if !strings.Contains(a.View().Content, "正式庫確認") {
		t.Error("畫面沒有確認視窗")
	}
	a = send(t, a, key("enter")) // 預設為否
	if a.ov.kind != ovNone {
		t.Fatal("enter 應視為否並關閉")
	}
	a = run(t, a, "SELECT v FROM guard")
	if a.ov.kind != ovNone || *a.res.rows[0][0] != "10" {
		t.Fatalf("被擋下的寫入不該生效，結果 %v", a.res.rows)
	}

	a = run(t, a, "UPDATE guard SET v = 99")
	a = send(t, a, key("y"))
	if !strings.Contains(a.res.text, "影響 1 筆") {
		t.Fatalf("按 y 應執行，text=%q status=%q", a.res.text, a.status)
	}
	a = run(t, a, "SELECT v FROM guard")
	if *a.res.rows[0][0] != "99" {
		t.Fatalf("寫入未生效: %v", *a.res.rows[0][0])
	}
}

func TestEscCancelsRunningQuery(t *testing.T) {
	a := connect(t, newApp(t), 0)
	a.ed.SetValue("SELECT SLEEP(30)")
	a.setFocus(paneEditor)
	m, cmd := a.Update(key("ctrl+r"))
	a = m.(App)
	if !a.running {
		t.Fatal("應在執行中")
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	time.Sleep(300 * time.Millisecond)
	m, _ = a.Update(key("esc"))
	a = m.(App)
	select {
	case msg := <-done:
		a = send(t, a, msg)
	case <-time.After(10 * time.Second):
		t.Fatal("Esc 後查詢沒有結束")
	}
	if a.running || !strings.Contains(a.res.text, "已取消") || !a.res.isErr {
		t.Fatalf("running=%v text=%q", a.running, a.res.text)
	}
	a = run(t, a, "SELECT 1 AS ok")
	if !a.res.isTable() {
		t.Fatalf("取消後連線應仍可用: %s", a.res.text)
	}
}

func TestEscClosesCompletionFirst(t *testing.T) {
	a := connect(t, newApp(t), 0)
	a.setFocus(paneEditor)
	a = send(t, a, key("s"))
	a = send(t, a, key("e"))
	if !a.ed.CompletionOpen() {
		t.Skip("補全視窗未自動叫出")
	}
	a.running = true
	called := false
	a.cancel = func() { called = true }
	a = send(t, a, key("esc"))
	if a.ed.CompletionOpen() || called {
		t.Fatalf("Esc 應先關補全而不是取消查詢: open=%v cancel=%v", a.ed.CompletionOpen(), called)
	}
}

func TestHistoryWrittenAndSearchable(t *testing.T) {
	a := connect(t, newApp(t), 0)
	a = run(t, a, "SELECT 1 AS first_query")
	a = run(t, a, "SELECT bad_syntax FROM")
	es, err := history.Load(history.DefaultPath(), 10)
	if err != nil || len(es) != 2 || es[0].OK || !es[1].OK || es[1].ConnID != "dev" {
		t.Fatalf("history=%+v err=%v", es, err)
	}
	fi, _ := os.Stat(history.DefaultPath())
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("history 權限 %v", fi.Mode().Perm())
	}
	a = send(t, a, key("ctrl+p"))
	for _, r := range "frstq" {
		a = send(t, a, key(string(r)))
	}
	if len(a.ov.match) != 1 {
		t.Fatalf("模糊搜尋應只剩一筆，got %d", len(a.ov.match))
	}
	a = send(t, a, key("enter"))
	if !strings.Contains(a.ed.Value(), "first_query") || a.focus != paneEditor {
		t.Fatalf("選取後應放回編輯區: %q", a.ed.Value())
	}
}

func TestQuitSavesAndRestoresBuffer(t *testing.T) {
	a := newApp(t)
	a.ed.SetValue("SELECT 'restore me'")
	_, cmd := a.Update(tea.KeyPressMsg{Code: 'q', Mod: tea.ModCtrl})
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("ctrl+q 應離開")
	}
	if b := New(); b.ed.Value() != "SELECT 'restore me'" {
		t.Fatalf("還原內容: %q", b.ed.Value())
	}
}

func TestFirstRunImportsNvimDbee(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	src := filepath.Join(root, "state", "nvim", "dbee", "persistence.json")
	os.MkdirAll(filepath.Dir(src), 0o700)
	os.WriteFile(src, []byte(`[{"id":"1","name":"x-prod","type":"mysql","url":"u"},{"id":"2","name":"m","type":"mongo","url":"u"}]`), 0o600)
	a := New()
	if len(a.conns) != 1 || !a.conns[0].Prod || !strings.Contains(a.status, "匯入 1 筆") {
		t.Fatalf("conns=%+v status=%q", a.conns, a.status)
	}
}

func TestPermissionWarningInStatus(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "state"))
	os.MkdirAll(filepath.Dir(config.DefaultPath()), 0o700)
	os.WriteFile(config.DefaultPath(), []byte(`[]`), 0o644)
	if a := New(); !a.statusErr || !strings.Contains(a.status, "權限") {
		t.Fatalf("status=%q", a.status)
	}
}

func TestCompletionSource(t *testing.T) {
	c := &catalog{}
	sc := schemaOf(map[string][]string{"hotel": {"id", "name", "stars"}, "orders": {"id", "status", "note"}})
	c.set(sc, 0)
	text := "SELECT sta FROM orders; SELECT * FROM hotel"
	got := c.complete("s", text, 10)
	if len(got) < 3 || got[0].Text != "status" || got[0].Kind != "column" {
		t.Fatalf("引用表 orders 的欄位應排最前: %+v", got[:min(len(got), 4)])
	}
	if tb := c.complete("ho", text, len(text)); tb[0].Text != "hotel" || tb[0].Kind != "table" {
		t.Fatalf("%+v", tb)
	}
	if kw := c.complete("sel", text, 3); kw[len(kw)-1].Text != "SELECT" {
		t.Fatalf("%+v", kw)
	}
}

func TestFuzzy(t *testing.T) {
	if _, ok := fuzzyScore("sfo", "SELECT * FROM orders"); !ok {
		t.Error("子序列應符合")
	}
	if _, ok := fuzzyScore("zzz", "SELECT 1"); ok {
		t.Error("不該符合")
	}
	a, _ := fuzzyScore("sel", "select 1")
	b, _ := fuzzyScore("sel", "xxs e l")
	if a >= b {
		t.Error("連續且靠前的分數應較小")
	}
}

func TestResultViewClipsAndScrolls(t *testing.T) {
	long := strings.Repeat("長", 60)
	var v resultView
	v.w, v.h = 30, 6
	one, null := "1", (*string)(nil)
	v.setTable(&dbResult{Columns: []string{"a", "b", "c"}, Rows: [][]*string{{&one, &long, null}, {&one, &one, &one}}, IsQuery: true})
	if v.widths[1] != maxColWidth {
		t.Fatalf("欄寬上限 %d", v.widths[1])
	}
	if l := strings.Join(v.lines(), "\n"); !strings.Contains(l, "…") {
		t.Error("超過 40 應截斷並加 …")
	}
	v.move(0, 1)
	v.move(0, 1)
	if v.leftCol == 0 {
		t.Error("游標移到第 3 欄時應水平捲動")
	}
	if c, ok := v.cell(); !ok || c != "NULL" {
		t.Errorf("cell=%q", c)
	}
	if got := prettyJSON(`{"a":[1,2]}`); !strings.Contains(got, "\n  \"a\"") {
		t.Errorf("JSON 應排版: %q", got)
	}
	if !strings.HasPrefix(v.csv(), "a,b,c\n1,") || !strings.Contains(v.json(), `"c": null`) {
		t.Errorf("csv/json: %q %q", v.csv(), v.json())
	}
}

type dbResult = db.Result

func schemaOf(t map[string][]string) *db.Schema { return &db.Schema{Tables: t, Current: "x"} }

type resetSession struct {
	db.Session
	ran []string
}

func (s *resetSession) Exec(_ context.Context, q string, _ int) (*db.Result, error) {
	s.ran = append(s.ran, q)
	return &db.Result{IsQuery: true, Columns: []string{"x"}, Truncated: q == "BIG", SessionReset: q == "BIG"}, nil
}

func (s *resetSession) Schema(context.Context) (*db.Schema, error) { return &db.Schema{}, nil }

func TestBatchStopsOnSessionReset(t *testing.T) {
	a := connect(t, newApp(t), 0)
	fs := &resetSession{Session: a.sess}
	a.sess = fs
	a = send(t, a, execDoneMsg{})
	m, cmd := a.start([]string{"BEGIN", "BIG", "INSERT INTO t VALUES (2)", "ROLLBACK"})
	a = settle(t, m.(App), cmd)
	if strings.Join(fs.ran, ",") != "BEGIN,BIG" {
		t.Fatalf("session 重置後不應繼續執行: %v", fs.ran)
	}
	if !strings.Contains(a.status, "批次已中止") || !strings.Contains(a.status, "session 已重置") {
		t.Fatalf("status=%q", a.status)
	}
}

func TestZeroColumnResultDoesNotPanic(t *testing.T) {
	var v resultView
	v.setTable(&db.Result{IsQuery: true, Columns: []string{}, Rows: [][]db.Value{{}}})
	v.move(0, 1)
	if _, ok := v.cell(); ok {
		t.Fatal("零欄位結果不應有儲存格")
	}
}

func TestBlurClosesCompletionSoEscCancels(t *testing.T) {
	a := connect(t, newApp(t), 0)
	a.setFocus(paneEditor)
	a = send(t, a, key("s"))
	a = send(t, a, key("e"))
	if !a.ed.CompletionOpen() {
		t.Skip("補全視窗未自動叫出")
	}
	a.setFocus(paneResult)
	if a.ed.CompletionOpen() {
		t.Fatal("失焦後補全應關閉")
	}
	a.running = true
	called := false
	a.cancel = func() { called = true }
	a = send(t, a, key("esc"))
	if !called {
		t.Fatal("Esc 應取消查詢")
	}
}

func TestInsertHistoryPlacement(t *testing.T) {
	a := connect(t, newApp(t), 0)
	tests := []struct {
		name, text string
		cursor     int
		want       string
		wantCursor int
	}{
		{"empty editor inserts directly", "", 0, "SELECT 9", 8},
		{"blank-only editor is treated as empty", " \n", 0, "SELECT 9", 8},
		{"after last statement with blank line", "SELECT 1;", 3, "SELECT 1;\n\nSELECT 9", 11},
		{"statement without semicolon gets one", "select 1", 8, "select 1;\n\nSELECT 9", 11},
		{"inserted after cursor statement and before the next", "SELECT 1;\nSELECT 2;", 3, "SELECT 1;\n\nSELECT 9;\n\nSELECT 2;", 11},
		{"multi-line statement inserts after its last line", "SELECT 1\nFROM t;\nSELECT 2;", 2, "SELECT 1\nFROM t;\n\nSELECT 9;\n\nSELECT 2;", 18},
		{"comments only appends at end", "-- note", 3, "-- note\n\nSELECT 9", 9},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a.ed.SetValue(tt.text)
			a.ed.SetCursorOffset(tt.cursor)
			a.insertHistory("SELECT 9")
			if a.ed.Value() != tt.want || a.ed.CursorOffset() != tt.wantCursor {
				t.Errorf("got %q cursor %d, want %q cursor %d", a.ed.Value(), a.ed.CursorOffset(), tt.want, tt.wantCursor)
			}
		})
	}
}

func TestInsertHistoryWithoutConnection(t *testing.T) {
	a := newApp(t)
	a.ed.SetValue("SELECT 1")
	a.ed.SetCursorOffset(3)
	a.insertHistory("SELECT 9")
	if want := "SELECT 1;\n\nSELECT 9"; a.ed.Value() != want {
		t.Errorf("got %q, want %q", a.ed.Value(), want)
	}
}

func TestPaneTitlesMatchAltKeys(t *testing.T) {
	a := connect(t, newApp(t), 0)
	v := a.View().Content
	for _, want := range []string{"1 連線", "1 資料庫", "2 編輯區", "3 結果"} {
		if !strings.Contains(v, want) {
			t.Errorf("畫面缺少窗格標題 %q", want)
		}
	}
}

func TestStatusHintsRollbackWhenTxAborted(t *testing.T) {
	a := connect(t, newApp(t), 0)
	a = send(t, a, execDoneMsg{sess: a.sess, err: context.Canceled, txFailed: true})
	if !strings.Contains(a.status, "ROLLBACK") || !a.statusErr {
		t.Fatalf("status=%q", a.status)
	}
}
