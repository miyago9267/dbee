---
spec: dbee-v0.1
batch: 1
created: 2026-11-30
---

# Tests: dbee v0.1

> Spec: `docs/specs/dbee-v0.1/SPEC.md`

## 驗收條件 (EARS)

### R1

- **EARS**: When 啟動且 `~/.config/dbee/connections.json` 不存在而 `~/.local/state/nvim/dbee/persistence.json` 存在, the system shall 匯入其中連線：type 不是 mysql 或 postgres 的跳過，name 含 prod 的設 prod=true，匯入後檔案權限為 600。
- **驗證方式**: 純邏輯單元測試
- **狀態**: [x] 已驗證

### R2

- **EARS**: When 載入連線檔且權限比 600 寬, the system shall 回報 warning。
- **驗證方式**: 純邏輯單元測試
- **狀態**: [x] 已驗證

### R3

- **EARS**: the system shall 將歷史寫入 `~/.local/state/dbee/history.jsonl`，權限 600。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R4

- **EARS**: When 離開, the system shall 把編輯區內容存到 `~/.local/state/dbee/buffer.sql`；When 啟動, the system shall 還原。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R5

- **EARS**: the system shall 不在畫面、log 或錯誤訊息出現 url 或密碼；driver 錯誤顯示前先把 url 與密碼換成 `***`。
- **驗證方式**: 純邏輯單元測試
- **狀態**: [x] 已驗證

### R6

- **EARS**: the system shall 顯示左欄（上：連線清單，下：資料庫與資料表樹）、右上編輯區、右下結果區、最底一行狀態列。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R7

- **EARS**: 正式庫 shall 在連線清單以紅字加「正式」標籤。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R8

- **EARS**: When 滑鼠點擊某窗格, the system shall 聚焦該窗格；When 滾輪, the system shall 捲動該窗格。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R9

- **EARS**: When 按 Alt+1/2/3, the system shall 分別聚焦左欄、編輯區、結果區。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R10

- **EARS**: While 焦點在左欄或結果區, when 按 Tab 或 Shift+Tab, the system shall 切換窗格。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R11

- **EARS**: When 按 Ctrl+R 或 F5（終端機支援時含 Ctrl+Enter）, the system shall 執行游標所在語句；有選取時執行選取範圍，多語句依序執行，結果區顯示最後一個結果，狀態列顯示共跑幾句。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R12

- **EARS**: the system shall 每次抓 1001 筆；When 超過 1000 筆, the system shall 只顯示前 1000 筆並在狀態列顯示「只顯示前 1000 筆」。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R13

- **EARS**: When 按 Esc, if 有補全視窗, then the system shall 關閉補全視窗；otherwise if 有查詢在跑, then the system shall 取消查詢。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R14

- **EARS**: While 使用中連線 prod=true, when 要執行的語句 IsReadOnly 為 false, the system shall 先跳出確認視窗，預設為「否」。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R15

- **EARS**: IsReadOnly shall 只把 SELECT、SHOW、DESCRIBE/DESC、EXPLAIN（不含 EXPLAIN ANALYZE）、以 WITH 開頭且最後是 SELECT 的語句視為唯讀；無法判斷者一律視為寫入。
- **驗證方式**: 純邏輯單元測試
- **狀態**: [x] 已驗證

### R16

- **EARS**: Split 與 StatementAt shall 正確處理單引號、雙引號、反引號、`--` 與 `/* */` 註解，以及 PostgreSQL 的 `$$` / `$tag$`。
- **驗證方式**: 純邏輯單元測試
- **狀態**: [x] 已驗證

### R17

- **EARS**: 編輯區 shall 支援方向鍵、Home、End、Ctrl+←/→（跳一字）、Ctrl+Home/End、PgUp/PgDn；加 Shift 為選取。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R18

- **EARS**: 編輯區 shall 支援 Ctrl+A 全選、Ctrl+C（無選取複製整行）、Ctrl+X、Ctrl+V 與 bracketed paste。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R19

- **EARS**: 編輯區 shall 支援 Ctrl+Z 復原、Ctrl+Y 或 Ctrl+Shift+Z 重做。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R20

- **EARS**: When 按 Ctrl+/, the system shall 切換 `-- ` 註解。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R21

- **EARS**: When 按 Tab, the system shall 縮排兩格；Shift+Tab 反縮排；Enter shall 保留目前縮排。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R22

- **EARS**: 編輯區 shall 以 chroma 做 SQL 語法上色。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R23

- **EARS**: 補全候選 shall 包含關鍵字、目前資料庫的表名與欄位名；目前語句引用到的表，其欄位排最前；比對為前綴、不分大小寫。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R24

- **EARS**: When 按 Ctrl+Space 或輸入到第 2 個識別字字元, the system shall 顯示補全視窗；Tab 或 Enter 接受，Esc 關閉。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [~] 部分驗證（key msg 測試驗證；Ctrl+Space 在真實終端機送出的序列未驗證）

