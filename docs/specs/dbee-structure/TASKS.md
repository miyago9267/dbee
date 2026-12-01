---
spec: dbee-structure
batch: 1
revision: 1
created: 2026-12-01
---

# Tasks: dbee 表結構分頁與資料庫收合

> Spec: `docs/specs/dbee-structure/SPEC.md`
> Batch: 1

## 前置條件

- [ ] Miyago 核准 SPEC.md（產品決策 2026-12-01 已拍板，ADR 為實作自訂，待過目）
- [ ] `make test-short` 在起點是綠的（記下基準）
- [ ] 每步依 TDD：先寫 TESTS.md 對應的失敗測試，再實作；跑 go 前 `unset GOROOT`

驗收記法：每步結尾列出要通過的 R；做完一步就跑 `make test-short`（T1 另跑 `make test` 整合測試），並把 TESTS.md 狀態改成 [x]。

## 實作步驟

- [x] **T1 db：`Structure`**
  - 檔案：`internal/db/db.go`（介面、型別、`poolRef`）、新增 `internal/db/structure.go`、`integration_test.go`、`db_test.go`；ui 測試用的假 Session 補方法。
  - 先寫的測試：整合測試（go-mysql-server、embedded-postgres）建一張有複合主鍵、唯一索引、複合索引、外鍵（含 ON DELETE CASCADE）、預設值、註解的表；斷言三段內容與方言差異；`Structure` 在另一條連線的長查詢（`SELECT SLEEP`／`pg_sleep`）執行中仍能回傳；10 秒逾時（以可注入的逾時值縮短）；錯誤訊息不含密碼；表不存在的錯誤；PostgreSQL 非 public schema 與 `public` 表；MySQL 切 `USE` 後以目前資料庫為範圍；`UseDatabase` 之後（PostgreSQL 換 pool）仍可呼叫；未選資料庫的錯誤。
  - 完成：R24-R30、R32（db 部分）。
  - 實作備註：測試在新增的 `internal/db/structure_test.go`；`make testdb` 種子補了複合索引、唯一索引與外鍵（`cmd/dbee-testdb/main.go`）。go-mysql-server 的 `information_schema.statistics` 不含 PRIMARY 且會替外鍵多建索引，主鍵索引與索引總數的斷言只在 PostgreSQL 做。
- [x] **T2 ui：資料庫收合**
  - 檔案：`internal/ui/tree.go`（`treeRows`、`rowOf`、`totalRows` 略過隱藏列）、`app.go`（`treeCollapsed`、鍵盤 Up／Down 跳過、`openTreeItem`、schemaLoaded／connected 重設）、`click.go`（使用中資料庫列單擊）、`view.go`（符號）、`hit.go`；測試在 `tree_test.go`、`mouse_test.go`。
  - 先寫的測試：Enter 與單擊切換；收合時游標移到資料庫列；Up／Down 跳過；`regions()` 與 `View()` 一致；多擊第二下不切換；非使用中的庫行為不變（`TestDBRowClickSwitchesOnce`）；schema 重載保留／切庫重設；符號；`rowOf` 與滾動 clamp 在收合時正確（沿用 mouse R54 的測試風格）。
  - 完成：R33-R38。
  - 實作備註：`treeCollapsed` 在 `tree.go` 以 `hidden(i)` 一處判斷，`treeRows`、`rowOf`、`tableCols` 與鍵盤 Up／Down 共用；收合切換在 `toggleCollapse()`。測試在 `tree_test.go` 末段。
- [x] **T3 ui：結果區分頁與結構頁**
  - 檔案：新增 `internal/ui/structure.go`（`tableView`、`structView`、載入訊息、畫面、鍵盤、複製）；`app.go`（`openTable`、`structMsg`、`execDoneMsg.previewID`、`key()` 的 s／d）、`view.go`（上框分頁列）、`hit.go`、`click.go`（`regResTab`、結構頁儲存格與表頭）、`menu.go`（「預覽前 100 筆」改開內容頁、新增「看結構」）；測試 `structure_test.go`、既有 `tree_test.go` 的雙擊測試（只改第二下的斷言）。
  - 先寫的測試：Enter／雙擊開結構頁且不 `running`、不動編輯區；選單兩項；單擊維持展開；`s`／`d` 切頁與無分頁列時不動；內容頁首次切到才預覽、已執行中時不標記；快取：切回不重抓（計數 `Structure` 呼叫與 `start` 次數）、重新開表重抓；過期 `structMsg`（開表編號不符）被丟棄；`execDone` 的其他結果使分頁列消失、`previewID` 不符清除；標籤窄版去提示；三段內容、空段「（無）」、c／C／J 內容、Enter 開 `ovCell`、表頭單擊不排序、右鍵只聚焦；錯誤紅字且不含密碼；正式庫連線開結構頁不出確認視窗、預覽仍出。
  - 完成：R1-R23、R31、R32（ui 部分）、R41。
  - 實作備註：`structure.go`（`tableView`、`structView`、`openTable`、`tvSwitch`）；分頁標籤幾何在 `panes.go` 的 `resTabs()`，`regions()` 與上框繪圖共用，`regResTab` 排在 `regDivH` 之前、並列為 `harmful`（連點第二下忽略）。`execDoneMsg.previewID` 比對開表編號；`tableView` 以複製寫入（`App` 是值型別）。測試在 `structure_test.go`，用 `countSess` 計 `Structure` 與 `Exec` 次數。內容頁尚未載入時結果區不接受鍵盤與滑鼠操作（避免動到看不見的舊結果）。
- [x] **T4 README 與收尾**
  - 檔案：`README.md`（鍵表、滑鼠表）、本目錄 PROGRESS.md、TESTS.md 狀態。
  - 先寫的測試：無（文件）；收尾跑 `make test`、`go vet ./...`、tmux 實測（`make testdb`、`XDG_*` 指到暫存目錄）：Enter 開結構、s／d、收合、右鍵選單；安全檢查（`Structure` 沒有字串拼接 SQL、錯誤遮蔽）。
  - 完成：R39、R40，並確認 R1-R41 全數驗過。

## 驗證

- [ ] 所有步驟完成
- [ ] `make test` 通過，`go vet ./...` 乾淨
- [ ] TESTS.md 全部 [x]（或註明未驗證原因）
- [ ] 既有測試只改相容性表允許的四處
- [ ] README 更新

## 備註

- 任務依賴：T3 依賴 T1；T2 與 T1 平行；T3 的 `regions()` 改動與 T2 同檔，先 T2 後 T3。
- v0.2 規格的 T1（分頁結構抽出）要等本批合併後再開工，並帶走 `tableView` 與 `treeCollapsed`（見 v0.2 SPEC 相容性）。
