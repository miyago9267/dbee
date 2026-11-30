---
id: spec-dbee-v0.1
title: dbee v0.1
status: draft
created: 2026-11-30
updated: 2026-11-30
author: Miyago
tags: [go, bubbletea, tui, database]
priority: medium
---

# dbee v0.1

## Background

終端機資料庫客戶端，取代 Sequel Ace 的日常用法。v0.1 只支援 MySQL 與 PostgreSQL，重點是「打 SQL 要順手」。成功標準：Miyago 拿 shop-testing 實測，日常查詢不需要再開 Sequel Ace。

## Requirements (EARS)

### 設定與狀態

- **R1**: When 啟動且 `~/.config/dbee/connections.json` 不存在而 `~/.local/state/nvim/dbee/persistence.json` 存在, the system shall 匯入其中連線：type 不是 mysql 或 postgres 的跳過，name 含 prod 的設 prod=true，匯入後檔案權限為 600。
- **R2**: When 載入連線檔且權限比 600 寬, the system shall 回報 warning。
- **R3**: The system shall 將歷史寫入 `~/.local/state/dbee/history.jsonl`，權限 600。
- **R4**: When 離開, the system shall 把編輯區內容存到 `~/.local/state/dbee/buffer.sql`；When 啟動, the system shall 還原。
- **R5**: The system shall 不在畫面、log 或錯誤訊息出現 url 或密碼；driver 錯誤顯示前先把 url 與密碼換成 `***`。

### 版面與操作

- **R6**: The system shall 顯示左欄（上：連線清單，下：資料庫與資料表樹）、右上編輯區、右下結果區、最底一行狀態列。
- **R7**: 正式庫 shall 在連線清單以紅字加「正式」標籤。
- **R8**: When 滑鼠點擊某窗格, the system shall 聚焦該窗格；When 滾輪, the system shall 捲動該窗格。
- **R9**: When 按 Alt+1/2/3, the system shall 分別聚焦左欄、編輯區、結果區。
- **R10**: While 焦點在左欄或結果區, when 按 Tab 或 Shift+Tab, the system shall 切換窗格。

### 執行

- **R11**: When 按 Ctrl+R 或 F5（終端機支援時含 Ctrl+Enter）, the system shall 執行游標所在語句；有選取時執行選取範圍，多語句依序執行，結果區顯示最後一個結果，狀態列顯示共跑幾句。
- **R12**: The system shall 每次抓 1001 筆；When 超過 1000 筆, the system shall 只顯示前 1000 筆並在狀態列顯示「只顯示前 1000 筆」。
- **R13**: When 按 Esc, if 有補全視窗, then the system shall 關閉補全視窗；otherwise if 有查詢在跑, then the system shall 取消查詢。
- **R14**: While 使用中連線 prod=true, when 要執行的語句 IsReadOnly 為 false, the system shall 先跳出確認視窗，預設為「否」。
- **R15**: IsReadOnly shall 只把 SELECT、SHOW、DESCRIBE/DESC、EXPLAIN（不含 EXPLAIN ANALYZE）、以 WITH 開頭且最後是 SELECT 的語句視為唯讀；無法判斷者一律視為寫入。
- **R16**: Split 與 StatementAt shall 正確處理單引號、雙引號、反引號、`--` 與 `/* */` 註解，以及 PostgreSQL 的 `$$` / `$tag$`。

### 編輯區（VSCode 風格，不分模式）

- **R17**: 編輯區 shall 支援方向鍵、Home、End、Ctrl+←/→（跳一字）、Ctrl+Home/End、PgUp/PgDn；加 Shift 為選取。
- **R18**: 編輯區 shall 支援 Ctrl+A 全選、Ctrl+C（無選取複製整行）、Ctrl+X、Ctrl+V 與 bracketed paste。
- **R19**: 編輯區 shall 支援 Ctrl+Z 復原、Ctrl+Y 或 Ctrl+Shift+Z 重做。
- **R20**: When 按 Ctrl+/, the system shall 切換 `-- ` 註解。
- **R21**: When 按 Tab, the system shall 縮排兩格；Shift+Tab 反縮排；Enter shall 保留目前縮排。
- **R22**: 編輯區 shall 以 chroma 做 SQL 語法上色。

### 補全

- **R23**: 補全候選 shall 包含關鍵字、目前資料庫的表名與欄位名；目前語句引用到的表，其欄位排最前；比對為前綴、不分大小寫。
- **R24**: When 按 Ctrl+Space 或輸入到第 2 個識別字字元, the system shall 顯示補全視窗；Tab 或 Enter 接受，Esc 關閉。

### 左欄

- **R25**: When 在連線上按 Enter, the system shall 連線並設為使用中，連上後非同步載入 schema。
- **R26**: When 在資料庫上按 Enter, the system shall 切換過去；When 在資料表上按 Enter, the system shall 執行 `SELECT * FROM <表> LIMIT 100` 且不改動編輯區。

### 結果區

