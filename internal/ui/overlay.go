package ui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/miyago9267/dbee/internal/history"
)

type overlayKind int

const (
	ovNone overlayKind = iota
	ovConfirm
	ovCell
	ovHistory
)

type overlay struct {
	kind  overlayKind
	stmts []string // ovConfirm：待執行語句
	conn  string   // ovConfirm：連線名稱
	text  string   // ovCell：完整內容
	top   int      // ovCell：捲動
	hist  []history.Entry
	query string // ovHistory：搜尋字串
	match []int  // ovHistory：符合的 hist 索引，已依分數排序
	hcur  int
}

// fuzzyScore 以子序列比對，不分大小寫；分數越小越好（起點越前、間隔越少）。
func fuzzyScore(q, s string) (int, bool) {
	qr, sr := []rune(strings.ToLower(q)), []rune(strings.ToLower(s))
	score, j, prev := 0, 0, -1
	for i, r := range sr {
		if j < len(qr) && r == qr[j] {
			if j == 0 {
				score += i
			} else {
				score += i - prev - 1
			}
			prev = i
			j++
		}
	}
	return score, j == len(qr)
}

func (o *overlay) refilter() {
	type sc struct{ i, s int }
	var ms []sc
	for i, e := range o.hist {
		if s, ok := fuzzyScore(o.query, e.SQL); ok {
			ms = append(ms, sc{i, s})
		}
	}
	sort.SliceStable(ms, func(a, b int) bool { return ms[a].s < ms[b].s })
	o.match = o.match[:0]
	for _, m := range ms {
		o.match = append(o.match, m.i)
	}
	o.hcur = 0
}

func (o *overlay) selected() (history.Entry, bool) {
	if o.hcur < len(o.match) {
		return o.hist[o.match[o.hcur]], true
	}
	return history.Entry{}, false
}

func flat(s string) string { return strings.Join(strings.Fields(s), " ") }

func (o overlay) confirmLines() []string {
	lines := []string{"", red.Render(" 正式庫：" + o.conn), " 以下語句會寫入，或無法判定為唯讀：", ""}
	for i, s := range o.stmts {
		if i == 3 {
			lines = append(lines, dim.Render(fmt.Sprintf("  …還有 %d 句", len(o.stmts)-3)))
			break
		}
		lines = append(lines, "  "+flat(s))
	}
	return append(lines, "", bold.Render(" 執行嗎？ y 執行 / 其他鍵取消（預設：否）"))
}

// size 是方框在 w x h（本體）畫面上的大小。
func (o overlay) size(w, h int) (bw, bh int) {
	bw, bh = min(max(w*3/4, 40), w), min(max(h*3/4, 8), h)
	if o.kind == ovConfirm {
		bh = min(len(o.confirmLines())+2, bh)
	}
	return
}

func (o overlay) cellLines(iw int) []string {
	return strings.Split(ansi.Hardwrap(o.text, iw, true), "\n")
}

// cellMaxTop 是儲存格視窗捲動量的上限，Update 與 View 共用。
func (o overlay) cellMaxTop(w, h int) int {
	bw, bh := o.size(w, h)
	return max(len(o.cellLines(bw-2))-(bh-2), 0)
}

// render 回傳疊在 w x h 畫面上的方框。
func (o *overlay) render(w, h int) []string {
	bw, bh := o.size(w, h)
	iw, ih := bw-2, bh-2
	switch o.kind {
	case ovConfirm:
		return box("正式庫確認", o.confirmLines(), bw, bh, true)
	case ovCell:
		o.top = min(max(o.top, 0), o.cellMaxTop(w, h))
		return box("儲存格內容（Esc 關閉，上下捲動）", o.cellLines(iw)[o.top:], bw, bh, true)
	case ovHistory:
		lines := []string{accent.Render("> ") + o.query + reverse.Render(" ")}
		top, _ := o.histWindow(ih)
		for i := top; i < len(o.match) && len(lines) < ih; i++ {
			e := o.hist[o.match[i]]
			mark := "  "
			if !e.OK {
				mark = red.Render("✗ ")
			}
			l := mark + flat(e.SQL)
			if i == o.hcur {
				l = reverse.Render(fit(ansi.Strip(l), iw))
			}
			lines = append(lines, l)
		}
		return box(fmt.Sprintf("歷史 %d/%d（Enter 放回編輯區）", len(o.match), len(o.hist)), lines, bw, bh, true)
	}
	return nil
}
