---
spec: dbee-content-filter
batch: 1
revision: 1
created: 2026-12-01
---

# Tasks: dbee 內容頁分頁、排序與篩選

> Spec: `docs/specs/dbee-content-filter/SPEC.md`
> Batch: 1

## 前置條件

- [x] SPEC.md 已審（2026-12-01 主 session 與 plan-critic，處置見 SPEC「審查紀錄與處置」A1-A7、B1-B7）
- [ ] `make test-short` 在起點是綠的（記下基準）
- [ ] 每步依 TDD：先寫 TESTS.md 對應的失敗測試，再實作；跑 go 前 `unset GOROOT`
- [ ] dbee-structure 已合併（本規格建立在它的 `tableView`、`openTable`、`structMsg` 上）

驗收記法：每步結尾列出要通過的 R；做完一步就跑 `make test-short`（db 任務另跑 `make test` 整合測試），並把 TESTS.md 狀態改成 [x]。

## 實作步驟

### sqlparse

- [ ] **T0 fix(sqlparse)：PG 註解詞法與伺服器一致**
  - 依賴：無（獨立 commit，主旨 `fix(sqlparse): PG 註解詞法與伺服器一致`）。
  - 檔案：`internal/sqlparse/lex.go`、`sqlparse_test.go`。
  - 內容：PostgreSQL 詞法把 `\r` 當行註解結束（MySQL 維持只認 `\n`）；`/*!`、`/*+` 在 PostgreSQL 當一般註解（目前 `words()` 一律當程式碼）；PostgreSQL 區塊註解巢狀（`lex.go` 已有 `nested`，確認 `words()` 的 `*/` 略過邏輯不破壞它）。
  - 先寫的測試：TESTS.md「sqlparse 詞法測試」四組；既有測試維持通過。
  - 完成：R34 的詞法部分（審查紀錄 A2、A7）。

### db

- [ ] **T1 db：組句、引號跳脫與唯讀檢查**
  - 依賴：T0。
  - 檔案：新增 `internal/db/filter.go`、`internal/db/filter_test.go`。
  - 內容：`QuoteIdent`、`QuoteTable`、`QuoteLiteral`（MySQL 反引號與單引號、`\` 轉 `\\`；PostgreSQL 雙引號、單引號，含反斜線的值寫成 `E'…'`）、`WrapWhere`（CR 轉 LF、拒 NUL、`WHERE (\n…\n)`）、`PageSQL`（`ORDER BY` 主鍵與排序欄加 tiebreak、`LIMIT size+1 OFFSET`、組完整句後呼叫 `sqlparse.IsReadOnly`）、`EqualCond`（NULL -> `IS NULL`）、`AndCond`（`OR`／`||`／`XOR` 加括號、含註解記號回錯誤）。
  - 先寫的測試：TESTS.md 的 R13、R15、R28-R30、R32-R35、R44（純字串層：表驅動，MySQL 與 PostgreSQL 各一組；`;`、`-- `、`#`、未關的 `/*`、`) INTO OUTFILE`、`FOR UPDATE`、括號不平衡、資料修改 CTE、`\r`、NUL 全部要拒絕；引號含反引號、雙引號、單引號、反斜線、換行的識別字與值）。
  - 完成：R13、R15（SQL 部分）、R28-R30、R32-R35、R44（db 部分）。