- **R27**: 結果區 shall 支援方向鍵、PgUp/PgDn、Home/End 移動儲存格；欄寬自動、最寬 40 字元，超過截斷加 …；表頭固定。
- **R28**: NULL shall 以暗色字顯示「NULL」。
- **R29**: When 按 Enter, the system shall 開啟儲存格完整內容，是 JSON 時自動排版。
- **R30**: When 按 c / C / J, the system shall 分別複製儲存格 / 全部結果為 CSV / 全部結果為 JSON（OSC52）。
- **R31**: 寫入類語句 shall 顯示影響筆數；錯誤 shall 以紅字顯示在結果區。

### 歷史

- **R32**: When 按 Ctrl+P, the system shall 開啟可模糊搜尋的歷史選單；選取後把該查詢放回編輯區。

## Non-goals

- 不做 Mongo、Redis（v0.2）。
- 不做收藏常用查詢（v0.2）。
- 不做 SSH tunnel、多分頁 editor、表結構編輯介面。

## Alternatives Considered

### bubbles textarea

不能選取，也沒有 undo，不符合 R17–R19，改自寫編輯器。

### 每次查詢從 pool 取連線

USE、SET、交易的 session 狀態會遺失，改為每個連線固定一條 `*sql.Conn`。

## Rabbit Holes

1. 編輯器的 grapheme / 寬字元（中文）游標與選取，先以 rune 為單位，寬度用 uniseg 計算。
2. Split 的方言細節（MySQL 的 `#` 註解、Postgres 巢狀 `/* */`）先做規格列的範圍。
3. Ctrl+Enter 取決於終端機是否支援 keyboard enhancement，不可是唯一的執行鍵。

## Architecture

```
cmd/dbee            入口
internal/config     連線檔、權限 warning、nvim dbee 匯入
internal/db         Session（單一 *sql.Conn）、Open、Schema、結果型別
internal/sqlparse   Split / StatementAt / IsReadOnly（純邏輯）
internal/editor     Bubble Tea 編輯器元件（選取、undo、上色、補全）
internal/ui         App：版面、左欄、結果區、歷史、確認視窗、剪貼簿
```

依賴方向：ui -> editor、db、config；db -> config、sqlparse。editor 不依賴 db，補全透過 CompletionSource 注入。

套件版本：Go 1.27.4；charm.land/bubbletea/v2 v2.2.0、bubbles/v2 v2.2.2、lipgloss/v2 v2.1.1；go-sql-driver/mysql v1.11.0；jackc/pgx/v5 v5.13.0（stdlib）；alecthomas/chroma/v2 v2.27.0。測試用 dolthub/go-mysql-server 與 fergusstrange/embedded-postgres 於 P1 才引入。

## ADR

### ADR-1: Go + Bubble Tea v2

- 決策：Go + Bubble Tea v2，編成單一 binary，Mac 與 Linux 皆可用。
- 原因：v2 支援 keyboard enhancement（Ctrl+Enter）、tea.SetClipboard 與滑鼠。

### ADR-2: 自寫編輯器

- 決策：editor 自己寫。
- 原因：bubbles 的 textarea 不能選取，也沒有 undo。

### ADR-3: 每個連線固定一條 *sql.Conn

- 決策：Session 持有單一 `*sql.Conn`。查詢被取消、連線因此斷掉時自動重連，並在狀態列提示 session 狀態已重置。
- 原因：USE、SET、交易等 session 狀態要能保留。

### ADR-4: 剪貼簿用 OSC52

- 決策：使用 tea.SetClipboard（OSC52）。
- 原因：tmux 與 SSH 內也能用。

### ADR-5: 連線與錯誤遮蔽

- 決策：url 與密碼不進畫面、log、錯誤訊息；db 層在回傳錯誤前遮蔽成 `***`。
- 原因：連線檔與匯入來源含明文密碼。

### 設定檔與狀態檔

- 連線檔 `~/.config/dbee/connections.json`：JSON 陣列，欄位 id、name、type（mysql/postgres）、url、prod。
- 歷史 `~/.local/state/dbee/history.jsonl`（600）；編輯區 `~/.local/state/dbee/buffer.sql`。

## Phase 計畫

### Phase 0: 骨架

- 工具鏈、repo、規格、可編譯的套件骨架與介面。

### Phase 1: config、db、sqlparse

- 純邏輯 TDD；整合測試用 go-mysql-server 與 embedded-postgres 在本機起測試庫，不碰公司的庫，不用 docker。

### Phase 2: editor

- 元件、上色、補全視窗；以送 key msg 的方式測。與 P1 平行。

### Phase 3: ui 整合

- 版面、左欄、結果區、歷史、正式庫確認、剪貼簿、buffer 還原、安裝；完成後由 verifier 驗收，最後 Miyago 拿 shop-testing 實測。

## Risks

| 風險 | 影響 | 緩解 |
|------|------|------|
| embedded-postgres 需下載二進位 | 整合測試在離線環境失敗 | 整合測試用 build tag 或環境變數可略過 |
| 終端機不支援 Ctrl+Enter | 少一個執行快捷鍵 | Ctrl+R 與 F5 為主 |
| 取消查詢導致連線斷掉 | session 狀態遺失 | 自動重連並提示 |
| 密碼外洩到錯誤訊息 | 憑證曝光 | db 層統一遮蔽並有測試 |
