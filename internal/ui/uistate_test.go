package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func dragFrom(t *testing.T, a App, x0, y0, x1, y1 int) App {
	t.Helper()
	a, _ = press(a, x0, y0)
	a = send(t, a, tea.MouseMotionMsg{X: x1, Y: y1, Button: tea.MouseLeft})
	return send(t, a, tea.MouseReleaseMsg{X: x1, Y: y1, Button: tea.MouseLeft})
}

func TestLayoutDefaultsWithoutUIFile(t *testing.T) {
	a := sized(t, newApp(t), 100, 30)
	l := mustLayout(a)
	if l.conns.w != 26 || l.edit.h != 11 {
		t.Errorf("預設版面應與 v0.1 相同：lw=%d eh=%d", l.conns.w, l.edit.h)
	}
}

func TestDragVerticalDivider(t *testing.T) {
	a := sized(t, newApp(t), 100, 30)
	l := mustLayout(a)
	a, _ = press(a, l.conns.w-1, 5)
	if a.drag != dragResizeV {
		t.Fatal("在垂直分隔線按下應進入 dragResizeV")
	}
	a = send(t, a, tea.MouseMotionMsg{X: l.conns.w - 1, Y: 5, Button: tea.MouseLeft})
	if mustLayout(a).conns.w != l.conns.w {
		t.Error("第一個 motion 不該讓分隔線跳動")
	}
	a = send(t, a, tea.MouseMotionMsg{X: 40, Y: 5, Button: tea.MouseLeft})
	if got := mustLayout(a).conns.w; got != 41 {
		t.Errorf("指標在分隔線左格 x=40，左欄寬應為 41，得 %d", got)
	}
	a = send(t, a, tea.MouseReleaseMsg{X: 40, Y: 5, Button: tea.MouseLeft})
	if a.drag != dragIdle {
		t.Error("放開後應回到 idle")
	}
	for x, want := range map[int]int{3: 20, 99: 70} {
		b := dragFrom(t, a, mustLayout(a).conns.w-1, 5, x, 5)
		if got := mustLayout(b).conns.w; got != want {
			t.Errorf("拖到 x=%d：左欄寬 %d，預期 %d", x, got, want)
		}
	}
}

func TestDragHorizontalDivider(t *testing.T) {
	a := sized(t, newApp(t), 100, 30)
	l := mustLayout(a)
	y := l.edit.y + l.edit.h - 1
	top := dragFrom(t, a, 60, y, 60, 0)
	if lt := mustLayout(top); lt.edit.h != 5 || lt.res.h != 28-5 {
		t.Errorf("拖到最上：edit=%d res=%d", lt.edit.h, lt.res.h)
	}
	bot := dragFrom(t, a, 60, y, 60, 29)
	if lb := mustLayout(bot); lb.res.h != 5 || lb.edit.h != 28-5 {
		t.Errorf("拖到最下：edit=%d res=%d", lb.edit.h, lb.res.h)
	}
	mid := dragFrom(t, a, 60, y, 60, y+3)
	if got := mustLayout(mid).edit.h; got != l.edit.h+3 {
		t.Errorf("往下 3 格：edit.h=%d，預期 %d", got, l.edit.h+3)
	}
}

func TestReleaseSavesUIJSONAndRestarts(t *testing.T) {
	a := sized(t, newApp(t), 100, 30)
	l := mustLayout(a)
	a = dragFrom(t, a, l.conns.w-1, 5, 40, 5)
	want := mustLayout(a)
	b, err := os.ReadFile(a.uiPath)
	if err != nil {
		t.Fatalf("放開後應寫入 ui.json：%v", err)
	}
	var got map[string]any
	if json.Unmarshal(b, &got) != nil || got["version"] != float64(1) || got["left_ratio"] == nil {
		t.Errorf("ui.json 內容不對：%s", b)
	}
	if st, _ := os.Stat(a.uiPath); st.Mode().Perm() != 0o600 {
		t.Errorf("檔案權限 %v", st.Mode().Perm())
	}
	if st, _ := os.Stat(filepath.Dir(a.uiPath)); st.Mode().Perm() != 0o700 {
		t.Errorf("目錄權限 %v", st.Mode().Perm())
	}
	n := New()
	n = send(t, n, tea.WindowSizeMsg{Width: 100, Height: 30})
	if mustLayout(n) != want {
		t.Errorf("重啟後版面 %+v，預期 %+v", mustLayout(n), want)
	}
}

