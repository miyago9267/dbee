package ui

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/miyago9267/dbee/internal/db"
)

func sp(s string) *string { return &s }

func colView(vals ...*string) *resultView {
	r := &db.Result{Columns: []string{"k", "i"}, IsQuery: true}
	for i, v := range vals {
		r.Rows = append(r.Rows, []*string{v, sp(fmt.Sprint(i))})
	}
	v := &resultView{w: 40, h: 20}
	v.setTable(r)
	return v
}

// order 回傳排序後依畫面順序的第 1 欄值，NULL 寫成 <nil>。
func shown(v *resultView) []string {
	var out []string
	for i := range v.rows {
		if c, _ := v.val(i, 0); c == nil {
			out = append(out, "<nil>")
		} else {
			out = append(out, *c)
		}
	}
	return out
}

func TestSortNumericAndStringColumns(t *testing.T) {
	for _, c := range []struct {
		name string
		in   []*string
		asc  string
	}{
		{"數字", []*string{sp("10"), sp("9"), sp("100")}, "[9 10 100]"},
		{"混字串", []*string{sp("10"), sp("9"), sp("a"), sp("100")}, "[10 100 9 a]"},
		{"空字串整欄當字串", []*string{sp(""), sp("5"), sp("10")}, "[ 10 5]"},
		{"科學記號與正負", []*string{sp("1e3"), sp("-2.5"), sp("+7"), sp(".5")}, "[-2.5 .5 +7 1e3]"},
		{"NaN", []*string{sp("NaN"), sp("5")}, "[5 NaN]"},
		{"十六進位", []*string{sp("0x10"), sp("5")}, "[0x10 5]"},
		{"底線", []*string{sp("1_0"), sp("5")}, "[1_0 5]"},
		{"bigint", []*string{sp("9007199254740993"), sp("9007199254740992")}, "[9007199254740992 9007199254740993]"},
	} {
		v := colView(c.in...)
		v.sortBy(0)
		if got := fmt.Sprint(shown(v)); got != c.asc {
			t.Errorf("%s 升冪 %s，預期 %s", c.name, got, c.asc)
		}
	}
}

func TestSortNullLastAndStable(t *testing.T) {
	v := colView(sp("b"), nil, sp("a"), sp("b"), nil, sp("a"))
	v.sortBy(0)
	if got := fmt.Sprint(shown(v)); got != "[a a b b <nil> <nil>]" {
		t.Errorf("升冪 %s", got)
	}
	if ids := fmt.Sprint(v.order); ids != "[2 5 0 3 1 4]" {
		t.Errorf("升冪穩定 %s", ids)
	}
	v.sortBy(0)
	if got := fmt.Sprint(shown(v)); got != "[b b a a <nil> <nil>]" {
		t.Errorf("降冪 %s", got)
	}
	if ids := fmt.Sprint(v.order); ids != "[0 3 2 5 1 4]" {
		t.Errorf("降冪穩定 %s", ids)
	}
	v.sortBy(0)
	if v.order != nil || v.sortDir != sortNone || fmt.Sprint(shown(v)) != "[b <nil> a b <nil> a]" {
		t.Errorf("第三下回原順序：%v", shown(v))
	}
}

func TestSortCycleAndSwitchColumn(t *testing.T) {
	v := colView(sp("b"), sp("a"))
	v.sortBy(0)
	v.sortBy(1)
	if v.sortCol != 1 || v.sortDir != sortAsc {
		t.Errorf("換欄應從升冪開始：%d %v", v.sortCol, v.sortDir)
	}
}

func TestSortKeepsDataAndFollowsCursor(t *testing.T) {
	v := colView(sp("c"), sp("a"), sp("b"))
	before := make([][]*string, len(v.rows))
	copy(before, v.rows)
	v.cr = 0 // 原列 0 = "c"
	v.sortBy(0)
	if v.cr != 2 {
		t.Errorf("游標應跟著 c 到第 3 列：%d", v.cr)
	}
	if c, _ := v.cell(); c != "c" {
		t.Errorf("cell=%q", c)
	}
	if !reflect.DeepEqual(before, v.rows) {
		t.Error("不該改動資料")
	}
	if got := v.csv(); got != "k,i\na,1\nb,2\nc,0\n" {
		t.Errorf("csv 依畫面順序：%q", got)
	}
	if got := v.json(); !strings.HasPrefix(got, "[\n  {\"k\": \"a\", \"i\": \"1\"},") {
		t.Errorf("json 依畫面順序：%q", got)
	}
}

