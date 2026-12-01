---
spec: dbee-v0.2
batch: 1
revision: 3
created: 2026-12-01
---

# Tasks: dbee v0.2 補短版

> Spec: `docs/specs/dbee-v0.2/SPEC.md`
> Batch: 1

## 前置條件

- [ ] Miyago 核准 SPEC.md，並回覆 SPEC「未決問題」1-5
- [x] security-reviewer 審過 R6-R11、R20-R28、R30、R33、R44-R45、R101 與 ADR-4 至 ADR-8，發現與處置（採納、拒絕附理由、延後）逐條寫進 PROGRESS「安全審查」，沒有未處置的 P0-P2；這一項沒過，M1 不開工（已完成，2026-12-01，見 PROGRESS「安全審查」：無 P0，P0-P2 全部採納；M3 開工前的再審照舊保留，見 M3 段）
- [ ] 前置：`docs/specs/dbee-structure/` 已實作並合併（表結構分頁與資料庫收合）；本規格從合併後的 HEAD 開工
- [ ] `go test ./...`、`go vet ./...` 在起點（`6ddb5be` 或之後的 HEAD）是綠的，記下基準
- [ ] 每步依 TDD：先寫下面列的失敗測試（對應 TESTS.md），再實作，最後重構

驗收記法：每步的「完成」列出要通過的 R；做完一步就跑 `go test ./internal/...`，有標 tmux 的再跑 TESTS.md 對應項目，並把 TESTS.md 的狀態改成 [x]。

## 平行規則

同一個檔案同一時間只有一個任務在改。依檔案分成六條線，線內串行、線與線之間可以平行：

| 線 | 檔案 | 任務 |
| ---- | ------ | ------ |
| ui 主線 | `internal/ui/{app,view,hit,click,menu,overlay,toolbar,results,tree,uistate}.go` 與新增的 ui 檔 | T1 → T5 → T7 → T8 → T9 → T10 → T11 → T18 → T19 → T20 → T21 → T22 → T26 → T27 |
| ui 補全 | `internal/ui/complete.go` | T14（等 T16 完成才開工；只碰這個檔，可和 ui 主線平行） |
| db 線 | `internal/db/{db,exec,schema}.go` 與測試 | T6 → T16 → T17 → T25 |
| sqlparse 線 | `internal/sqlparse/`（T2 另碰 `lex.go`） | T2、T13、T24（不同檔，可彼此平行） |
| config 線 | `internal/config/` | T3、T4（不同檔，可彼此平行） |
| editor 線 | `internal/editor/` | T15 |

T1 必須最先做：它把 `App` 拆成分頁結構，之後所有 ui 任務都直接寫成分頁版本（SPEC ADR-9）。

## 里程碑 M1：連線與安全（不寫資料）

- [ ] **T1 分頁結構抽出（只有 1 個分頁，行為不變）**
  - 檔案：`ui/app.go`、`view.go`、`click.go`、`menu.go`、`hit.go`，新增 `ui/tab.go`。
  - 依賴：無。平行：T2、T3、T4。
  - 先寫的測試：第一個分頁的 id 是零值 0，既有測試送的不帶 `tabID` 的訊息照常送到它；`tabID` 對不到任何分頁的 `execDoneMsg`、`connectedMsg`、`schemaMsg` 被丟掉，隨訊息回來的 session 被 Close；寫背景分頁後，舊的 model 副本內容不變（`slices.Clone` 寫時複製）。
  - 完成：既有測試一行都不改就全綠；所有非同步訊息都帶 `tabID`。對應 R4、R59（骨架）。
  - 補充（依 `dbee-structure`）：抽出分頁結構時，結果區分頁狀態（`tableView`，含開表編號與結構快取）與資料庫收合狀態（`treeCollapsed`）要一起歸分頁；`structMsg` 與帶 `previewID` 的 `execDoneMsg` 也要帶 `tabID`。　另依 `dbee-content-filter`：`tableView` 還帶篩選文字（輸入列文字與已套用條件）、頁碼、排序欄與方向、總筆數與計數狀態、主鍵欄清單，`countMsg` 也要帶 `tabID`，一併歸分頁。
  - 補充（R83、R89）：R83 在 `dbee-structure` 之後，檢視與具體化檢視的 Enter 與雙擊先開結構頁（單擊仍展開欄位）；R89 的檢視右鍵選單比照資料表，加「看結構」，「預覽前 100 筆」開內容頁。
