package config

import (
	"encoding/json"
	"github.com/charmbracelet/x/ansi"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPaths(t *testing.T) {
	home := t.TempDir()
	tests := []struct {
		name, xdgConfig, xdgState, wantPath, wantState string
	}{
		{"defaults", "", "", filepath.Join(home, ".config/dbee/connections.json"), filepath.Join(home, ".local/state/dbee")},
		{"xdg", "/x/cfg", "/x/state", "/x/cfg/dbee/connections.json", "/x/state/dbee"},
		{"only config", "/x/cfg", "", "/x/cfg/dbee/connections.json", filepath.Join(home, ".local/state/dbee")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", tt.xdgConfig)
			t.Setenv("XDG_STATE_HOME", tt.xdgState)
			if got := DefaultPath(); got != tt.wantPath {
				t.Errorf("DefaultPath = %q, want %q", got, tt.wantPath)
			}
			if got := StateDir(); got != tt.wantState {
				t.Errorf("StateDir = %q, want %q", got, tt.wantState)
			}
		})
	}
}

func writeFile(t *testing.T, dir, name, content string, mode os.FileMode) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoad(t *testing.T) {
	const body = `[{"id":"a","name":"x","type":"mysql","url":"u:SECRET@tcp(h)/d","prod":true}]`
	tests := []struct {
		name     string
		fileMode os.FileMode
		dirMode  os.FileMode
		wantWarn int
	}{
		{"strict", 0o600, 0o700, 0},
		{"read-only file ok", 0o400, 0o700, 0},
		{"file 644", 0o644, 0o700, 1},
		{"file 640", 0o640, 0o700, 1},
		{"dir 755", 0o600, 0o755, 1},
		{"both wide", 0o666, 0o777, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "dbee")
			p := writeFile(t, dir, "connections.json", body, tt.fileMode)
			if err := os.Chmod(dir, tt.dirMode); err != nil {
				t.Fatal(err)
			}
			conns, warns, err := Load(p)
			if err != nil {
				t.Fatal(err)
			}
			if len(conns) != 1 || conns[0].ID != "a" || !conns[0].Prod || conns[0].URL != "u:SECRET@tcp(h)/d" {
				t.Errorf("conns = %+v", conns)
			}
			if len(warns) != tt.wantWarn {
				t.Errorf("warnings = %q, want %d", warns, tt.wantWarn)
			}
			// 160 欄的狀態列要放得下兩則一起出現的 warning
			if w := ansi.StringWidth(strings.Join(warns, "；")); w > 80 {
				t.Errorf("warnings too long (%d cols): %q", w, warns)
			}
			for _, w := range warns {
				if strings.Contains(w, "SECRET") {
					t.Errorf("warning leaks secret: %q", w)
				}
			}
		})
	}
}

func TestLoadErrors(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := Load(filepath.Join(dir, "none.json")); !os.IsNotExist(err) {
		t.Errorf("missing file err = %v, want not-exist", err)
	}
	p := writeFile(t, dir, "bad.json", `{"url":"u:SECRET@h"`, 0o600)
	_, _, err := Load(p)
	if err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Errorf("bad json err = %v", err)
	}
}

func TestImportDbee(t *testing.T) {
	const src = `[
	 {"id":"1","name":"shop-testing","type":"mysql","url":"u:SECRET1@tcp(h)/d"},
	 {"id":"2","name":"SHOP-PROD","type":"postgresql","url":"postgres://u:SECRET2@h/d"},
	 {"id":"3","name":"pg","type":"PG","url":"postgres://h/d"},
	 {"id":"4","name":"mongo","type":"mongo","url":"mongodb://h"},
	 {"id":"5","name":"redis","type":"redis","url":"redis://h"},
	 {"id":"6","name":"Production-pg","type":"postgres","url":"postgres://h/d","prod":false},
	 {"id":"7","name":"x","type":"","url":""}
	]`
	root := t.TempDir()
	srcPath := writeFile(t, root, "persistence.json", src, 0o644)
	dst := filepath.Join(root, "new", "dbee", "connections.json")
	n, err := ImportDbee(srcPath, dst)
	if err != nil {
		t.Fatal(err)
	}
	if n != 4 {
		t.Errorf("imported %d, want 4", n)
	}
	var got []Connection
	data, _ := os.ReadFile(dst)
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	want := []struct {
		id, typ string
		prod    bool
	}{{"1", "mysql", false}, {"2", "postgres", true}, {"3", "postgres", false}, {"6", "postgres", true}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i, w := range want {
		if got[i].ID != w.id || got[i].Type != w.typ || got[i].Prod != w.prod {
			t.Errorf("conn %d = %+v, want %+v", i, got[i], w)
		}
	}
	if fi, _ := os.Stat(dst); fi.Mode().Perm() != 0o600 {
		t.Errorf("file mode = %o", fi.Mode().Perm())
	}
	if fi, _ := os.Stat(filepath.Dir(dst)); fi.Mode().Perm() != 0o700 {
		t.Errorf("dir mode = %o", fi.Mode().Perm())
	}
	if m, _ := filepath.Glob(filepath.Join(filepath.Dir(dst), "*.tmp")); len(m) != 0 {
		t.Errorf("temp files left: %v", m)
	}
	// 匯入的檔案可被 Load 讀回且沒有 warning
	if _, warns, err := Load(dst); err != nil || len(warns) != 0 {
		t.Errorf("Load after import: warns=%v err=%v", warns, err)
	}
}

func TestImportDbeeOverwritesAtomicallyAndTightensMode(t *testing.T) {
	root := t.TempDir()
	srcPath := writeFile(t, root, "p.json", `[{"id":"1","name":"a","type":"mysql","url":"x"}]`, 0o600)
	dst := writeFile(t, filepath.Join(root, "d"), "connections.json", "old", 0o666)
	if _, err := ImportDbee(srcPath, dst); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(dst); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %o", fi.Mode().Perm())
	}
}

func TestImportDbeeErrors(t *testing.T) {
	root := t.TempDir()
	dst := filepath.Join(root, "c.json")
	if _, err := ImportDbee(filepath.Join(root, "none"), dst); err == nil {
		t.Error("missing src should fail")
	}
	bad := writeFile(t, root, "bad.json", `[{"url":"u:SECRET@h"`, 0o600)
	_, err := ImportDbee(bad, dst)
	if err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Errorf("err = %v", err)
	}
	if _, statErr := os.Stat(dst); statErr == nil {
		t.Error("dst must not be created on failure")
	}
	empty := writeFile(t, root, "empty.json", `[]`, 0o600)
	n, err := ImportDbee(empty, dst)
	if err != nil || n != 0 {
		t.Errorf("empty: n=%d err=%v", n, err)
	}
}
