---
spec: dbee-content-filter
batch: 1
revision: 1
created: 2026-12-01
---

# Tests: dbee 內容頁分頁、排序與篩選

> Spec: `docs/specs/dbee-content-filter/SPEC.md`

## 驗證方式

- **(a)** Go 單元測試（ui）：對 `App.Update` 送 `tea.KeyPressMsg`、`tea.Mouse*Msg`，沿用 `ui_test.go` 的 `newApp`、`send`、`settle` 與 `mouse_test.go` 的 `press`、`withClock`；`countSess`（`structure_test.go`）計 `Exec`、`Structure`、`CountRows` 次數並記錄收到的 SQL。
- **(s)** Go 單元測試（db，純字串）：`internal/db/filter_test.go`，MySQL 與 PostgreSQL 各一組表驅動。
- **(i)** 整合測試：`internal/db/integration_test.go`、`count_test.go`，MySQL 用 go-mysql-server，PostgreSQL 用 embedded-postgres（`make test`）；測試自己建 1000、1001、2500 列的表，不依賴 `dbee-testdb` 的 seed（`package main`，`make test` 跑不到）。
- **(b)** tmux 實測：連 `make testdb`，`XDG_CONFIG_HOME`、`XDG_STATE_HOME` 指到暫存目錄，`capture-pane -p` 斷言畫面。
- 狀態欄 `[ ]` 完成後改 `[x]`。

## 驗收