- [ ] **T2 `sqlparse.ReadOnlyOK`**
  - 檔案：`sqlparse/sqlparse.go`、`sqlparse/lex.go`（既有檔，新增 `tokens()`），與測試。
  - 依賴：無。平行：T1、T3、T4。
  - 先寫的測試：TESTS R8 的表格（true／false 各一組）；`tokens()` 的單元測試（保留大小寫、`.`、`,`、括號與引號識別字；字串與註解內的不算記號；給 R106 判斷 `IDENTIFIED`、`PASSWORD` 記號用）。
  - 完成：R8；`tokens()` 在 `lex.go` 新增（建在 `profile.lex` 上，供 T7 的 R106 與 T13 的容錯掃描器沿用）。
- [ ] **T3 設定欄位、權限、匯入白名單、`settings.json`**
  - 檔案：`config/config.go`，新增 `config/settings.go`，與測試。
  - 依賴：無。平行：T1、T2、T4。
  - 先寫的測試：四個新欄位讀寫；沒有新欄位的檔案寫出與 v0.1 位元相同；`preview_writes` 沒寫、`false`、`true` 三種；匯入來源帶四個新欄位時寫出與 v0.1 位元相同；`CmdAllowed`：零值為 false，檔案 0620、目錄 0777、symlink 指向 0666 檔案為 false，0644 只有 warning 且為 true；權限檢查對已開啟的同一個 fd（開檔後把路徑換成別的檔，判定仍依已讀的那個）；`settings.json` 不存在、壞 JSON、`row_limit` 0／100001／`"x"` 用預設並回報提示。
  - 完成：R18、R23（判定部分）、R28（預設值）、R68（解析部分）。
- [ ] **T4 `RunPasswordCmd`**
  - 檔案：新增 `config/passcmd_unix.go`、`config/passcmd_other.go`，與測試。
  - 依賴：無。平行：T1、T2、T3。
  - 先寫的測試：TESTS R20、R21 的單元案例（第一行、`\r\n`、exit 3 與 127、逾時用注入的 200ms、4 KiB、空輸出、`/dev/tty` 失敗不卡、背景孫程序被殺、錯誤字串不含指令與 marker、工作目錄是家目錄：指令印 `pwd`）。
  - 完成：R20（執行部分）、R21。
- [ ] **T5 `fuzzyScore` 搬到 `ui/fuzzy.go`**
  - 檔案：`ui/overlay.go`、新增 `ui/fuzzy.go`。
  - 依賴：T1。平行：T2、T3、T4、T6。
  - 先寫的測試：把 `fuzzyScore` 的單元測試搬到 `fuzzy_test.go`；歷史視窗的過濾測試不改即過。
  - 完成：純搬移，沒有行為變化。
- [ ] **T6 db：密碼注入、遮蔽、唯讀、`Clone`**
  - 檔案：`db/db.go`、`exec.go`、`schema.go`、`db_test.go`、`integration_test.go`。
  - 依賴：T2、T3、T4。平行：T5、T8（不同線）。
  - 第一步：探 GMS——session 唯讀時 autocommit 的 INSERT 會不會被擋，結果寫進 PROGRESS。
  - 先寫的測試：TESTS R6、R7、R9、R10、R22（db 部分）、R101（db 部分）的整合案例；`Clone` 後新 session 沿用密碼（`password_cmd` 只跑一次）、在連線預設資料庫、唯讀旗標為 on；捐贈 session 的密碼失效時 `Clone` 改跑一次指令。
  - 安全審查補的測試：R7 讀回改用 `SHOW`、失敗的語句之後也讀回；注入每次讀回都是關時連線被關，session 沒有再送 SET 重設（SET 只在建立連線時送過）；假 connector 對 `kill()` 回 1045（MySQL）與 28P01（PostgreSQL）時取消期間連線嘗試次數為 1；`Clone` 認證失敗的重跑條件：只認 1045／28P01、最多重跑一次、新舊密碼相同不再連、ctx 取消時中止、新舊密碼都被遮；`CmdAllowed` 為 false 時 `Open`、`Clone`、重跑三處都不執行指令；密碼含 `@:/%+ '` 時 `Open`、`Clone`、`Exec`、`Schema`、`UseDatabase` 的錯誤四種編碼都被遮。
  - 完成：R6、R7、R9（`Exec`）、R10、R20（注入部分）、R22（db 部分，含 `Clone` 重跑條件與 `kill()` 遇認證錯誤停止重試）、R23（`Open`、`Clone`、重跑三處的 `CmdAllowed` 判斷）、R101（`Open`、`Clone`、`Exec`、`Schema`、`UseDatabase`）。