- [ ] **T2 db：`CountRows` 與逾時**
  - 依賴：T1（組句與檢查）。
  - 檔案：`internal/db/db.go`（`Session` 介面加 `CountRows`）、新增 `internal/db/count.go`、`internal/db/count_test.go`；`internal/ui/structure_test.go` 的 `countSess` 補方法（只為了編譯，行為留給 T6）。
  - 內容：取 `poolRef` 快照、不取 `s.mu`、10 秒逾時（逾時值可注入縮短）、MySQL 取專用 `db.Conn`、`USE <curDB>` 後再 `COUNT`，用完以 `Raw` 回 `driver.ErrBadConn` 丟掉、錯誤經 `wrap()`／`Sanitize()`。
  - 先寫的測試：整合測試（go-mysql-server、embedded-postgres）在測試內自己建 1000、1001、2500 列的表（照 `structure_test.go` 的 `createStructTables` 做法；`cmd/dbee-testdb` 是 `package main`，`make test` 看不到它的 seed）算出正確總數；帶 WHERE 的總數；`SLEEP`／`pg_sleep` 另一條連線執行中仍在 1 秒內回傳；逾時回含「逾時」的錯誤；MySQL `USE other` 之後查 other 庫、條件含子查詢的未限定表名解析到 `curDB`、用完的專用連線沒有回到池；PostgreSQL 的頁查詢與 `COUNT` 遇到 `1=1; DROP TABLE other` 時 `Exec` 計數為 0 且 `other` 仍在；PostgreSQL `s1.t` 與 `public`；條件不是唯讀（`1=1; DROP …`）時回錯誤且不送出（以計數資料庫查詢數驗）；錯誤不含密碼與 URL。
  - 完成：R9（db 部分）、R10、R33（`COUNT` 部分）、R37（db 部分）。
- [ ] **T3 db：`Exec` 呼叫調整的確認**
  - 依賴：T1。
  - 檔案：`internal/db/integration_test.go`（只加測試，不改 `exec.go`，除非測試證明需要）。
  - 內容：`Exec(ctx, "SELECT … LIMIT 1001 OFFSET 0", 1001)` 的語意驗證，不預期要改 `exec.go`。
  - 先寫的測試：測試內自建的 1000 列表、1001 列表、2500 列表各讀第 1、2、3 頁：`Truncated` 為 false；第 1001 筆存在與否正確；MySQL 讀完整頁後 `SessionReset` 為 false（`Exec` 沒走 `recoverConn()`）；PostgreSQL 走 cursor 路徑同樣不截斷。
  - 完成：R4、R5（db 部分）。若測試顯示 `Exec` 需要改，停下來回報，不自行改 `exec.go`。

### ui

- [x] **T4 ui：開表預設內容頁、取結構後送第 1 頁、`startID` 調整**
  - 依賴：T1、T2、T3。
  - 檔案：`internal/ui/app.go`（`openTreeItem`、`previewTable`、`startID` 加 `limit` 與是否寫歷史、`execDone` 改比對 `qid` 並截掉第 `pageSize+1` 筆）、`internal/ui/structure.go`（`tableView` 新欄位、`openTable`、`structLoaded` 回來後送頁查詢、快取結構與主鍵）、`internal/ui/menu.go`（「預覽前 100 筆」改名「開啟內容」）。
  - 另含：`CountRows` 接線（開表與頁查詢成功後送出）、`countMsg`、`cid`、`req`（送出但尚未成功的狀態，成功才併回已套用狀態）、「沒有主鍵」提示附加在每次頁查詢完成後的狀態列、「看結構」後按 `d` 的三種結構狀態。
  - 先寫的測試：TESTS.md R1-R5、R9、R11、R13、R14、R36、R38、R39、R41、R42、R26（開表遇到執行中）。
  - 完成：R1-R5、R9、R11、R13、R14、R26（開表）、R36、R38（重設與保留）、R39、R41、R42。
