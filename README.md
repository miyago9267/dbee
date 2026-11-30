# dbee

終端機資料庫客戶端，目前支援 MySQL 與 PostgreSQL。編輯區是 VSCode 風格（不分模式），目標是取代日常的 Sequel Ace 用法。

## 安裝

需要 Go 1.27.4 以上。

```sh
make build     # 產生 bin/dbee
make install   # 複製到 ~/.local/bin/dbee
```

## 檔案位置

遵守 XDG：`XDG_CONFIG_HOME` 預設 `~/.config`，`XDG_STATE_HOME` 預設 `~/.local/state`。

| 檔案 | 說明 |
|------|------|
| `~/.config/dbee/connections.json` | 連線清單，權限 600 |
| `~/.local/state/dbee/history.jsonl` | 查詢歷史，權限 600 |
| `~/.local/state/dbee/buffer.sql` | 編輯區內容，離開時存、啟動時還原 |

`connections.json` 是 JSON 陣列：

```json
[
  {"id": "shop-test", "name": "shop-test", "type": "mysql", "url": "user:pass@tcp(127.0.0.1:3306)/shop", "prod": false},
  {"id": "shop-prod", "name": "shop-prod", "type": "postgres", "url": "postgres://user:pass@host:5432/shop?sslmode=require", "prod": true}
]
```

`prod: true` 的連線以紅字標「正式」，只要有一句不是唯讀（SELECT、SHOW、DESCRIBE、EXPLAIN、以 SELECT 結尾的 WITH），執行前會跳出確認視窗，預設為否，按 `y` 才執行。

第一次啟動時若連線檔不存在，會從 `~/.local/state/nvim/dbee/persistence.json`（nvim-dbee）匯入：只收 mysql 與 postgres，名稱含 prod 的設為正式庫，匯入筆數顯示在狀態列。連線檔權限比 600 寬時，狀態列會有提醒。

URL 與密碼不會出現在畫面、錯誤訊息或歷史裡。

## 快捷鍵

### 全域

| 按鍵 | 動作 |
|------|------|
| Alt+1 / Alt+2 / Alt+3 | 聚焦左欄（標題 1，再按一次在連線與資料庫間切換）/ 編輯區（標題 2）/ 結果區（標題 3） |
| Tab / Shift+Tab | 在左欄與結果區時切換窗格 |
| 滑鼠點擊 / 滾輪 | 聚焦窗格 / 捲動窗格 |
| Ctrl+R、F5、Ctrl+Enter | 執行：有選取跑選取範圍，否則跑游標所在語句 |
| Esc | 依序：關補全視窗、取消執行中的查詢、關閉浮窗 |
| Ctrl+P | 歷史選單（模糊搜尋，Enter 插入編輯區） |
| Ctrl+Q | 存檔並離開 |

Ctrl+Enter 需要終端機支援 keyboard enhancement，Ctrl+R 與 F5 隨時可用。

### 左欄

| 按鍵 | 動作 |
|------|------|
| Up / Down | 移動 |
| Enter（連線） | 連線並載入資料庫與資料表 |
| Enter（資料庫） | 切換資料庫 |
| Enter（資料表） | 執行 `SELECT * FROM <表> LIMIT 100`，不動編輯區 |

### 編輯區

| 按鍵 | 動作 |
|------|------|
| 方向鍵、Home、End、PgUp、PgDn、Ctrl+←/→、Ctrl+Home/End | 移動；加 Shift 選取 |
| Ctrl+A / Ctrl+C / Ctrl+X / Ctrl+V | 全選 / 複製 / 剪下 / 貼上（無選取時 Ctrl+C、Ctrl+X 作用於整行） |
| Ctrl+Z / Ctrl+Y（Ctrl+Shift+Z） | 復原 / 重做 |
| Ctrl+/ | 切換 `-- ` 註解 |
| Tab / Shift+Tab | 縮排 / 反縮排兩格，Enter 保留縮排 |
| Ctrl+Space | 叫出補全；輸入到第 2 個字元也會自動出現，Tab 或 Enter 接受 |

### 結果區

| 按鍵 | 動作 |
|------|------|
| 方向鍵、PgUp、PgDn、Home、End | 移動儲存格（Ctrl+Home/End 到首尾列） |
| Enter | 開啟儲存格完整內容（JSON 會排版），Esc 關閉 |
| c / C / J | 複製儲存格 / 全部結果 CSV / 全部結果 JSON（OSC52） |

欄寬最寬 40 字元，超過以 … 截斷；每次最多顯示 1000 筆。

## 開發

```sh
make test         # 全部測試（整合測試用 go-mysql-server 與 embedded-postgres）
make test-short   # 跳過整合測試
make testdb       # 在 127.0.0.1 起測試用 MySQL 與 PostgreSQL，stdout 印出可用的 connections.json
```

`make testdb` 預設 MySQL 33306、PostgreSQL 35432（可用 `-mysql-port`、`-pg-port` 改），Ctrl+C 結束。第一次會下載 PostgreSQL binary，快取在 `~/.cache/dbee-test`。規格在 `docs/specs/dbee-v0.1/`。
