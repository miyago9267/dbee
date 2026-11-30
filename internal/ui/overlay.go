package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/miyago9267/dbee/internal/history"
)

type overlayKind int

const (
	ovNone overlayKind = iota
	ovConfirm
	ovCell
	ovHistory
	ovConns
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
	hcur  int    // ovHistory、ovConns：游標

	openedAt time.Time // ovConfirm：開啟時間，400ms 內不接受「是」的點擊
	picks    []pick    // ovConns：連線清單
}

type pick struct {
	name         string
	prod, active bool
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

const (
	btnYes = "[ 是 (y) ]"
	btnNo  = "[ 否 ]"
	btnGap = 2
)

// confirmContent 回傳確認視窗按鈕列以上的內容。內框高度 ih 不夠時依序縮減：提示行、空白行（頂端、說明後、按鈕前）、
// 語句清單（每次少一句，「…還有 N 句」併到最後一列尾端），按鈕列永遠留在內框最後一行。
func (o overlay) confirmContent(iw, ih int) (lines []string, title string) {
	nat := min(len(o.stmts), 3)
	type level struct {
		k   int
		sep bool
	}
	levels := []level{{nat, len(o.stmts) > nat}}
	for k := nat; k >= 1; k-- {
		if k < len(o.stmts) {
			levels = append(levels, level{k, false})
		}
	}
	build := func(lv level, hint bool, pad int) []string {
		var l []string
		blank := func(on bool) {
			if on {
				l = append(l, "")
			}
		}
		blank(pad >= 3)
		l = append(l, red.Render(" 正式庫："+o.conn), " 以下語句會寫入，或無法判定為唯讀：")
		blank(pad >= 2)
		rest := len(o.stmts) - lv.k
		for i := 0; i < lv.k; i++ {
			s := "  " + flat(o.stmts[i])
			if i == lv.k-1 && rest > 0 && !lv.sep {
				tail := fmt.Sprintf(" …還有 %d 句", rest)
				s = ansi.Truncate(s, iw-ansi.StringWidth(tail), "") + tail
			}
			l = append(l, s)
		}
		if lv.sep {
			l = append(l, dim.Render(fmt.Sprintf("  …還有 %d 句", rest)))
		}
		blank(pad >= 1)
		if hint {
			l = append(l, bold.Render(" 執行嗎？ y 執行 / 其他鍵取消（預設：否）"))
		}
		return l
	}
	for _, lv := range levels {
		for _, c := range []struct {
			hint bool
			pad  int
		}{{true, 3}, {false, 3}, {false, 2}, {false, 1}, {false, 0}} {
			lines, title = build(lv, c.hint, c.pad), "正式庫確認"
			if !c.hint {
				title = "正式庫確認（y 執行，其他鍵取消）"
			}
			if len(lines) <= ih-1 {
				return
			}
		}
	}
	return
}

func btnStart(iw int) int {
	return max((iw-ansi.StringWidth(btnYes)-btnGap-ansi.StringWidth(btnNo))/2, 0)
}

func buttonRow(iw int) string {
	return strings.Repeat(" ", btnStart(iw)) + bold.Render(btnYes) + strings.Repeat(" ", btnGap) + btnNo
}

// size 是方框在 w x h（本體）畫面上的大小。
func (o overlay) size(w, h int) (bw, bh int) {
	bw, bh = min(max(w*3/4, 40), w), min(max(h*3/4, 8), h)
	switch o.kind {
	case ovConfirm:
		l, _ := o.confirmContent(bw-2, bh-2)
		bh = min(len(l)+3, bh)
	case ovConns:
		bh = min(max(len(o.picks), 1)+2, bh)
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
		l, title := o.confirmContent(iw, ih)
		return box(title, append(l, buttonRow(iw)), bw, bh, true)
	case ovConns:
		var lines []string
		top, n := viewport(o.hcur, len(o.picks), ih)
		for i := top; i < top+n; i++ {
			p := o.picks[i]
			mark, tag := "  ", ""
			if p.active {
				mark = "* "
			}
			if p.prod {
				tag = " 正式"
			}
			l := fit(mark+p.name, iw-ansi.StringWidth(tag))
			switch {
			case i == o.hcur && p.prod:
				l = reverse.Render(l) + redRev.Render(tag)
			case i == o.hcur:
				l = reverse.Render(l + tag)
			case p.prod:
				l += red.Render(tag)
			}
			lines = append(lines, l)
		}
		return box("選擇連線（Enter 連線，Esc 關閉）", lines, bw, bh, true)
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