### R25

- **EARS**: When 在連線上按 Enter, the system shall 連線並設為使用中，連上後非同步載入 schema。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R26

- **EARS**: When 在資料庫上按 Enter, the system shall 切換過去；When 在資料表上按 Enter, the system shall 執行 `SELECT * FROM <表> LIMIT 100` 且不改動編輯區。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R27

- **EARS**: 結果區 shall 支援方向鍵、PgUp/PgDn、Home/End 移動儲存格；欄寬自動、最寬 40 字元，超過截斷加 …；表頭固定。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R28

- **EARS**: NULL shall 以暗色字顯示「NULL」。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R29

- **EARS**: When 按 Enter, the system shall 開啟儲存格完整內容，是 JSON 時自動排版。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R30

- **EARS**: When 按 c / C / J, the system shall 分別複製儲存格 / 全部結果為 CSV / 全部結果為 JSON（OSC52）。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [~] 部分驗證（單元測試與 tmux 實測驗證 CSV/JSON 內容；OSC52 實際寫入系統剪貼簿未在真實終端機驗證）

### R31

- **EARS**: 寫入類語句 shall 顯示影響筆數；錯誤 shall 以紅字顯示在結果區。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

### R32

- **EARS**: When 按 Ctrl+P, the system shall 開啟可模糊搜尋的歷史選單；選取後把該查詢放回編輯區。
- **驗證方式**: 整合測試或 Bubble Tea 送 key msg 測試
- **狀態**: [x] 已驗證

## 測試案例

### 正常路徑

| # | 測試 | 預期結果 | 狀態 |
|---|------|----------|------|
| 1 | go-mysql-server 上 Exec SELECT | Columns/Rows 正確，NULL 為 nil | [x] |
| 2 | embedded-postgres 上 Exec SELECT | 同上 | [x] |
| 3 | UseDatabase 後再 Exec | session 狀態保留 | [x] |
| 4 | editor 送 shift+方向鍵後 SelectedText | 回傳選取範圍 | [x] |

### 邊界案例

| # | 測試 | 預期結果 | 狀態 |
|---|------|----------|------|
| 1 | 結果剛好 1000 筆 / 1001 筆 | Truncated 為 false / true | [x] |
| 2 | Split 含引號、註解、$$ 內的分號 | 不在這些位置切開 | [x] |
| 3 | IsReadOnly("EXPLAIN ANALYZE ...") 與 WITH ... DELETE | false | [x] |
| 4 | 連線檔權限 644 | Load 回 warning，訊息短到 160 欄狀態列放得下 | [x] |

### 錯誤處理

| # | 測試 | 預期結果 | 狀態 |
|---|------|----------|------|
| 1 | 連線失敗的錯誤訊息 | 不含 url 與密碼，含 *** | [x] |
| 2 | 查詢被取消後 | MySQL 與 PostgreSQL 都不斷線、不重置；僅真的重連時才提示 session 已重置 | [x] |
| 3 | persistence.json 含不支援的 type | 該筆跳過，其餘匯入 | [x] |

## v0.1 日常使用體驗修正

| # | 測試 | 預期結果 | 狀態 |
|---|------|----------|------|
| 1 | StatementAt：游標在兩句之間的空白 | 比較前一句結尾行與下一句開頭行，離哪個近挑哪個，一樣近挑前一句；只有前一句時挑前一句（TestStatementAt） | [x] |
| 2 | Enter 換到空行後 Ctrl+R（tmux 實測） | 執行上一句 | [x] |
| 3 | PostgreSQL 在交易內 SELECT 超過 1000 筆後 ROLLBACK | 資料回復，SessionReset 為 false（TestIntegrationPostgresTruncateKeepsSession） | [x] |
| 4 | PostgreSQL 截斷後 SHOW 先前 SET 的值 | 值還在 | [x] |
| 5 | PostgreSQL Esc 取消（含交易內） | session 變數還在；交易內取消後回 ErrTxAborted，狀態列提示 ROLLBACK（TestIntegrationPostgresCancelKeepsSession） | [x] |
| 6 | PostgreSQL 帶 RETURNING 的語句超過 1000 筆 | 讀完、只留前 1000 筆、不重置 | [x] |
| 7 | Ctrl+P 選歷史（TestInsertHistoryPlacement） | 編輯區空的直接放；否則插在游標所在語句之後、前面空一行，游標移到新語句 | [x] |
| 8 | 窗格標題（TestPaneTitlesMatchAltKeys） | 左欄 1、編輯區 2、結果區 3，與 Alt+1/2/3 一致 | [x] |
| 9 | Ctrl+/（TestCommentToggleVSCodeStyle） | `-- ` 加在選取行最小縮排之後；認得縮排過的 `-- `；空白行略過 | [x] |

## 備註

- 整合測試用 go-mysql-server 與 embedded-postgres 在本機起測試庫，不碰公司的庫，不用 docker；P1 才引入這兩個依賴。
