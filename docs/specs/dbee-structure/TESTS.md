---
spec: dbee-structure
batch: 1
revision: 1
created: 2026-12-01
---

# Tests: dbee 表結構分頁與資料庫收合

> Spec: `docs/specs/dbee-structure/SPEC.md`

## 驗證方式

- **(a)** Go 單元測試：對 `App.Update` 送 `tea.KeyPressMsg`、`tea.Mouse*Msg`，沿用 `ui_test.go` 的 `newApp`、`send`、`settle` 與 `mouse_test.go` 的 `press`、`withClock`。
- **(i)** 整合測試：`internal/db/integration_test.go`，MySQL 用 go-mysql-server，PostgreSQL 用 embedded-postgres（`make test`）。
- **(b)** tmux 實測：連 `make testdb` 起的測試庫，`XDG_CONFIG_HOME`、`XDG_STATE_HOME` 指到暫存目錄，用 `capture-pane -p` 斷言畫面。
- 狀態欄 `[ ]` 完成後改 `[x]`。

## 驗收

| R | 方式 | EARS 驗收 | 狀態 |
|---|------|-----------|------|
| R1 | (a)+(b) | When 開表後, the View shall 在結果框上框含 `[ 內容 d ]` 與 `[ 結構 s ]`，目前頁帶反白樣式 | [x] |
| R2 | (a) | When 編輯區執行、歷史執行、`previewID` 不符的結果、連線或切庫成功後, `a.tv` shall 為 nil 且上框回到 `3 結果` | [x] |
| R3 | (a) | When 結果區寬度小於含提示的標籤寬度, the View shall 顯示不含按鍵的標籤且目前頁仍反白 | [x] |
| R4 | (a)+(b) | 〔已被 `dbee-content-filter` R1 取代：Enter、雙擊進內容頁〕 When Enter 或雙擊資料表, `a.tv.page` shall 是結構、`a.running` shall 為 false、編輯區不變、雙擊第二下 `expanded` 不變 | [x] |
| R5 | (a) | 〔已被 `dbee-content-filter` R2 取代：改名「開啟內容」〕 When 選單選「預覽前 100 筆」, `a.tv.page` shall 是內容且 `previewTable` 被呼叫一次 | [x] |
| R6 | (a) | When 資料表選單開啟, shall 含「看結構」排在「預覽前 100 筆」之後；選了 shall 開結構頁 | [x] |
| R7 | (a) | When 單擊資料表列, `a.tv` shall 不變、`expanded` 切換 | [x] |
| R8 | (a) | When 單擊分頁列標籤, `a.tv.page` shall 切換、`a.focus` shall 是結果區；單擊目前頁不重抓 | [x] |
| R9 | (a) | While 結果區有焦點且有分頁列, 按 s shall 切到結構、按 d shall 切到內容 | [x] |
| R10 | (a) | While 沒有分頁列, 按 s、d shall 不改變任何狀態 | [x] |
| R11 | (a) | 〔`LIMIT 100` 已被 `dbee-content-filter` R4 取代，預覽不再寫歷史〕 When 首次切到內容頁, shall 呼叫一次 `start`（`SELECT * FROM <表> LIMIT 100`）；正式庫閘門與 `rowLimit` 沿用；While running, shall 維持原頁、`contentLoaded` 為 false、status 含「查詢執行中」 | [x] |
| R12 | (a) | When 切到結構頁兩次, `Structure` shall 只被呼叫一次；切回內容頁 `start` 不重跑；再次 Enter 同表 shall 重呼叫 `Structure` | [x] |
| R13 | (a) | While 內容頁預覽未完成, View shall 含「載入中…」；`previewID` 與 `tv.id` 相符才標記 `contentLoaded` | [x] |
| R14 | (a) | The 結構頁 View shall 依序含 `欄位 (n)`、`索引 (n)`、`外鍵 (n)` 標題；n 為 0 的段含「（無）」且無表頭 | [x] |
| R15 | (a)+(i) | The 欄位段 shall 含名稱、型別、NULL、鍵、預設、Extra、註解七欄且值與建表一致 | [x] |
| R16 | (a)+(i) | The 索引段 shall 含名稱、欄位（複合索引為 `a, b` 且順序正確）、唯一、型別（MySQL `BTREE`、PostgreSQL `btree`） | [x] |
| R17 | (a)+(i) | The 外鍵段 shall 含名稱、欄位、參照表、參照欄位、ON UPDATE、ON DELETE 且值與建表一致 | [x] |
| R18 | (a) | While 結構頁有焦點, 方向鍵、PgUp／PgDn、滾輪 shall 移動或捲動；游標 shall 不停在標題、表頭、「（無）」列 | [x] |
| R19 | (a) | When 按 c, 剪貼簿 shall 是游標儲存格的值 | [x] |
| R20 | (a) | When 按 C／J, 剪貼簿 shall 是游標所在段的 CSV／JSON（鍵為該段表頭） | [x] |
| R21 | (a) | When 按 Enter 或雙擊儲存格, `a.ov.kind` shall 是 `ovCell` 且內容為該格完整值 | [x] |
| R22 | (a) | When 單擊結構頁表頭, 排序狀態 shall 不存在且選取不變；右鍵 shall 只聚焦、`a.menu.open` 為 false | [x] |
| R23 | (a) | When 單擊結構頁儲存格, 游標 shall 在該格且 `a.focus` 是結果區 | [x] |
| R24 | (i) | The `Session.Structure` shall 存在並回傳 `*TableStructure`（MySQL 與 PostgreSQL 皆通過） | [x] |
| R25 | (i) | While 另一條連線的 `SELECT SLEEP(3)`／`pg_sleep(3)` 執行中, `Structure` shall 在 1 秒內回傳 | [x] |
| R26 | (i) | When 查詢超過逾時值（測試縮短）, `Structure` shall 回傳含「逾時」的錯誤；預設逾時常數 shall 為 10 秒 | [x] |
| R27 | (i)+審查 | When 表名含引號與分號（如 `a'; DROP TABLE x;--`）, `Structure` shall 回「找不到資料表」且 x 表仍在；`structure.go` 沒有拼接表名的 SQL | [x] |
| R28 | (i) | When 連線失敗或查詢失敗, 錯誤字串 shall 不含密碼與 URL | [x] |
| R29 | (i) | MySQL `USE other` 之後 `Structure("t")` shall 查 other 庫；PostgreSQL `s1.t` shall 查 schema s1，`t` shall 查 public | [x] |
| R30 | (i) | When 表不存在, `Structure` shall 回傳含表名的錯誤、結構為 nil | [x] |
| R31 | (a) | While 抓取中, 結構頁 shall 含「載入中…」；`structMsg` 的 id 不等於 `tv.id` shall 被丟棄；錯誤 shall 以紅字顯示且不含密碼 | [x] |
| R32 | (a) | When 正式庫連線開結構頁, `a.ov.kind` shall 不是 `ovConfirm` 且歷史檔不新增記錄 | [x] |
| R33 | (a)+(b) | When 使用中資料庫列單擊或 Enter, 其下資料表列 shall 消失／重現且無 `loadSchema` cmd | [x] |
| R34 | (a) | When 收合時游標在被藏的列, `treeList.cur` shall 移到資料庫列；Up／Down shall 跳過被藏的列 | [x] |
| R35 | (a) | When 單擊或 Enter 非使用中資料庫, shall 送 `loadSchema` 且切換後為展開 | [x] |
| R36 | (a) | The 使用中資料庫列 shall 展開時為 `- x`、收合時為 `+ x` | [x] |
| R37 | (a) | When 切換收合, `ui.json` shall 不變；連線與切庫後 `treeCollapsed` shall 為 false；schema 重載同庫 shall 保留 | [x] |
| R38 | (a) | When 使用中資料庫列連點兩下, shall 只切換一次 | [x] |
| R39 | (a) | 既有測試除相容性表允許的四處外 shall 無修改即通過 | [x] |
| R40 | 審查 | README 的鍵表與滑鼠表 shall 含 Enter（資料表）開結構、s／d／c／C／J、分頁列單擊、資料庫列收合、選單「看結構」 | [x] |
| R41 | (a) | When schema 重載後表仍在, `a.tv` shall 保留；表不在 shall 清除 | [x] |

## tmux 實測清單

1. `make testdb` 起庫，`XDG_*` 指到暫存目錄，連線後 Enter 資料表：畫面上框有 `[ 內容 d ] [ 結構 s ]`，下方三段。
2. 按 d：出現預覽；再按 s：不重抓（status 無變化）。
3. 編輯區 Ctrl+R：分頁列消失。
4. 單擊使用中資料庫列：資料表收合、符號 `+`；再單擊展開。
5. 右鍵資料表：選單有「看結構」。