func TestSortHeaderMarker(t *testing.T) {
	v := colView(sp("b"), sp("a"))
	v.widths[0] = 6
	v.sortBy(0)
	if h := ansi.Strip(v.lines()[0]); !strings.HasPrefix(h, "k ^") {
		t.Errorf("升冪表頭 %q", h)
	}
	v.sortBy(0)
	if h := ansi.Strip(v.lines()[0]); !strings.HasPrefix(h, "k v") {
		t.Errorf("降冪表頭 %q", h)
	}
	v.cols[0] = "very_long_name"
	v.widths[0] = 8
	h := ansi.Strip(v.lines()[0])
	if !strings.HasPrefix(h, "very_lo… v") || ansi.StringWidth(strings.Split(h, " i")[0]) != 10 {
		t.Errorf("欄名被截短但標示仍在：%q", h)
	}
}

func TestSortClickThroughApp(t *testing.T) {
	a, clk := withClock(wideApp(t, 3, 2))
	a.res.rows[0][0], a.res.rows[1][0], a.res.rows[2][0] = sp("c"), sp("a"), sp("b")
	hx, hy := resPos(a, 1, 0)
	var dirs []sortDir
	for i := 0; i < 4; i++ {
		clk.add(100) // 連點也每下前進
		a, _ = press(a, hx, hy)
		dirs = append(dirs, a.res.sortDir)
	}
	if fmt.Sprint(dirs) != "[1 2 0 1]" || a.focus != paneResult {
		t.Errorf("循環 %v", dirs)
	}
	x, y := resPos(a, 1, 1) // 排序後第 1 列
	clk.add(1000)
	a, _ = press(a, x, y)
	if c, _ := a.res.cell(); c != "a" {
		t.Errorf("排序後點第 1 列應是 a：%q", c)
	}
}

func TestResultAccessorsSurviveOutOfRange(t *testing.T) {
	v := colView(sp("a"))
	v.cr, v.cc = 9, 9
	if _, ok := v.cell(); ok {
		t.Error("超出範圍不該有值")
	}
	v.lines()
	v.at(500, 500)
	v.sortBy(9)
	var txt resultView
	txt.setText("x", false)
	txt.sortBy(0)
	if _, ok := txt.cell(); ok {
		t.Error("文字結果沒有儲存格")
	}
}

func TestSortedNarrowColumnShowsFullNameAndMarker(t *testing.T) {
	r := &db.Result{Columns: []string{"id", "stars"}, IsQuery: true,
		Rows: [][]*string{{sp("1"), sp("5")}, {sp("2"), sp("3")}}}
	v := &resultView{w: 40, h: 20}
	v.setTable(r)
	plain := ansi.Strip(v.lines()[0])
	if !strings.HasPrefix(plain, "id stars") {
		t.Fatalf("未排序表頭 %q", plain)
	}
	v.sortBy(1)
	if h := ansi.Strip(v.lines()[0]); !strings.HasPrefix(h, "id stars ^") {
		t.Errorf("升冪表頭要完整 stars ^：%q", h)
	}
	if _, c, head, ok := v.at(7, 0); !ok || !head || c != 1 {
		t.Errorf("加寬後的標示格仍屬 stars：c=%d head=%v ok=%v", c, head, ok)
	}
	v.sortBy(1)
	v.sortBy(1)
	if h := ansi.Strip(v.lines()[0]); !strings.HasPrefix(h, "id stars") || strings.Contains(h, "^") || strings.Contains(h, " v") {
		t.Errorf("取消排序要恢復原寬：%q", h)
	}
}