- [x] **T5 允許改動的既有測試（先於 T4 的實作完成前列出，隨 T4 修改）**
  - 依賴：T4。
  - 檔案與函式（用 `grep -rn 'LIMIT 100\|預覽前\|enterTable\|pageStruct' internal` 查齊，全部列在這裡；清單外的既有測試一律不准改）：
    - `internal/ui/menu_test.go`：`TestMenuTargets`（標籤字串 `預覽前 100 筆` 改 `開啟內容`）；`TestMenuTableActions`（同標籤，並確認第一項開內容頁、第二項開結構頁；第 302 行 `SELECT `id`, `total` FROM `orders` LIMIT 100` 是編輯區範本，不改）。
    - `internal/ui/tree_test.go`：`TestTableDoubleClickOpensStructureWithoutTouchingEditor`（第二下改成開內容頁，且需要隨之改名為 `TestTableDoubleClickOpensContent…`，名稱以實作時 `grep` 為準）。
    - `internal/ui/structure_test.go`：`TestEnterOpensStructureTab`（Enter 改開內容頁）；`enterTable` helper 的用途改成「Enter 後再按 s」或另建 `enterTableStruct`；用到 `enterTable` 的 `TestTabsSwitchAndCache`、`TestPreviewWhileRunningKeepsPage`、`TestStaleStructMsgDropped`、`TestOtherResultsClearTabs`、`TestProdStructureNoConfirmButPreviewGated`、`TestSchemaReloadKeepsOrClearsTab`、`TestStructErrorRedAndMasked`（起點由結構頁改內容頁，斷言的是結構頁與快取行為，只調整起點與計數）；`TestOtherResultsClearTabs` 的 `previewID: a.tv.id + 9` 改成 `qid` 語意。
    - 任何斷言 `LIMIT 100` 的測試：目前 `grep` 只有 `menu_test.go:302`（範本，不改）；`structure_test.go` 的 `countSess` 用 `execs` 計數、不斷言 SQL 文字，但 `TestTabsSwitchAndCache` 預期預覽 `Exec` 恰好一次，需改為「取結構後一次頁查詢」。
    - `TestMenuTableActions` 另有一處：點「開啟內容」後立刻斷言 `!b.running`，R3 讓第一個動作改成取結構，`running` 要到 `structMsg` 之後才為 true，這個斷言要隨之調整。
    - 預期不用改、但要跑過確認，真的受影響才改且要在 PROGRESS 記一筆：`structure_test.go` 的 `TestTabClickAndRegions`（內容頁加了輸入列與頁碼區，上框與 `regions()` 斷言可能受影響）、`TestTabsNarrowDropHints`、其餘 `structApp` 建 `tableView` 字面值的測試（新欄位零值，`pageNo` 為 0 時視同 1）。已查過 `ui_test.go` 的 `connect`、`TestHistoryWrittenAndSearchable`、`popup_test.go` 的 `TestConnPickerKeyboard` 與 `mouse_test.go`、`tree_test.go` 其他的 `key("enter")` 都不是對資料表列按 Enter，不在名單。
    - `internal/ui/structure_test.go` 的 `countSess` helper：補 `CountRows`，並記錄收到的 SQL 與 `Exec` 的 limit（既有 helper 的改動，列入名單）。
    - 只改斷言、不改測試意圖；不刪測試。
  - 完成：TESTS.md R40 的列名核對，且除以上之外的既有測試無修改即通過。
- [x] **T6 ui：篩選輸入列、右鍵「篩選等於此值」與「清除篩選」**
  - 依賴：T4。
  - 檔案：新增 `internal/ui/input.go`（單行輸入元件：游標、Home／End、Backspace、Delete、Ctrl+U、貼上、寬字元）、`internal/ui/filter.go`（套用、清除、Tab 補全、合併條件）、`internal/ui/panes.go`（輸入列與頁碼幾何）、`internal/ui/hit.go`、`click.go`（`regResBar`、`regResPage`）、`internal/ui/view.go`（繪圖）、`internal/ui/menu.go`（右鍵項目）、`internal/ui/app.go`（`/` 與輸入列焦點的按鍵路由、Esc 順序）。
  - 先寫的測試：TESTS.md R18-R25、R27-R31、R33（ui 端不送出）、R37、R44（ui 端）。
  - 完成：R18-R25、R27-R31、R33、R37、R44（依賴 T4 的 `cid` 與 `req`）。
- [x] **T7 ui：分頁與資料庫端排序**
  - 依賴：T4、T6（輸入列佔掉一列，結果區高度先定）。
  - 檔案：`internal/ui/structure.go`／新增 `internal/ui/paging.go`（`tvPage`、`tvSort`）、`click.go`（表頭單擊分流：開表內容頁走 `tvSort`、其他走 `resultView.sortBy`）、`view.go`（`◀ 第 N/總頁 ▶`）、`app.go`（`[`、`]`、`structLoaded` 後的主鍵取出、`countMsg`）。
  - 只做頁碼顯示、翻頁與排序；`CountRows` 接線與 `cid` 已在 T4。
  - 先寫的測試：TESTS.md R6-R8、R12、R15-R17、R26（翻頁與排序）、R43。
  - 完成：R6-R8、R12、R15-R17、R26、R43。