- [ ] **T7 執行閘門骨架、唯讀 UI、`row_limit`**
  - 檔案：`ui/app.go`（`execute()`／`start()` 改成 `gate()`；拿掉三處 `Sanitize` 呼叫）、`view.go`、`toolbar.go`、`overlay.go`、`menu.go`、`uistate.go`，以及 `history/history.go`（R106、R107）。
  - 依賴：T1、T2、T3、T6。平行：db 線、sqlparse 線。
  - 先寫的測試：入口（Ctrl+R、F5、工具列、選單執行選取範圍、資料表預覽、確認後執行）× 連線（一般、正式、唯讀、正式加唯讀）的矩陣，斷言送出順序（正式庫的非唯讀語句一定在確認 y 之後）、確認次數、唯讀不送出也不寫歷史；`start()` 只被 `gate()` 呼叫（掃描呼叫點的測試）；標記與工具列 64 欄門檻；`row_limit=100` 時狀態列「只顯示前 100 筆」。　另依 `dbee-content-filter`：內容頁的頁查詢與 `COUNT` 也要過 `gate()`（頁查詢）與唯讀連線檢查，矩陣加一列「內容頁翻頁與篩選」。
  - 安全審查補的測試：矩陣加一格，切換資料庫或載入 schema 未完成時 Ctrl+R 不開確認、不送語句；確認視窗的鍵盤 y 在開啟 400ms 內無效，被忽略的 y 讓 400ms 重新起算（既有測試若立刻送 y，改用注入時間）；掃描測試確認 ui 不再呼叫 `db.Sanitize`；跑 `CREATE USER … IDENTIFIED BY 'x-mark'` 後 `history.jsonl` grep 不到 `x-mark`，只有標記，`SELECT 1` 照常記（R106）；state 目錄預先建成 0755 時啟動後是 0700，新建時也是 0700（R107）。
  - 完成：R11、R25、R26（第 1、3、4、5、8 關，第 1 關含切庫與載入 schema）、R27（確認部分，含鍵盤 y 的 400ms）、R31（確認視窗的 400ms 規則）、R68、R101（UI 不再呼叫 `Sanitize`）、R106、R107。
- [ ] **T8 連線分組與打字過濾**
  - 檔案：新增 `ui/conns.go`；`view.go`、`hit.go`、`click.go`、`menu.go`、`app.go`、`uistate.go`。
  - 依賴：T1、T3、T5。平行：db 線。
  - 先寫的測試：`connRows`（沒有 group 時輸出與 v0.1 相同）、游標以 key 找回、打字過濾與排序、標題 `[x]` 與截斷、Esc 清除、收合存進 `ui.json`、多擊忽略、`regConnGroup`／`regConnClear` 的區域一致性、`regConnRow.idx` 改成 `connRows()` 顯示列後單擊仍連到對的連線、R56 guard。
  - 完成：R12-R16、R104（群組列部分）。
- [ ] **T9 Ctrl+O 連線搜尋視窗**
  - 檔案：`ui/overlay.go`、`hit.go`、`click.go`、`app.go`。
  - 依賴：T8。平行：db、sqlparse、editor 線與 T14；ui 主線內串行。
  - 先寫的測試：搜尋列幾何與繪圖共用一個函式（比照 `histWindow`）；`picks` 帶連線 id；`regPickClear` 一致性；50x14 的最小高度。
  - 完成：R17、R105（連線搜尋部分）。
- [ ] **T10 連線中取消與 Esc 鏈**
  - 檔案：`ui/app.go`、`click.go`、`toolbar.go`。
  - 依賴：T6、T7。平行：db、sqlparse、editor 線與 T14；ui 主線內串行。
  - 先寫的測試：同分頁開始另一個連線會取消前一個；Esc 第 4 格；工具列取消在連線中可用；`quit()` 會取消連線；總逾時 25 秒（注入時間）；R102 的 1-6 格順序（第 5 格先用既有視窗）。
  - 完成：R24、R102（第 3 格的查詢部分、第 4、6 格）、R103。
