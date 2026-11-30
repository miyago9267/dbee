// Package history 以 jsonl 檔記錄執行過的語句。
package history

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/miyago9267/dbee/internal/config"
)

// Entry 是一筆執行紀錄。Error 必須是已遮蔽 url 與密碼的訊息。
type Entry struct {
	Time       time.Time `json:"time"`
	ConnID     string    `json:"conn_id"`
	SQL        string    `json:"sql"`
	DurationMS int64     `json:"duration_ms"`
	Rows       int64     `json:"rows"`
	OK         bool      `json:"ok"`
	Error      string    `json:"error,omitempty"`
}

// DefaultPath 回傳預設歷史檔路徑 <StateDir>/history.jsonl。
func DefaultPath() string {
	return filepath.Join(config.StateDir(), "history.jsonl")
}

// Append 把 e 附加到 path，檔案權限 600、目錄 700。
func Append(path string, e Entry) error {
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Load 由新到舊回傳最多 limit 筆紀錄（limit <= 0 表示全部）。檔案不存在回傳空；壞掉的行會略過。
func Load(path string, limit int) ([]Entry, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Entry
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 16<<20)
	for sc.Scan() {
		var e Entry
		if json.Unmarshal(sc.Bytes(), &e) == nil {
			out = append(out, e)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	slices.Reverse(out)
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
