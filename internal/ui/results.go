package ui

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/miyago9267/dbee/internal/db"
)

const maxColWidth = 40

// resultView 是自己畫的結果表：固定表頭、水平捲動、可選儲存格。
type resultView struct {
	cols    []string
	rows    [][]db.Value
	widths  []int
	text    string // 非表格內容（影響筆數、錯誤）
	isErr   bool
	cr, cc  int
	top     int
	leftCol int
	w, h    int
}

func (v *resultView) setTable(r *db.Result) {
	*v = resultView{cols: r.Columns, rows: r.Rows, w: v.w, h: v.h}
	v.widths = make([]int, len(r.Columns))
	for i, c := range r.Columns {
		v.widths[i] = ansi.StringWidth(c)
	}
	for _, row := range r.Rows {
		for i, c := range row {
			v.widths[i] = max(v.widths[i], ansi.StringWidth(oneLine(c)))
		}
	}
	for i := range v.widths {
		v.widths[i] = min(v.widths[i], maxColWidth)
	}
}

func (v *resultView) setText(s string, isErr bool) {
	*v = resultView{text: s, isErr: isErr, w: v.w, h: v.h}
}

func (v *resultView) isTable() bool { return v.cols != nil }

func oneLine(c db.Value) string {
	if c == nil {
		return "NULL"
	}
	return strings.NewReplacer("\r", "", "\n", "↵", "\t", " ").Replace(*c)
}

func (v *resultView) bodyH() int { return max(v.h-1, 1) }

func (v *resultView) move(dr, dc int) {
	if !v.isTable() {
		return
	}
	v.cr = min(max(v.cr+dr, 0), max(len(v.rows)-1, 0))
	v.cc = min(max(v.cc+dc, 0), max(len(v.cols)-1, 0))
	v.reveal()
}

// clamp 只把捲動位置限制在內容範圍內，不理會游標（滾輪與縮放用）。
func (v *resultView) clamp() {
	v.top = min(max(v.top, 0), max(len(v.rows)-v.bodyH(), 0))
	v.leftCol = min(max(v.leftCol, 0), v.maxLeft())
}

// maxLeft 是水平捲動的上限：最後一欄剛好完整可見的最左欄。
func (v *resultView) maxLeft() int {
	last := len(v.cols) - 1
	c := max(last, 0)
	for c > 0 && v.span(c-1, last) <= v.w {
		c--
	}
	return c
}

// reveal 捲動到游標可見（鍵盤移動與點擊用）。
func (v *resultView) reveal() {
	if v.cr < v.top {
		v.top = v.cr
	}
	if v.cr >= v.top+v.bodyH() {
		v.top = v.cr - v.bodyH() + 1
	}
	v.leftCol = min(v.leftCol, v.cc)
	for v.leftCol < v.cc && v.span(v.leftCol, v.cc) > v.w {
		v.leftCol++
	}
}

func (v *resultView) span(a, b int) int {
	n := 0
	for i := a; i <= b; i++ {
		n += v.widths[i] + 1
	}
	return n - 1
}

func (v *resultView) scroll(dy, dx int) {
	if v.isTable() {
		v.top, v.leftCol = v.top+dy, v.leftCol+dx
		v.clamp()
	}
}

// key 處理結果區按鍵；回傳 true 表示已處理。
func (v *resultView) key(s string) bool {
	page := v.bodyH()
	switch s {
	case "up":
		v.move(-1, 0)
	case "down":
		v.move(1, 0)
	case "left":
		v.move(0, -1)
	case "right":
		v.move(0, 1)
	case "pgup":
		v.move(-page, 0)
	case "pgdown":
		v.move(page, 0)
	case "home":
		v.move(0, -len(v.cols))
	case "end":
		v.move(0, len(v.cols))
	case "ctrl+home":
		v.move(-len(v.rows), 0)
	case "ctrl+end":
		v.move(len(v.rows), 0)
	default:
		return false
	}
	return true
}

func (v *resultView) cell() (string, bool) {
	if !v.isTable() || len(v.rows) == 0 || len(v.cols) == 0 {
		return "", false
	}
	c := v.rows[v.cr][v.cc]
	if c == nil {
		return "NULL", true
	}
	return *c, true
}

func (v *resultView) lines() []string {
	if !v.isTable() {
		st := dim
		if v.isErr {
			st = red
		}
		var out []string
		for _, l := range strings.Split(ansi.Hardwrap(v.text, max(v.w, 1), true), "\n") {
			out = append(out, st.Render(l))
		}
		return clip(out, v.h)
	}
	head := make([]string, 0, len(v.cols))
	rows := make([][]string, 0, v.bodyH())
	last := v.top + v.bodyH()
	for i := v.top; i < min(last, len(v.rows)); i++ {
		rows = append(rows, nil)
	}
	used := 0
	for c := v.leftCol; c < len(v.cols) && used < v.w; c++ {
		wd := min(v.widths[c], v.w-used)
		head = append(head, bold.Render(fit(ansi.Truncate(v.cols[c], wd, "…"), wd)))
		for i := range rows {
			r := v.top + i
			cv := v.rows[r][c]
			s := fit(ansi.Truncate(oneLine(cv), wd, "…"), wd)
			switch {
			case r == v.cr && c == v.cc:
				s = reverse.Render(s)
			case cv == nil:
				s = dim.Render(s)
			}
			rows[i] = append(rows[i], s)
		}
		used += wd + 1
	}
	out := []string{strings.Join(head, " ")}
	for _, r := range rows {
		out = append(out, strings.Join(r, " "))
	}
	return out
}

func (v *resultView) csv() string {
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	w.Write(v.cols)
	for _, r := range v.rows {
		rec := make([]string, len(r))
		for i, c := range r {
			if c != nil {
				rec[i] = *c
			}
		}
		w.Write(rec)
	}
	w.Flush()
	return b.String()
}

// json 以欄位順序輸出物件陣列，NULL 為 null。
func (v *resultView) json() string {
	var b strings.Builder
	b.WriteString("[")
	for i, r := range v.rows {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString("\n  {")
		for j, c := range r {
			if j > 0 {
				b.WriteString(", ")
			}
			k, _ := json.Marshal(v.cols[j])
			var val []byte = []byte("null")
			if c != nil {
				val, _ = json.Marshal(*c)
			}
			b.Write(k)
			b.WriteString(": ")
			b.Write(val)
		}
		b.WriteString("}")
	}
	b.WriteString("\n]\n")
	return b.String()
}

// prettyJSON 在內容是 JSON 物件或陣列時排版，否則原樣回傳。
func prettyJSON(s string) string {
	t := strings.TrimSpace(s)
	if t == "" || (t[0] != '{' && t[0] != '[') || !json.Valid([]byte(t)) {
		return s
	}
	var b bytes.Buffer
	if json.Indent(&b, []byte(t), "", "  ") != nil {
		return s
	}
	return b.String()
}