- [ ] **T11 開選單鍵與全域鍵攔截**
  - 檔案：`ui/app.go`、`menu.go`。
  - 依賴：T1。平行：db、sqlparse、editor 線與 T14；ui 主線內串行。
  - 先寫的測試：Alt+M、Shift+F10 在四種焦點開出和右鍵相同的選單、位置在目標旁；沒有目標時不開；全域鍵表（之後每個任務把自己的鍵加進來）裡的每個鍵送進編輯區焦點時，`ed.Value()` 不變。
  - 完成：R3、R5（機制）。
- [ ] **T12 M1 收尾**
  - 檔案：`README.md`（唯讀、`password_cmd`、分組、Ctrl+O、Alt+M、`settings.json`；PgBouncer 限制、唯讀邊界與保存內容的說明由 T29 負責）、`cmd/dbee-testdb`（PostgreSQL 加 `dbee_seq`）、`docs/specs/dbee-v0.2/PROGRESS.md`。
  - 依賴：T1-T11。平行：T13、T15、T16、T24（M2、M3 不碰 ui 的任務可以先開工）。
  - 先寫的測試：無新單元測試；跑 TESTS.md 的 M1 tmux 項目與正常路徑 1、2。
  - 完成：`go vet ./...`、`make test` 全綠；核心原則表的 M1 列逐列驗過（R1、R2）；安全檢查（R101 的 grep、權限）記進 PROGRESS。

## 里程碑 M2：日常（多分頁、匯出、外部編輯器、物件樹、補全）

- [ ] **T13 sqlparse 容錯掃描器 `Sources`、`QualifierAt`**
  - 檔案：新增 `sqlparse/scope.go` 與測試。
  - 依賴：無（可在 M1 期間先做）。平行：任何線。
  - 先寫的測試：有無 AS 的別名、逗號 join、各種 JOIN、兩種方言的引號識別字、schema 前綴、CTE 明確欄位／SELECT 清單／RECURSIVE／MATERIALIZED、巢狀同名取內層、`SELECT o.| FROM orders o`、字串沒關、`WHERE`／`FORCE INDEX`／`ONLY`／`LATERAL` 不當別名。
  - 完成：R96-R98 的解析部分。
- [ ] **T14 補全排序與限定詞**
  - 檔案：`ui/complete.go`。
  - 依賴：T5、T13、T16（`Schema.Objects` 才分得出表、檢視、具體化檢視）。平行：ui 主線（不碰 `complete.go` 的任務）。
  - 先寫的測試：前綴先於子序列、字首規則、關鍵字只比前綴、上限 200、`TestCompletionSource` 不改即過、`o.`／CTE／PostgreSQL schema 限定、未知限定詞回空、`BenchmarkComplete`；用含 `Objects` 的 Schema 斷言 `v_hotel_city`、`mv_order_stats` 候選的 Kind 是 `view`、`mview`，排在 R94 的「CTE 名、別名、表、檢視」群組，限定詞是檢視或具體化檢視時補得出欄位。
  - 完成：R93、R94、R96、R97、R99、R100。
- [ ] **T15 編輯器 `.` 觸發與 `ReplaceRange`**
  - 檔案：`editor/keys.go`、`editor/editor.go` 與測試。
  - 依賴：無。平行：任何線。
  - 先寫的測試：打 `.` 開視窗、`1.` 不開、Backspace 刪回 `o.` 視窗留著、`ReplaceRange` 一次 Ctrl+Z 還原、redo 正確、替換後選取新內容。
  - 完成：R95、R74（替換部分）。
- [ ] **T16 db：Schema 物件與 `Definition`**
  - 檔案：`db/schema.go`、`db/db.go` 與整合測試。
  - 依賴：T6。平行：ui 主線、sqlparse 線。完成後 T14、T19、T20 才能開工。
  - 先寫的測試：GMS 的檢視與程序；PostgreSQL 的檢視、具體化檢視欄位、函式多載、程序、子分割區與 extension 函式排除；兩種方言取定義；PostgreSQL 在 BEGIN 後取不存在物件的定義，使用者交易仍能 COMMIT；固定連線 `SET search_path` 後取非 public 物件的定義仍正確；`server_version_num` 小於 110000 的分支（注入）；錯誤已遮蔽；`Definition` 遇 1045／28P01 不重試（取消期間嘗試次數為 1）、不重跑 `password_cmd`；名稱含反引號、雙引號、保留字的檢視與函式取定義正確（識別字加引號，綁參數不拼字串）。
  - 完成：R22（取定義部分）、R84（資料部分）、R87、R88（db 部分）、R90、R101（`Definition`、`Schema`）。