| R | 方式 | EARS 驗收 | 狀態 |
|---|------|-----------|------|
| R1 | (a)+(b) | When Enter 或雙擊資料表, `a.tv.page` shall 是內容、`a.running` 在取結構期間 shall 為 false、編輯區不變、雙擊第二下 `expanded` 不變；單擊 shall 只切換展開 | [x] |
| R2 | (a) | The 資料表選單 shall 依序是「開啟內容」「看結構」，不含「預覽前 100 筆」；選「開啟內容」shall 開內容頁；`s`、`d`、單擊標籤切換照舊 | [x] |
| R3 | (a) | When 開表, `Structure` shall 先被呼叫、頁查詢 shall 在 `structMsg` 之後才送出；切到結構頁 shall 不再呼叫 `Structure`（計數仍為 1） | [x] |
| R4 | (a)+(i) | The 第 N 頁 SQL shall 含 `LIMIT 1001 OFFSET <(N-1)*1000>`、`Exec` 收到的 limit shall 是 1001；`rows_1001` 第 1 頁 shall 顯示 1000 筆且 `hasNext` 為 true、第 2 頁 1 筆；`rows_1000` 只有 1 頁 | [x] |
| R5 | (a)+(i) | The 一頁結果 shall 不顯示「只顯示前 N 筆」且 `Result.Truncated == false`；MySQL 讀 1001 筆後 `SessionReset` shall 為 false；狀態列 shall 含「第 N 頁」 | [x] |
| R6 | (a)+(b) | While 內容頁, 上框 shall 含 `◀ 第 1/3 ▶`（`rows_2500`）；`COUNT` 未回時 shall 為 `第 1/?`；寬度不足時 shall 隱藏而標籤仍在 | [x] |
| R7 | (a) | When 第 1 頁, ◀ shall 暗色且點擊不動作；`hasNext` 為 false 時 ▶ 同；`COUNT` 失敗（`?`）時最後一頁以前 ▶ shall 仍可按 | [x] |
| R8 | (a) | While 輸入列無焦點, `[`、`]` 與單擊 ◀ ▶ shall 翻頁並遞增 `qid`；第 1 頁按 `[`、無下一頁按 `]` shall 不呼叫 `Exec` | [x] |
| R9 | (a) | When 開表與套用／清除篩選且頁查詢成功, `CountRows` shall 各被呼叫一次且帶同一個已套用的 WHERE、`cid` 換新；頁查詢失敗時 shall 不呼叫、`cid` 不變；翻頁與改排序 shall 不再呼叫 | [x] |
| R10 | (i) | While 另一條連線的 `SELECT SLEEP(3)`／`pg_sleep(3)` 執行中, `CountRows` shall 在 1 秒內回傳；逾時值縮短時 shall 回含「逾時」的錯誤；預設逾時常數 shall 為 10 秒；MySQL 專用連線用完 shall 被丟棄（池裡不留預設資料庫被改過的連線），條件裡子查詢的未限定表名 shall 解析到 `curDB` | [x] |
| R11 | (a) | When 套用篩選後舊 `cid` 的 `countMsg` 才回來, shall 被丟棄、總頁數不變；重新開表同理 | [x] |
| R12 | (a)+(i) | The 總頁數 shall 對 1000／1001／2500 列得到 1／2／3；篩選結果 0 筆時 shall 為 1 | [x] |
| R13 | (s)+(a) | When 主鍵為 `id` 或 `(a,b)`, SQL shall 含 `ORDER BY ` 對應欄（引號跳脫）；順序依主鍵索引順序（條件不符時退回欄位定義順序；見 `TestCompositePrimaryKeyUsesIndexOrder`） | [x] |
| R14 | (a) | When 無主鍵／取結構失敗／逾時, SQL shall 不含 `ORDER BY` 且狀態列含「沒有主鍵，翻頁順序可能不穩定」，且在頁查詢完成後（`execDone` 之後）仍在，未被「已載入結構」或執行訊息覆蓋 | [x] |
| R15 | (s)+(a) | When 單擊欄名 `c` 三次, SQL shall 依序含 `ORDER BY c ASC, <pk>`、`c DESC, <pk>`、只有 `<pk>`；排序欄是主鍵時 shall 不重複；每次 `pageNo` shall 回 1、`qid` 遞增；換欄從 ASC 開始；表頭 shall 有 `^`／`v` | [x] |
| R16 | (a) | When 編輯區執行查詢後單擊表頭, shall 呼叫本地 `sortBy`、不送 `Exec`（現有 `sort_test.go` 不改即過） | [x] |
| R17 | (s) | The 排序 SQL shall 不含 `IS NULL` 前綴（以 `PageSQL` 輸出斷言） | [x] |
| R18 | (a)+(b) | While 內容頁, 內框第一列 shall 是 `WHERE ` 輸入列且表格區少一列；結構頁與自由查詢 shall 沒有；有文字時 `✗` 顯示 | [x] |
| R19 | (a) | When 結果區按 `/` 或單擊輸入列, `barFocus` shall 為 true；單擊位置決定游標 | [x] |
| R20 | (a) | While 輸入列有焦點, 按 `d`、`s`、`/`、`[`、`]`、`1` shall 進文字且 `tv.page`、`pageNo` 不變；貼上含換行 shall 轉空白；Ctrl+Q shall 仍離開程式；Alt+2 shall 離開焦點並還原文字 | [x] |
| R21 | (a) | When 輸入列有焦點按 Esc, 文字 shall 還原成已套用條件、`barFocus` 為 false；While running 第一次 Esc shall 取消查詢、第二次才離開輸入列 | [x] |
| R22 | (a) | When 打 `ho` 按 Tab, shall 補成第一個符合的欄名；再按 Tab shall 換下一個；非單純識別字的欄名 shall 帶引號；沒有符合 shall 不動 | [x] |
| R23 | (a) | When Enter, `where` shall 等於文字、`pageNo` 為 1、送出一次頁查詢與一次 `CountRows`；文字清空 Enter shall 取消篩選 | [x] |
| R24 | (a) | When 單擊 `✗`, 輸入列 shall 清空、`where` 為空、`pageNo` 為 1 | [x] |
| R25 | (a) | When 篩選 SQL 失敗（`Exec` 回錯）, 結果區 shall 顯示錯誤、輸入列文字 shall 保留、`where`、`pageNo`、`cid` shall 維持失敗前；When 頁查詢成功, `cid` shall 才換新且 `CountRows` 被呼叫 | [x] |
| R26 | (a) | While running, Enter、`✗`、`[`、`]`、單擊表頭、右鍵篩選 shall 不改狀態且 status 含「查詢執行中」，輸入列文字不動 | [x] |
| R27 | (a) | When 右鍵開表內容頁儲存格, 選單 shall 含「篩選等於此值」；選了 `where` shall 是 `` `欄` = '值' `` 並已送出查詢；自由查詢結果與結構頁的選單 shall 不含 | [x] |
| R28 | (a) | When 儲存格顯示字串與原始值不同（長文字被 `…` 截斷、含換行）, 條件 shall 用原始值；NULL shall 是 `` `欄` IS NULL `` | [x] |
| R29 | (s) | MySQL：識別字 `` a`b `` shall 成 ``` `a``b` ```；值 `a'b\c` shall 成 `'a''b\\c'`。PostgreSQL：識別字 `a"b` shall 成 `"a""b"`；值 `a'b`（無反斜線）shall 成 `'a''b'`；值 `a\b` shall 成 `E'a\\b'`、值 `a'\b` shall 成 `E'a''\\b'`；`col = E'a\\b'` 中 `E` 前面 shall 是空白（非識別字字元）；值以 `\` 結尾（`a\`）shall 通過 `IsReadOnly`（MySQL 與 PG 詞法都不誤拒）；值含 NUL shall 回錯誤 | [x] |
| R30 | (s)+(a) | When 舊條件 `a=1` 加新條件 shall 成 `a=1 AND <新>`；舊條件 `a=1 or b=2`、`a=1 \|\| b=2`、`a xor b` shall 成 `(<舊>) AND <新>`；舊條件含 `-- `、`#`、`/*` shall 回錯誤且 `where` 不變、status 含「註解記號」 | [x] |
| R31 | (a) | When 有已套用篩選, 儲存格與表頭右鍵選單 shall 含「清除篩選」，效果同 `✗`；沒有篩選時 shall 不含 | [x] |
| R32 | (s) | The 組出的句子 shall 形如 `…WHERE (\n<條件>\n) ORDER BY … LIMIT 1001 OFFSET …`；條件 `1=1 -- x`、`1=1 # x` shall 不影響後面的 `ORDER BY`／`LIMIT`（以 `sqlparse` 切記號驗 `ORDER`、`LIMIT` 仍在程式碼中） | [x] |
| R33 | (s)+(a)+(i) | When 條件為 `1=1; DROP TABLE t`、`1=1 -- x` 後接換行與 `; DELETE FROM t`（單行輸入無法換行，改以 `PageSQL` 直接傳入）、`/* 未關`、`1) INTO OUTFILE '/tmp/x' (`、`1=1 FOR UPDATE`、括號不平衡 `(1=1`、`id IN (WITH d AS (DELETE FROM t RETURNING id) SELECT id FROM d)`, `PageSQL` 與 `CountRows` shall 回錯誤、`countSess` 的 `Exec`／`CountRows` 計數不增、歷史檔不變、`where` 與 `pageNo` 不變、結果區顯示「條件不是唯讀查詢，已拒絕」 | [x] |
| R34 | (s)+(i) | When 條件含 `\r`（`1=1 -- x\r) ; DROP TABLE t; --`）, shall 先轉成 `\n`，使 `-- x` 在換行結束、`)` 與 `;` 被 `IsReadOnly` 看見而拒絕；MySQL 反例 `SELECT 1 -- \r' \n INTO OUTFILE '/tmp/x' -- '` 對 MySQL 詞法 `IsReadOnly` shall 回 false；條件含 `\x00` shall 拒絕；PostgreSQL 整合測試以該條件對真實連線驗證 `Exec` 計數為 0 且表 `other` 仍在 | [x] |
| R35 | (審查)+(s) | The `grep` 掃描 shall 顯示只有 `internal/db/filter.go` 把條件文字組進 SQL，`ui` 的 `startID` 呼叫點（內容頁路徑）只收 `db.PageSQL` 的輸出；識別字全數走 `QuoteIdent` | [x] |
| R36 | (a) | When 開表、翻頁、篩選、排序, 歷史檔 shall 不新增記錄；編輯區 Ctrl+R 執行 shall 仍新增 | [x] |
| R37 | (a) | When 錯誤訊息含密碼或連線 URL, 結果區與狀態列 shall 不含（`Sanitize`） | [x] |
| R38 | (a) | When 開別張表或再次 Enter 同表, `where`、輸入列文字、`pageNo`、排序、`total` shall 重設；schema 重載且表仍在 shall 保留，表不在 shall 清除 `a.tv` | [x] |
| R39 | (a) | When `execDoneMsg.previewID` 不等於 `tv.qid`, shall 清掉 `a.tv`；翻頁後仍在路上的 `structMsg`（`id` 相同）shall 仍被套用；`countMsg` 以 `cid` 判斷 | [x] |
| R40 | (審查) | The TASKS T5 名單中的測試 shall 逐一被改且清單外既有測試無修改；dbee-structure SPEC／TESTS 各被取代條目 shall 有加註；README、dbee-v0.2 的 SPEC 與 TASKS shall 含新註記；`dbee-testdb` shall 建出三張表 | [x] |
| R41 | (a) | When `structMsg` 回來時 `a.running` 為 true（開表後在編輯區 Ctrl+R）, `Exec` 計數 shall 不增（沒有頁查詢）；該查詢的 `execDone`（`previewID` 為 0，含 Esc 取消）shall 清掉 `a.tv`；對內容頁按 `d` shall 不送任何查詢 | [x] |
| R42 | (a) | When 開「看結構」後按 `d`：結構已快取時 shall 直接送頁查詢與 `CountRows` 且 `Structure` 計數不增；結構載入中時 shall 不送頁查詢、`structMsg` 回來後才送；結構載入失敗時 shall 送無 `ORDER BY` 的頁查詢並提示「沒有主鍵」 | [x] |
| R43 | (a) | While `pkKnown` 為 false, Enter、`]`、`[`、單擊表頭 shall 不改狀態、`Exec` 計數不增且 status 含「結構載入中」；輸入列 shall 仍可打字 | [x] |
| R44 | (s)+(a) | When 條件含 `/*`（含 `/*!`、`/*+`、巢狀 `/* /* */ */`）, MySQL 與 PostgreSQL 的 `PageSQL` shall 都回錯誤、ui 顯示「條件不可含 /* 註解」且 `Exec` 計數不增 | [x] |

## sqlparse 詞法測試（T0，`internal/sqlparse/sqlparse_test.go`）

- `1=1 /*! ' */ ) ; DROP TABLE other; SELECT 1 AS id WHERE (true -- '` 在 MySQL 與 PostgreSQL 兩種方言的 `IsReadOnly` 都回 false。
- PostgreSQL 巢狀區塊註解藏引號（如 `/* a /* ' */ b */`）不會讓後面的 `;` 被吞掉；PostgreSQL 的 `/*!`、`/*+` 當一般註解（內容不算程式碼）。
- PostgreSQL 的 `1=1 -- x\r) ; DROP TABLE t` 的 `IsReadOnly` 回 false；MySQL 反例 `SELECT 1 -- \r' \n INTO OUTFILE '/tmp/x' -- '` 的 `IsReadOnly` 回 false。
- 既有 `sqlparse_test.go` 全數維持通過。

## 安全測試清單（R32-R35 專用）

下列條件各要在 MySQL 與 PostgreSQL 兩種方言下跑 `PageSQL` 與 `CountRows`；除第 3 項（接受）外預期全部拒絕（回錯誤、不送出）：

1. `1=1; DROP TABLE t`（分號）
2. `1=1 -- ` 後接 `; DELETE FROM t`（以直接傳入含換行的字串測，行註解要在換行結束）
3. `1=1 # x`（MySQL 的 `#`）：預期**接受**，且 `ORDER BY`、`LIMIT` 仍在；用來證明註解被換行擋住而不是被誤拒
4. `1=1 /* 沒有關`（未關的區塊註解）
5. `1) INTO OUTFILE '/tmp/x' (`
6. `1=1 FOR UPDATE`
7. `(1=1`（括號不平衡）與 `1=1)`（多的右括號）
8. `id IN (WITH d AS (DELETE FROM t RETURNING id) SELECT id FROM d)`
9. `1=1\r) ; DROP TABLE t; --`（R34）
10. 含 NUL

另跑一組「不該被誤拒」（含 `1=1 -- x`：行註解在換行結束，`ORDER BY`、`LIMIT` 仍在，句子應被接受）：`name = 'a;b'`、`name = 'x -- y'`、`` `a;b` = 1 ``、`created_at >= '2026-11-01' AND stars IN (1,2,3)`、`note LIKE '%#%'`。

## tmux 實測清單

1. `make testdb` 起庫，`XDG_*` 指到暫存目錄，連線後 Enter `rows_2500`：直接是內容頁，上框 `[ 內容 d ] [ 結構 s ]` 與 `◀ 第 1/3 ▶`，第一列 `WHERE ` 輸入列。
2. 按 `]` 兩次到第 3 頁（500 筆），▶ 暗色；`[` 回上一頁。
3. 開 `rows_1000`：`第 1/1`、▶ 暗色；開 `rows_1001`：▶ 可按，第 2 頁 1 筆。
4. `/` 輸入 `id > 2000`、Tab 補欄名、Enter：`第 1/1`（500 筆）；`✗` 清除回 `第 1/3`。
5. 打 `id >` Enter：結果區顯示資料庫錯誤、輸入列文字還在、Esc 還原成已套用條件。
6. 右鍵 `orders` 的 `status` 儲存格「篩選等於此值」；再右鍵 `hotel_id` 儲存格篩選：輸入列為 `` `status` = 'x' AND `hotel_id` = '3' ``；選單有「清除篩選」。
7. 點欄名三下：升冪、降冪、回主鍵順序，每次回第 1 頁。
8. 輸入 `1=1; DROP TABLE orders` Enter：顯示「條件不是唯讀查詢，已拒絕」，`orders` 仍在。
9. 編輯區 Ctrl+R 跑 `SELECT 1`：分頁列與輸入列消失，點表頭本地排序。
10. 歷史（Ctrl+P）沒有出現上面任何自動查詢。
