package ui

import "github.com/charmbracelet/x/ansi"

type regionKind int

const (
	regNone regionKind = iota
	regToolbar
	regDivV
	regDivH
	regConnRow
	regTreeRow
	regResGrid
	regEditor
	regPane
	regTreeCol
	regOverlayBox
	regHistRow
	regConfirmYes
	regConfirmNo
	regConnPickRow
	regOutside
	regMenuItem
	regMenuBox
	regResTab
	regResBar  // idx 0 文字區、1 ✗
	regResPage // idx 0 ◀、1 ▶
)

// region 是一塊可被點擊的矩形；idx 的意義依 kind 而定（按鈕種類、項目索引、窗格）。
type region struct {
	r    rect
	kind regionKind
	idx  int
}

func (r rect) inner() rect { return rect{r.x + 1, r.y + 1, r.w - 2, r.h - 2} }

// overlayRect 是彈出視窗的方框位置；繪圖與命中共用。
func (a App) overlayRect() rect {
	bh := a.h - 2
	w, h := a.ov.size(a.w, bh)
	return rect{(a.w - w) / 2, 1 + (bh-h)/2, w, h}
}

// viewport 回傳游標 cur 在 total 個項目、可見 h 列下的第一個可見項目與可見數量。
func viewport(cur, total, h int) (top, n int) {
	top = max(cur-(h-1), 0)
	return top, max(min(total-top, h), 0)
}

// histWindow 回傳歷史清單內框高度 ih 下的第一個可見項目與可見數量（第一行是搜尋列）。
func (o overlay) histWindow(ih int) (top, n int) { return viewport(o.hcur, len(o.match), ih-1) }

// confirmButtons 是確認視窗兩個按鈕的矩形，固定在內框最後一行；繪圖與命中共用。
func (a App) confirmButtons() (yes, no rect) {
	in := a.overlayRect().inner()
	x, y := in.x+btnStart(in.w), in.y+in.h-1
	yes = rect{x, y, ansi.StringWidth(btnYes), 1}
	return yes, rect{yes.x + yes.w + btnGap, y, ansi.StringWidth(btnNo), 1}
}

// regions 回傳目前所有可點擊的矩形，最上層在前。只依 App 狀態計算，View 與 Update 各自呼叫。
func (a App) regions() []region {
	l, ok := a.layout()
	if !ok {
		return nil
	}
	var rs []region
	if a.menu.open {
		box := menuRect(a.menu, a.w, a.h)
		for i := range a.menu.items {
			rs = append(rs, region{rect{box.x + 1, box.y + 1 + i, box.w - 2, 1}, regMenuItem, i})
		}
		return append(rs, region{box, regMenuBox, 0}, region{rect{0, 0, a.w, a.h}, regOutside, 0})
	}
	if a.ov.kind != ovNone {
		box := a.overlayRect()
		in := box.inner()
		switch a.ov.kind {
		case ovHistory:
			top, n := a.ov.histWindow(in.h)
			for i := 0; i < n; i++ {
				rs = append(rs, region{rect{in.x, in.y + 1 + i, in.w, 1}, regHistRow, top + i})
			}
		case ovConns:
			top, n := viewport(a.ov.hcur, len(a.ov.picks), in.h)
			for i := 0; i < n; i++ {
				rs = append(rs, region{rect{in.x, in.y + i, in.w, 1}, regConnPickRow, top + i})
			}
		case ovConfirm:
			yes, no := a.confirmButtons()
			rs = append(rs, region{yes, regConfirmYes, 0}, region{no, regConfirmNo, 0})
		}
		return append(rs, region{box, regOverlayBox, 0}, region{rect{0, 0, a.w, a.h}, regOutside, 0})
	}
	for _, b := range toolbarLayout(a.w, a.toolbarConn()) {
		rs = append(rs, region{rect{b.x, 0, ansi.StringWidth(b.label), 1}, regToolbar, int(b.kind)})
	}
	if a.tv != nil {
		tabs := resTabs(l.res.w, a.tv.page)
		for _, t := range tabs {
			rs = append(rs, region{rect{l.res.x + t.x, l.res.y, t.w, 1}, regResTab, t.idx})
		}
		if a.barOn() {
			if x, bw, ok := pagerSpan(l.res.w, tabs, pagerLabel(a.tv)); ok {
				rs = append(rs, region{rect{l.res.x + x, l.res.y, 2, 1}, regResPage, 0},
					region{rect{l.res.x + x + bw - 2, l.res.y, 2, 1}, regResPage, 1})
			}
			bar, _ := a.resRects()
			text := bar.w
			if a.tv.bar != "" || a.tv.where != "" {
				text -= barTailW
				rs = append(rs, region{rect{bar.x + text, bar.y, barTailW, 1}, regResBar, 1})
			}
			rs = append(rs, region{rect{bar.x, bar.y, text, 1}, regResBar, 0})
		}
	}
	rs = append(rs,
		region{rect{l.conns.w - 1, l.conns.y, 2, l.tree.y + l.tree.h - l.conns.y}, regDivV, 0},
		region{rect{l.edit.x, l.edit.y + l.edit.h - 1, l.edit.w, 2}, regDivH, 0})
	rows := func(r rect, top, n int, kind regionKind) {
		in := r.inner()
		for i := 0; i < in.h && top+i < n; i++ {
			rs = append(rs, region{rect{in.x, in.y + i, in.w, 1}, kind, top + i})
		}
	}
	rows(l.conns, a.connList.top, len(a.conns), regConnRow)
	in, top := l.tree.inner(), a.treeList.top
	trs := a.treeRows()
	for i := 0; i < in.h && top+i < len(trs); i++ {
		kind, idx := regTreeRow, trs[top+i].item
		if trs[top+i].col >= 0 {
			kind, idx = regTreeCol, top+i
		}
		rs = append(rs, region{rect{in.x, in.y + i, in.w, 1}, kind, idx})
	}
	_, grid := a.resRects()
	rs = append(rs, region{grid, regResGrid, 0}, region{l.edit.inner(), regEditor, 0})
	for i, r := range []rect{l.conns, l.tree, l.edit, l.res} {
		rs = append(rs, region{r, regPane, i})
	}
	return rs
}

func (a App) hit(x, y int) (region, bool) {
	for _, r := range a.regions() {
		if r.r.has(x, y) {
			return r, true
		}
	}
	return region{}, false
}

// at 把結果區內框座標換成（資料列、欄、是否表頭）；落在沒有資料的地方回傳 ok=false。
func (v *resultView) at(x, y int) (row, col int, head, ok bool) {
	if !v.isTable() || x < 0 || y < 0 {
		return
	}
	if y > 0 {
		row = v.top + y - 1
		if row >= len(v.rows) {
			return 0, 0, false, false
		}
	}
	for c, used := v.leftCol, 0; c < len(v.cols); c++ {
		used += v.colW(c) + 1
		if x < used {
			return row, c, y == 0, true
		}
	}
	return 0, 0, false, false
}