- [ ] **T17 db：`Stream`**
  - 檔案：`db/exec.go`、`db/db.go` 與測試。
  - 依賴：T16（db 線串行）。平行：ui 主線、sqlparse 線、editor 線。
  - 先寫的測試：5000 列逐列回呼；中途取消回 `context.Canceled`、session 仍可用；唯讀 session 遇到 `ReadOnlyOK` 為 false 回 `ErrReadOnly`、跑完會讀回旗標；錯誤已遮蔽。
  - 完成：R7、R9（`Stream`）、R63（db 部分）、R101（`Stream`）。
- [ ] **T18 多分頁行為與 `tabs.json`**
  - 檔案：`ui/tab.go`、`app.go`、`view.go`（`tabBorder()`）、`hit.go`、`click.go`、`menu.go`，新增 `ui/tabstate.go`。
  - 依賴：T1、T6（`Clone`）、T10、T11。平行：db、sqlparse、editor 線與 T14；ui 主線內串行。
  - 先寫的測試：9 個上限；Ctrl+T 以 `Clone` 開、在同一資料庫、`password_cmd` 不重跑；背景 `execDoneMsg` 只改自己的分頁、標籤粗體；有查詢、匯出、連線時不能關；彈出視窗開著時不能新增／切換／關閉；連線游標跟著切換（R19）；mouse R5 以目前分頁判斷；`tabs.json` 存讀往返與 0600、`buffer.sql` 遷移與離開時寫入；Ctrl+Q 取消所有分頁；標籤、`x`、`[+]`、`<`、`>` 的區域一致性與 50x14 退化（`tabBorder()` 與 `regions()` 共用 `tabBar(w)`）；分頁區域排在 `regPane` 之前、不與 `regDivV` 重疊；選單或視窗開著時 `regions()` 沒有分頁區域；中鍵關閉、中鍵連點只關一個；新全域鍵加進 R5 鍵表。
  - 完成：R19、R22（分頁部分）、R49-R51、R52（不含暫存）、R53-R60、R104（分頁部分）、R105（分頁列）。
- [ ] **T19 物件樹分節、只畫可見列、純 DML 不重載**
  - 檔案：`ui/tree.go`、`view.go`、`app.go`（`execDone`）、`click.go`。
  - 依賴：T16。平行：db、sqlparse、editor 線與 T14；ui 主線內串行。
  - 先寫的測試：節標題與計數、預設收合、單擊與 Enter 切換、游標不進收合節、`harmful()` 改看 `kind`、檢視雙擊等於預覽、函式單擊只選取；INSERT 後沒有 `loadSchema`，CREATE VIEW、使用者打的 COMMIT 後有；1000 個函式展開時 `treeLines` 只產生可見列；50x14。既有左欄畫面測試只改縮排（相容性表）。
  - 完成：R80-R83、R84（顯示部分）、R91、R92、R104（節標題部分）。
- [ ] **T20 定義視窗、`d`／`c`、物件右鍵選單**
  - 檔案：`ui/overlay.go`、`hit.go`、`menu.go`、`app.go`。
  - 依賴：T11、T16、T19。平行：db、sqlparse、editor 線與 T14；ui 主線內串行。
  - 先寫的測試：先載入中再填入；過期回應（視窗關了、換物件、換 session、換分頁）丟掉；錯誤已遮蔽；`[ 複製 c ]`、`[ 插入編輯區 i ]` 命中（含 50x14）；`c`、`i` 鍵；`d`、`c` 只在資料庫窗格生效，連線窗格同樣的鍵進過濾；各種類的選單項目；R56 guard。
  - 完成：R84（雙擊）、R85-R89、R105（定義視窗）。
