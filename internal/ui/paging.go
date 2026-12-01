package ui

// pageGate 在主鍵未知或有查詢執行中時顯示原因並回傳 false。
func (a *App) pageGate() bool {
	switch {
	case !a.tv.pkKnown:
		a.setStatus("結構載入中", true)
	case a.running:
		a.setStatus("查詢執行中，Esc 可取消", true)
	default:
		return true
	}
	return false
}