func TestNoMotionNoSave(t *testing.T) {
	a := sized(t, newApp(t), 100, 30)
	l := mustLayout(a)
	a = dragFrom(t, a, l.conns.w-1, 5, l.conns.w-1, 5)
	if _, err := os.Stat(a.uiPath); err == nil {
		t.Error("沒有變動不該寫檔")
	}
}

func TestSmallWindowClampsWithoutRewriting(t *testing.T) {
	a := sized(t, newApp(t), 160, 45)
	l := mustLayout(a)
	a = dragFrom(t, a, l.conns.w-1, 5, 60, 5)
	before, _ := os.ReadFile(a.uiPath)
	full := mustLayout(a)
	a = sized(t, a, 60, 45)
	if lw := mustLayout(a).conns.w; lw > 30 || lw < 20 {
		t.Errorf("縮小後左欄寬 %d 應 clamp 在 [20,30]", lw)
	}
	after, _ := os.ReadFile(a.uiPath)
	if string(before) != string(after) {
		t.Error("視窗縮小不該覆寫 ui.json")
	}
	a = sized(t, a, 160, 45)
	if mustLayout(a) != full {
		t.Error("放大後應回到原比例")
	}
}

func TestLoadUIIgnoresBadValues(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"bad json":   `{`,
		"empty":      ``,
		"version 2":  `{"version":2,"left_ratio":0.5}`,
		"too big":    `{"version":1,"left_ratio":1.5,"edit_ratio":-1}`,
		"huge":       `{"version":1,"left_ratio":1e999}`,
		"wrong type": `{"version":1,"left_ratio":"x"}`,
	} {
		p := filepath.Join(dir, "x.json")
		os.WriteFile(p, []byte(body), 0o600)
		if l, e := loadUI(p); l != 0 || e != 0 {
			t.Errorf("%s 應忽略：%v %v", name, l, e)
		}
	}
	os.WriteFile(filepath.Join(dir, "ok.json"), []byte(`{"version":1,"left_ratio":0.3,"edit_ratio":2}`), 0o600)
	if l, e := loadUI(filepath.Join(dir, "ok.json")); l != 0.3 || e != 0 {
		t.Errorf("只該忽略壞的那個值：%v %v", l, e)
	}
	if l, e := loadUI(dir); l != 0 || e != 0 {
		t.Error("目錄應忽略")
	}
	os.WriteFile(filepath.Join(dir, "none.json"), []byte(`{"version":1,"left_ratio":0.3}`), 0o000)
	if l, e := loadUI(filepath.Join(dir, "none.json")); (l != 0 && os.Geteuid() != 0) || e != 0 {
		t.Error("權限 0000 應忽略")
	}
}

func TestSaveFailureShowsStatus(t *testing.T) {
	a := sized(t, newApp(t), 100, 30)
	blocker := filepath.Join(t.TempDir(), "file")
	os.WriteFile(blocker, nil, 0o600)
	a.uiPath = filepath.Join(blocker, "ui.json")
	l := mustLayout(a)
	a = dragFrom(t, a, l.conns.w-1, 5, 40, 5)
	if !a.statusErr {
		t.Errorf("儲存失敗應顯示錯誤：%q", a.status)
	}
}

func TestResizeDuringDragResetsState(t *testing.T) {
	a := sized(t, newApp(t), 100, 30)
	l := mustLayout(a)
	a, _ = press(a, l.conns.w-1, 5)
	a = send(t, a, tea.MouseMotionMsg{X: 40, Y: 5, Button: tea.MouseLeft})
	a = sized(t, a, 60, 20)
	if a.drag != dragIdle {
		t.Error("拖曳中視窗改變應回到 idle")
	}
	if lw := mustLayout(a).conns.w; lw < 20 || lw > 30 {
		t.Errorf("lw=%d", lw)
	}
}