- [ ] **T21 外部編輯器**
  - 檔案：新增 `ui/extedit.go`；`app.go`、`menu.go`。
  - 依賴：T7、T11、T15。平行：db、sqlparse 線與 T14；ui 主線內串行。
  - 先寫的測試（注入 `runEditor` 同步執行 `sh -c` 腳本）：三種範圍；目前分頁執行中或連線中拒絕，背景分頁執行中照開；`$VISUAL` > `$EDITOR` > `vi`；`LookPath` 找不到就不建檔；範圍結尾已有換行時原樣存回算沒變；0700／0600；結束後目錄不在；非 0、空白、沒變都不套用也不留 undo；帶回不執行、之後 Ctrl+R 經過 `gate()`（正式庫跳確認、唯讀擋下）；全文變了改成插入；子行程環境沒有多出變數；Alt+E、F6 加進 R5 鍵表。
  - 完成：R69-R79。
- [ ] **T22 匯出視窗、串流寫檔、進度**
  - 檔案：新增 `ui/export.go`；`overlay.go`、`results.go`、`hit.go`、`click.go`、`menu.go`、`app.go`。
  - 依賴：T3、T7、T17、T18。平行：db、sqlparse、editor 線與 T14；ui 主線內串行。
  - 先寫的測試：小資料的 CSV／JSON 與 `csv()`／`json()` 逐位元相同；寫入中暫存檔存在、完成後消失、權限 0600；取消後刪檔；預先放好同名暫存檔與指向別處的 symlink，匯出不寫進去（`os.CreateTemp`、0600）；寫入語句、文字結果、資料庫已切換都拒絕；唯讀連線用 `ReadOnlyOK`；覆寫提示；`~/` 與相對路徑；進度由原子計數器提供（`runEditor` 阻塞期間計數仍前進）；Esc 與下框 `[ 取消 ]`；分頁標籤顯示進度；50x14。
  - 完成：R61-R67、R71（背景匯出部分）、R102（匯出部分）、R105（匯出視窗）。
- [ ] **T23 M2 收尾**
  - 檔案：`cmd/dbee-testdb`（PostgreSQL 建 `v_hotel_city`、`mv_order_stats`、`order_total(int)` 與 `order_total(int, date)`、`touch_order(int)`；MySQL 建檢視與程序）、`README.md`（多分頁、匯出、`$EDITOR`、物件樹、補全）、PROGRESS。
  - 依賴：T13-T22。平行：T24、T25（M3 不碰 ui 的任務可以先開工）。
  - 先寫的測試：無新單元測試；跑 TESTS.md 的 M2 tmux 項目與正常路徑 3、4。
  - 完成：`go vet ./...`、`make test` 全綠；`BenchmarkComplete` 數字記進 PROGRESS；核心原則表的 M2 列逐列驗過。

## 里程碑 M3：寫入（預覽、就地編輯）

M3 會真的改資料，屬 risk trigger：開工前把本段與 SPEC R25-R48、ADR-4、ADR-12、ADR-13 再給 security-reviewer 看一次（前置條件那次審查之後改過的地方要標出來），發現與處置照前置條件的格式記進 PROGRESS「安全審查」，沒有未處置的 P0-P2 才開工；revision 3 對 R25-R48 的改動（S1-S5、A）列在 PROGRESS「規格修訂 3」，再審時一併標出；完成後由獨立驗收者驗一次。

- [ ] **T24 sqlparse：`TxControl`、`DMLKind`、`HasWhere`、`SimpleSelect`**
  - 檔案：`sqlparse/` 新檔與測試。
  - 依賴：T2。平行：任何線（可在 M2 期間先做）。
  - 先寫的測試：四個函式的表格測試，含拒絕 `SELECT name AS city FROM hotel`、`SELECT DISTINCT`、JOIN、逗號 FROM、子查詢、CTE。
  - 完成：R29、R37 的解析部分。
