// Package config 負責連線檔的讀取、權限檢查與從舊版 nvim dbee 匯入。
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Connection 是一筆資料庫連線設定。URL 含密碼，不可出現在畫面、log 或錯誤訊息。
type Connection struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"` // mysql 或 postgres
	URL  string `json:"url"`
	Prod bool   `json:"prod"` // 正式庫，非唯讀語句需確認
}

func xdgDir(env, fallback string) string {
	if d := os.Getenv(env); d != "" {
		return filepath.Join(d, "dbee")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, fallback, "dbee")
}

// DefaultPath 回傳預設連線檔路徑，遵守 XDG_CONFIG_HOME，預設 ~/.config/dbee/connections.json。
func DefaultPath() string {
	return filepath.Join(xdgDir("XDG_CONFIG_HOME", ".config"), "connections.json")
}

// StateDir 回傳狀態目錄，遵守 XDG_STATE_HOME，預設 ~/.local/state/dbee。
func StateDir() string {
	return xdgDir("XDG_STATE_HOME", filepath.Join(".local", "state"))
}

// Load 讀取連線檔。第二個回傳值是 warnings：檔案權限比 600 寬或所在目錄權限比 700 寬。
func Load(path string) ([]Connection, []string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var conns []Connection
	if err := json.Unmarshal(data, &conns); err != nil {
		return nil, nil, fmt.Errorf("解析 %s 失敗: %w", path, err)
	}
	var warnings []string
	if fi, err := os.Stat(path); err == nil && fi.Mode().Perm()&^0o600 != 0 {
		warnings = append(warnings, fmt.Sprintf("%s 權限 %04o，請 chmod 600", filepath.Base(path), fi.Mode().Perm()))
	}
	dir := filepath.Dir(path)
	if fi, err := os.Stat(dir); err == nil && fi.Mode().Perm()&^0o700 != 0 {
		warnings = append(warnings, fmt.Sprintf("設定目錄權限 %04o，請 chmod 700", fi.Mode().Perm()))
	}
	return conns, warnings, nil
}

func normalizeType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "mysql":
		return "mysql"
	case "postgres", "postgresql", "pg":
		return "postgres"
	}
	return ""
}

// ImportDbee 把 nvim dbee 的 persistence.json（src）匯入成 dst 連線檔，回傳匯入筆數。
// type 正規化為 mysql 或 postgres，其他跳過；name 含 prod（不分大小寫）的設 prod=true。
// dst 以暫存檔加 rename 原子寫入，目錄 700、檔案 600。
func ImportDbee(src, dst string) (int, error) {
	data, err := os.ReadFile(src)
	if err != nil {
		return 0, err
	}
	var in []Connection
	if err := json.Unmarshal(data, &in); err != nil {
		return 0, fmt.Errorf("解析 %s 失敗: %w", src, err)
	}
	out := make([]Connection, 0, len(in))
	for _, c := range in {
		if c.Type = normalizeType(c.Type); c.Type == "" {
			continue
		}
		c.Prod = strings.Contains(strings.ToLower(c.Name), "prod")
		out = append(out, c)
	}
	if err := writeJSON(dst, out); err != nil {
		return 0, err
	}
	return len(out), nil
}

func writeJSON(dst string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".connections-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dst)
}