- [ ] **T8 dbee-testdb seed**
  - 依賴：無（可與 T1 平行）。
  - 檔案：`cmd/dbee-testdb/main.go`。
  - 內容：MySQL 與 PostgreSQL 都新增三張表：`rows_1000`（剛好 1000 列）、`rows_1001`（1001 列）、`rows_2500`（2500 列），欄位 `id INT PRIMARY KEY, label VARCHAR(50)`，用批次 `INSERT`（沿用 `orders` 的灌法）。
  - 先寫的測試：`cmd/dbee-testdb` 目前沒有測試，`make test` 也不會跑到它；驗收走 tmux 實測（TESTS.md 清單第 1-3 項：`rows_2500` 3 頁、`rows_1000` 1 頁、`rows_1001` 2 頁），MySQL 與 PostgreSQL 各一次。
  - 完成：R40（seed 部分）。
- [x] **T9 文件同步**
  - 依賴：T4 之後即可寫；與 T6、T7 平行。
  - 檔案：`docs/specs/dbee-structure/SPEC.md`、`TESTS.md`（每個「Enter／雙擊一律先開結構」的條目後加一行「已被 `dbee-content-filter` 取代」）；`docs/specs/dbee-v0.2/SPEC.md` 與 `TASKS.md`（T1 搬移註記補上篩選文字、頁碼、排序狀態；「可調上限」與 `pageSize` 的關係，選沿用）；`README.md`（左欄 Enter（資料表）、結果區新增 `/`、`[`、`]`、輸入列、`◀ ▶`、`✗`、右鍵「開啟內容」「篩選等於此值」「清除篩選」，開表說明與「每次最多顯示 1000 筆」改為每頁）。
  - 進度：dbee-structure 的 SPEC／TESTS 加註與 dbee-v0.2 的 SPEC／TASKS 註記已在寫規格時（2026-12-01）完成；README 要等 T4-T7 實作完才改（避免文件先於行為）。
  - 完成：R40（文件部分）。
- [x] **T10 收尾驗證**
  - 依賴：T1-T9。
  - 內容：`make test`、`go vet ./...`、tmux 實測（見 TESTS.md 清單，`make testdb`、`XDG_*` 指到暫存目錄）；安全檢查（組句只有 `db/filter.go` 一處、沒有別的路徑把輸入列文字拼進 SQL；`grep` 掃描 `startID` 呼叫點）；TESTS.md 全部 [x]。
  - 完成：R1-R41 全數驗過。手動試跑由獨立驗收代做（2026-12-01 CONFIRMED）。
- [x] **T11 安裝 `~/.local/bin/dbee`**
  - 依賴：T10，**且獨立驗收（fresh verifier 加 Miyago 實測）通過後才做**；驗收沒過、沒被要求就不做。
  - 內容：`make install`（先看 Makefile 的 `install` 目標確實裝到 `~/.local/bin/dbee`），裝之前保留舊版為 `dbee.prev`，裝完確認可執行。
  - 完成：`~/.local/bin/dbee` 為新版；舊版可回退（先保留一份 `dbee.prev`）。

## 驗證

- [ ] 所有步驟完成（T11 視獨立驗收結果）
- [ ] `make test` 通過，`go vet ./...` 乾淨
- [ ] TESTS.md 全部 [x]（或註明未驗證原因）
- [ ] 既有測試只改 T5 名單
- [ ] README、dbee-structure、dbee-v0.2 文件同步

## 備註

- 任務依賴：T1 -> T2、T3；T1-T3 -> T4 -> T5、T6；T6 -> T7；T8 可早做；T9 在 T4 之後；T10 收尾；T11 最後。
- T4、T6、T7 都動 `app.go`、`click.go`、`hit.go`，不平行。
- v0.2 的 T1（分頁結構抽出）要帶走的 `tableView` 現在多了篩選文字、頁碼、排序與總數狀態，見 v0.2 TASKS 與 SPEC 註記。