- [ ] **T25 db：交易 API、`ApplyTx`、`TableMeta`、`NonTx`、`InTx`**
  - 檔案：`db/db.go`、`exec.go`、`schema.go` 與整合測試。
  - 依賴：T17（db 線串行）。平行：ui 主線（T26 之前的任務）、sqlparse 線。
  - 先寫的測試：BEGIN、UPDATE、ROLLBACK 後值不變（PostgreSQL 為主，MySQL 盡力）；`InTx` 狀態表（含 MySQL 隱式提交與 `SET autocommit=0`）；PostgreSQL 以字串參數寫入 int、numeric、timestamp、jsonb 欄；鎖檢查得到 0 或 2 列時整批回滾；唯讀 session 的 `Begin`、`ApplyTx` 回 `ErrReadOnly`；`TableMeta` 的主鍵、NOT NULL 唯一鍵、產生欄、沒有鍵的表；錯誤已遮蔽；交易中斷（R33）：`Begin`、UPDATE 之後從 pool 對 `ss.connID` 送 `pg_terminate_backend`（MySQL 送 `KILL CONNECTION`，比照既有的 session 重置整合測試），下一次 `Exec` 失敗並回 `ErrSessionReset`（這次會重連），再下一次 `Exec` 與 `Commit` 都不送出、回 `ErrSessionReset`（`connID` 和上一次之後相同，另開連線查目標列沒變），`Rollback` 之後 `Exec` 恢復正常；`ApplyTx` 用測試掛鉤在第 2 步之前殺連線，剩下的語句沒送、表不變、回 `ErrSessionReset`，之後 `Exec` 照常；COMMIT 送出後才斷線回 `ErrCommitUnknown`（注入假連線）。
  - 安全審查補的測試：S1：另一條連線看不到未提交資料的前提下，在 `BEGIN`、UPDATE 之後呼叫 `ApplyTx` 得到 `ErrInTx`，語句沒送，那筆 UPDATE 仍可 ROLLBACK（MySQL 驗 `START TRANSACTION` 沒有隱式提交）；`Begin` 在已有交易時同樣回 `ErrInTx`。S2：用掛鉤讓重連先失敗一次再成功（MySQL 截斷後重連失敗卻回成功的路徑），下一次 `Exec` 回 `ErrSessionReset`，新連線沒收到語句、目標列不變；PostgreSQL `UseDatabase` 在交易期間換連線同樣標記；`s.conn == nil` 時觸發重連的那一句也不送。S4：欄名 `order`、`"UserId"`、含 `"` 與反引號的表各套用成功；套用前改 search_path 仍改到原表或被拒絕（`TableMeta` 解析出 schema）。S5：不測字面值，測 `Stmt.Param` 的 SQL 只含佔位符。
  - 完成：R9（`Begin`、`ApplyTx`）、R33（db 部分，含所有 `s.conn` 換新的路徑）、R45（db 部分，含 `ErrInTx` 與識別字加引號）、R101（交易方法、`TableMeta`）。
- [ ] **T26 寫入預覽**
  - 檔案：`ui/app.go`（`gate()` 第 5-7 關）、`overlay.go`（`ovPreview`）、`hit.go`、`click.go`。
  - 依賴：T3、T7、T18、T24、T25。平行：無（ui 主線串行，其他線此時已完成）。
  - 先寫的測試：完整入口 × 連線（一般、正式、正式加預覽、非正式加預覽、唯讀）矩陣，斷言送出順序：正式庫的 `BEGIN` 與任何非唯讀語句都在確認 y 之後；退回先確認的各種情況（MySQL 含 ALTER、批次含 BEGIN、PostgreSQL 已在交易中、沒有 WHERE、MySQL 有 MyISAM 表、`a.b` 名稱）；等待決定時 Enter、Esc、點外面都 ROLLBACK；400ms 內的 y 無效；逾時用注入時間；session 重置：記錄順序的假 Session 在預覽批次第 2 句回成功且 `SessionReset=true` 時，第 3 句與 `Commit` 的呼叫次數為 0、呼叫了一次 `Rollback`、視窗沒有 COMMIT 鈕、訊息是「交易已由 server 回滾，沒有寫入」，之後一般查詢照常執行，第 2 句改回 `ErrSessionReset` 錯誤時結果相同；`Commit` 回 `ErrCommitUnknown` 時訊息是「無法確認是否已提交」；Ctrl+Q 先 ROLLBACK；預覽執行中按 y 無效、不 ROLLBACK，每次被忽略的 y 讓 400ms 重新起算，執行完後 400ms 內沒有 y 才算數；歷史有 COMMIT／ROLLBACK；COMMIT 後沒有 `loadSchema`；50x14 按鈕列。
  - 完成：R26（全部）、R27、R28、R29-R36、R102（預覽部分）、R104、R105（預覽視窗）。
