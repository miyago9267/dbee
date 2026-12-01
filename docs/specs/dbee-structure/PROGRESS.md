---
spec: dbee-structure
created: 2026-12-01
---

# Progress: dbee 表結構分頁與資料庫收合

> Spec: `docs/specs/dbee-structure/SPEC.md`

## Phase 1: 規格

> Status: completed

- 2026-12-01：寫完 SPEC、TASKS、TESTS；同步 v0.2 規格的相容性說明。尚未實作。

## Phase 2: db 與資料庫收合

> Status: completed

- 對應 TASKS：T1、T2。
- 2026-12-01：T1 完成（`Session.Structure`、`poolRef` 快照、MySQL 與 PostgreSQL 整合測試、種子補索引與外鍵）。T2（資料庫收合）完成。

## Phase 3: 結果區分頁與結構頁

> Status: completed

- 對應 TASKS：T3。
- 2026-12-01：T3 完成（分頁列、結構頁、`openTable`／`tvSwitch`、選單「看結構」）。既有測試除雙擊測試外，另依相容性表（mouse R27）更新 `TestMenuTargets`、`TestMenuTableActions` 的選單項目順序。

## Phase 4: README 與收尾

> Status: completed

- 對應 TASKS：T4。
- 2026-12-01：README 鍵表與滑鼠表已同步；`make test`、`go vet ./...` 全綠。tmux 實測因執行環境不允許常駐程序未做，改以 `View()` 在 100x24 與 50x14 的輸出檢視畫面。
