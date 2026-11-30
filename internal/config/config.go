// Package config 負責連線檔的讀取、權限檢查與從舊版 nvim dbee 匯入。
package config

import "errors"

// Connection 是一筆資料庫連線設定。URL 含密碼，不可出現在畫面、log 或錯誤訊息。
type Connection struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"` // mysql 或 postgres
	URL  string `json:"url"`
	Prod bool   `json:"prod"` // 正式庫，非唯讀語句需確認
}

// DefaultPath 回傳預設連線檔路徑 ~/.config/dbee/connections.json。
func DefaultPath() string {
	return ""
}

// Load 讀取連線檔。第二個回傳值是 warnings，例如檔案權限比 600 寬。
func Load(path string) ([]Connection, []string, error) {
	return nil, nil, errors.New("not implemented")
}

// ImportDbee 把 nvim dbee 的 persistence.json（src）匯入成 dst 連線檔，回傳匯入筆數。
// type 不是 mysql 或 postgres 的跳過；name 含 prod 的設 prod=true；dst 權限為 600。
func ImportDbee(src, dst string) (int, error) {
	return 0, errors.New("not implemented")
}
