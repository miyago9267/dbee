package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/miyago9267/dbee/internal/db"
	"github.com/miyago9267/dbee/internal/history"
)

func screen(a App) []string { return strings.Split(a.View().Content, "\n") }

func textAt(a App, x, y, n int) string {
	rows := screen(a)
	if y < 0 || y >= len(rows) {
		return ""
	}
	return ansi.Strip(ansi.Cut(rows[y], x, x+n))
}

func tableApp(t *testing.T, w, h int) App {
	a := sized(t, newApp(t), w, h)
	a.sess = nil
	one, two := "alpha", "beta"
	a.res.setTable(&db.Result{Columns: []string{"id", "name"}, Rows: [][]*string{{&one, &two}, {&two, &one}}, IsQuery: true})
	a.resize()
	a.tree = []treeItem{{db: "x"}, {db: "x", table: "orders"}, {db: "x", table: "users"}}
	a.schema = &db.Schema{Current: "x"}
	return a
}

func TestRegionsMatchView(t *testing.T) {
	a := tableApp(t, 100, 30)
	want := map[regionKind]func(r region) string{
		regToolbar: func(r region) string { return "[" },
		regConnRow: func(r region) string { return a.conns[r.idx].Name },
		regTreeRow: func(r region) string {
			if it := a.tree[r.idx]; it.table != "" {
				return it.table
			}
			return a.tree[r.idx].db
		},
		regResGrid: func(r region) string { return "id" },
		regEditor:  func(r region) string { return "" },
	}
	seen := map[regionKind]bool{}
	for _, r := range a.regions() {
		f, ok := want[r.kind]
		if !ok {
			continue
		}
		seen[r.kind] = true
		got := textAt(a, r.r.x, r.r.y, r.r.w)
		if !strings.Contains(strings.TrimLeft(got, "* +-"), f(r)) {
			t.Errorf("region %d %+v 在畫面上是 %q，預期含 %q", r.kind, r.r, got, f(r))
		}
	}
	for k := range want {
		if !seen[k] {
			t.Errorf("缺少 region %d", k)
		}
	}
}

func TestHitZOrder(t *testing.T) {
	a := tableApp(t, 100, 30)
	l, _ := a.layout()
	cases := []struct {
		x, y int
		kind regionKind
		idx  int
	}{
		{1, 0, regToolbar, int(tbRun)},
		{46, 0, regToolbar, int(tbConn)},
		{70, 0, regNone, 0},
		{2, l.conns.y + 1, regConnRow, 0},
		{2, l.conns.y + 1 + 1, regConnRow, 1},
		{2, l.conns.y + 4, regPane, int(paneConns)},
		{2, l.tree.y + 2, regTreeRow, 1},
		{l.conns.w - 1, 5, regDivV, 0},
		{l.edit.x, 5, regDivV, 0},
		{l.edit.x + 5, l.edit.y + l.edit.h - 1, regDivH, 0},
		{l.res.x + 5, l.res.y, regDivH, 0},
		{l.edit.x + 3, l.edit.y + 2, regEditor, 0},
		{l.res.x + 3, l.res.y + 2, regResGrid, 0},
	}
	for _, c := range cases {
		r, ok := a.hit(c.x, c.y)
		if c.kind == regNone {
			if ok && r.kind != regPane {
				t.Errorf("(%d,%d) 不該命中 %d", c.x, c.y, r.kind)
			}
			continue
		}
		if !ok || r.kind != c.kind || (c.kind != regDivV && c.kind != regDivH && r.idx != c.idx) {
			t.Errorf("(%d,%d) 命中 %+v ok=%v，預期 kind=%d idx=%d", c.x, c.y, r, ok, c.kind, c.idx)
		}
	}
	if _, ok := a.hit(-1, 3); ok {
		t.Error("負座標不該命中")
	}
	if _, ok := a.hit(100, 3); ok {
		t.Error("超出畫面不該命中")
	}
}

func TestHitOverlayIsModal(t *testing.T) {
	a := tableApp(t, 100, 30)
	a.ov = overlay{kind: ovCell, text: "hello"}
	box := a.overlayRect()
	if r, ok := a.hit(box.x+2, box.y+2); !ok || r.kind != regOverlayBox {
		t.Errorf("視窗內命中 %+v", r)
	}
	if r, ok := a.hit(1, 0); !ok || r.kind != regOutside {
		t.Errorf("視窗外（含工具列）應是 regOutside：%+v", r)
	}
	if got := textAt(a, box.x, box.y, 1); got != "╭" {
		t.Errorf("overlayRect 左上角與畫面不符：%q", got)
	}
}

func TestHistoryRowsMatchView(t *testing.T) {
	a := tableApp(t, 100, 30)
	var h []history.Entry
	for i := 0; i < 30; i++ {
		h = append(h, history.Entry{SQL: fmt.Sprintf("select %d", i), OK: true})
	}
	a.ov = overlay{kind: ovHistory, hist: h}
	a.ov.refilter()
	a.ov.hcur = 25
	n := 0
	for _, r := range a.regions() {
		if r.kind != regHistRow {
			continue
		}
		n++
		if got := textAt(a, r.r.x, r.r.y, r.r.w); !strings.Contains(got, fmt.Sprintf("select %d", a.ov.match[r.idx])) {
			t.Errorf("歷史列 %d 在畫面上是 %q", r.idx, got)
		}
	}
	if n == 0 {
		t.Fatal("沒有歷史列 region")
	}
	if r, ok := a.hit(a.overlayRect().x+3, a.overlayRect().y+1); !ok || r.kind != regOverlayBox {
		t.Errorf("搜尋列不是歷史列：%+v", r)
	}
}

func TestResultAt(t *testing.T) {
	a := tableApp(t, 100, 30)
	v := &a.res
	for _, c := range []struct {
		x, y     int
		row, col int
		head, ok bool
	}{
		{0, 0, 0, 0, true, true},
		{v.widths[0] + 1, 0, 0, 1, true, true},
		{0, 1, 0, 0, false, true},
		{v.widths[0] + 1, 2, 1, 1, false, true},
		{0, 3, 0, 0, false, false},
		{v.widths[0] + v.widths[1] + 5, 1, 0, 0, false, false},
	} {
		row, col, head, ok := v.at(c.x, c.y)
		if ok != c.ok || (ok && (row != c.row || col != c.col || head != c.head)) {
			t.Errorf("at(%d,%d)=(%d,%d,%v,%v)", c.x, c.y, row, col, head, ok)
		}
	}
	var txt resultView
	txt.setText("影響 1 筆", false)
	if _, _, _, ok := txt.at(0, 1); ok {
		t.Error("文字結果不該命中")
	}
}

func TestCellScrollClampIsPure(t *testing.T) {
	o := overlay{kind: ovCell, text: strings.Repeat("line\n", 100)}
	max := o.cellMaxTop(100, 28)
	if max <= 0 {
		t.Fatalf("maxTop=%d", max)
	}
	if o.cellMaxTop(100, 28) != max {
		t.Error("同輸入應同輸出")
	}
	if short := (overlay{kind: ovCell, text: "x"}); short.cellMaxTop(100, 28) != 0 {
		t.Error("短內容上限應為 0")
	}
}