- [ ] **T27 就地編輯**
  - 檔案：`ui/results.go`、`overlay.go`（`ovEdit`、`ovApply`）、`menu.go`、`hit.go`、`click.go`、`app.go`。
  - 依賴：T18、T24、T25、T26。平行：無（ui 主線串行）。
  - 先寫的測試：TESTS R37-R48 的單元案例；`SELECT 1 … FOR UPDATE` 回 0 或 2 列時整批回滾、暫存保留；字面值顯示時 `'` 正確跳脫；唯讀連線全部擋下；正式庫套用視窗的 400ms 與多擊保護、套用前沒有任何語句送出；暫存修改時 Ctrl+R、換連線、切資料庫、關目前分頁都改開套用視窗；Ctrl+Q 要按兩次；e、F2、Delete、Ctrl+S 加進 R5 鍵表（Ctrl+S）。
  - 安全審查補的測試：在使用者自己的交易中結果不可編輯（R37），套用不送語句；字面值視窗依方言：鍵值 `\' OR 1=1 --` 在 MySQL 與 PostgreSQL 的視窗字串各是單一字面值，歷史記參數化 SQL、不含該值（T27 用上述鍵值）；套用視窗的鍵盤 y 在開啟 400ms 內無效（正式庫與非正式庫都是），被忽略的 y 讓 400ms 重新起算。
  - 完成：R37-R48、R35（套用的參數化歷史部分）、R52（暫存部分）、R102（套用與編輯部分）、R104、R105（套用與編輯視窗）。
- [ ] **T28 M3 收尾與全面驗收**
  - 檔案：`README.md`（預覽、就地編輯、按鍵總表）、PROGRESS。
  - 依賴：全部（含 T29）。平行：無。
  - 先寫的測試：R5 的全域鍵表測試涵蓋總表所有新全域鍵；核心原則表逐列（R1、R2）。
  - 完成：`go vet ./...`、`make test` 全綠；TESTS.md 全部 [x] 或寫明未驗原因；安全檢查（密碼 grep、檔案權限、所有寫入路徑經過 `gate()` 或套用視窗、唯讀連線送不出任何寫入）；獨立驗收者驗過 M3。
- [ ] **T29 README 安全說明（S6、S8、S13）**
  - 檔案：`README.md`（只碰這個檔，不依賴其他任務，可隨時做，T28 之前完成）。
  - 依賴：無（有 T12 的 README 章節時接在後面）。平行：任何線。
  - 先寫的測試：無單元測試；grep 檢查三段說明都在。
  - 完成：README 明寫三件事，合成一個「安全注意事項」段：(1) S6：`buffer.sql`、`tabs.json` 原樣保存編輯區內容，語句裡自己打的密碼也會在裡面；歷史遇到含 `IDENTIFIED`／`PASSWORD` 記號的語句只留標記（R101、R106）。(2) S8：經 PgBouncer transaction pooling 的連線不要開 `read_only`，session 層的 SET 會留給下一個用戶端，dbee 發現旗標被關時會關連線、不重設（R7）。(3) S13：唯讀是 session 變數，session 自己改得回來，只防手誤，真正的邊界是帳號權限，正式環境用唯讀帳號（R11）。MySQL 的 server 端唯讀在真的 MySQL 8 驗過之前不宣稱已驗證。

## 驗證

- [ ] 所有步驟完成
- [ ] `go test ./...` 通過，`go vet ./...` 乾淨，`go.mod` 的 require 清單沒有新增
- [ ] TESTS.md 全部 [x]（或註明未驗證原因）
- [ ] 既有鍵盤與滑鼠測試只有相容性表列出的改動（左欄縮排、確認視窗 y 的注入時間）
- [ ] README 更新

## 備註

- 每個 tmux 實測都把 `XDG_CONFIG_HOME`、`XDG_STATE_HOME` 指到暫存目錄，連線用 `cmd/dbee-testdb`，不碰真實連線檔。
- 依賴總覽：前置條件的安全審查先於 T1；T1 先於所有 ui 任務；T2 先於 T7（`tokens()` 在 `lex.go`）；T6 先於 T7、T10、T16、T18；T7 先於 T10、T21、T22、T26；T13、T16 先於 T14；T16 先於 T19、T20；T18 先於 T22、T26、T27；T24、T25 先於 T26、T27；T26 先於 T27；T29 先於 T28。
- 區域 kind 的名稱、`idx` 意義與優先順序以 SPEC「區域表」為準。
- Batch 完成後用 spec-archive.sh tasks dbee-v0.2 封存。
