# dbee

終端機資料庫客戶端，目前支援 MySQL 與 PostgreSQL。編輯區是 VSCode 風格（不分模式），目標是取代日常的 Sequel Ace 用法。

## 安裝

需要 Go 1.27.4 以上。

```sh
go install github.com/miyago9267/dbee/cmd/dbee@latest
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
| 滑鼠 | 見下方「滑鼠操作」 |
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
| Enter（資料庫） | 非使用中的資料庫：切換並展開；使用中的資料庫：收合或展開它底下的資料表（收合狀態只放記憶體） |
| Enter（資料表） | 在結果區開「內容」頁（第 1 頁），不動編輯區；切到「結構」頁見下方 |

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
| s / d | 從左欄開表時，上框有 `[ 內容 d ] [ 結構 s ]` 分頁：s 切到結構、d 切到內容；沒有分頁列時不動作 |
| `/` | 聚焦 WHERE 輸入列（內容頁） |
| `[`、`]` | 上一頁、下一頁（內容頁） |

內容頁每頁 1000 筆，上框顯示 `◀ 第 N/總頁 ▶`，總頁數還沒算好時顯示 `?`。有主鍵時依主鍵排序；沒有主鍵時，狀態列會提示翻頁順序可能不穩定。開表、翻頁、篩選這些自動查詢不寫進歷史。

WHERE 輸入列在按 `/` 或點輸入列後使用：輸入條件按 Enter 套用並回第 1 頁，清空後按 Enter 取消篩選；Tab、Shift+Tab 補全本表欄名；Esc 在查詢執行中先取消查詢，否則離開輸入列並還原成已套用的條件。篩選條件會送到資料庫，篩的是整張表。整句送出前會先做唯讀檢查，含 `;` 疊句、`/*` 區塊註解、`FOR UPDATE`、`INTO OUTFILE`、資料修改的 CTE 都會被拒；條件裡的副作用函式（例如 `nextval`）不會擋。自由查詢的結果不適用上面這些，點欄名仍是只排目前結果的本地排序。

結構頁分三段：欄位（名稱、型別、NULL、鍵、預設、Extra、註解）、索引、外鍵，空的段顯示「（無）」。方向鍵、PgUp/PgDn 移動，c 複製儲存格，C / J 把游標所在那一段複製成 CSV / JSON，Enter 開儲存格完整內容；表頭不排序。結構頁第一次切到才抓結構（唯讀、10 秒逾時、不進歷史、不經確認視窗）；同一次開表內切回來用快取，重新開表才重抓。在編輯區執行或從歷史執行等其他結果出現時，分頁列消失。

欄寬最寬 40 字元，超過以 … 截斷。

## 滑鼠操作

滑鼠一律啟用，沒有開關；鍵盤操作完全不變。最上面一行是工具列：`[ 執行 ] [ 取消 ] [ 歷史 ] [ 連線 ]`（寬度 59 欄以上會顯示快捷鍵與目前連線名稱）。取消只在查詢執行時可用；終端機有送 motion 時，滑鼠停在按鈕上會反白。

| 位置 | 操作 | 動作 |
|------|------|------|
| 工具列 | 單擊 執行 / 取消 / 歷史 / 連線 | 等同 Ctrl+R / Esc / Ctrl+P / 開連線選擇視窗 |
| 連線列 | 單擊 | 連線並設為使用中；點使用中的連線只移動游標，不重連 |
| 資料庫列 | 單擊 | 非使用中：切換資料庫；使用中：收合或展開底下的資料表（符號 `+` 收合、`-` 展開） |
| 資料表列 | 單擊 / 雙擊 | 展開或收合欄位 / 開內容頁（不動編輯區） |
| 結果區上框的分頁標籤 | 單擊 | 切到內容或結構頁並聚焦結果區；寬度不夠時拿掉按鍵提示 |
| 內容頁上框 ◀ / ▶ | 單擊 | 上一頁 / 下一頁 |
| 內容頁上框 ✗ | 單擊 | 清除篩選 |
| 輸入列 | 單擊 | 聚焦 WHERE 輸入列 |
| 欄名（內容頁） | 單擊 | 資料庫端排序，依序是升冪、降冪、回到主鍵順序，並回第 1 頁 |
| 左欄 | 滾輪 | 捲動，不動游標 |
| 儲存格 | 單擊 / 雙擊 | 選取 / 開內容視窗 |
| 表頭 | 單擊 | 升冪、降冪、原順序循環排序（只排已抓到的列；複製全部也依畫面順序）；結構頁的表頭不排序 |
| 結果區 | 滾輪 / Shift+滾輪或左右滾輪 | 垂直捲動（每刻度 3 列）/ 水平捲動（每刻度 1 欄） |
| 編輯區 | 單擊 / 拖曳 / 雙擊 / 三擊 | 定位 / 選取 / 選字 / 選行 |
| 分隔線 | 拖曳左欄與右側、編輯區與結果區之間 | 調整尺寸，放開時存進 `ui.json` |
| 儲存格、資料表、連線、編輯區、表頭 | 右鍵 | 選單（複製、開啟內容、看結構、插入 SELECT 範本、剪下／貼上、執行選取範圍等）；↑↓ Enter Esc 可用，點外面關閉 |
| 內容頁儲存格 | 右鍵 | 「篩選等於此值」；已有條件時多一項「清除篩選」 |
| 彈出視窗 | 單擊 / 滾輪 / 點視窗外 | 確認視窗的 `[ 是 (y) ]`、`[ 否 ]`；補全、歷史、連線選擇可單擊；點外面關閉 |

按住 Shift 拖曳可以用終端機原生的選字（dbee 不介入），選到的文字由終端機複製。

版面比例存在 `$XDG_STATE_HOME/dbee/ui.json`（預設 `~/.local/state/dbee/ui.json`，權限 0600）；沒拖過時用預設版面。複製走 OSC52，只寫入、不讀取系統剪貼簿。正式庫連線的寫入語句不論從鍵盤、工具列或選單執行，都先過確認視窗；連點同一格會被忽略，避免誤按「是」。

## 開發

```sh
make test         # 全部測試（整合測試用 go-mysql-server 與 embedded-postgres）
make test-short   # 跳過整合測試
make testdb       # 在 127.0.0.1 起測試用 MySQL 與 PostgreSQL，stdout 印出可用的 connections.json
```

`make testdb` 預設 MySQL 33306、PostgreSQL 35432（可用 `-mysql-port`、`-pg-port` 改），Ctrl+C 結束。第一次會下載 PostgreSQL binary，快取在 `~/.cache/dbee-test`。規格在 `docs/specs/dbee-v0.1/`、`docs/specs/dbee-mouse/`。

## 授權

MIT，見 LICENSE
