---
spec: dbee-v0.1
created: 2026-11-30
---

# Progress: dbee v0.1

> Spec: `docs/specs/dbee-v0.1/SPEC.md`

## Phase 0: 骨架

> Status: completed

- 目標：工具鏈、repo、規格、可編譯的套件骨架
- Batch 1: Go 1.27.4、Bubble Tea v2.2.0

## Phase 1: config、db、sqlparse

> Status: completed

- 目標：純邏輯與資料層，含整合測試

## Phase 2: editor

> Status: completed

- 目標：編輯器元件、上色、補全（與 P1 平行）

## Phase 3: ui 整合

> Status: in-progress

- 目標：整合、驗收、shop-testing 實測
- 完成：ui（版面、左欄、結果區、執行與取消、正式庫確認、歷史、buffer、匯入、補全）、cmd/dbee、cmd/dbee-testdb、ui 測試、tmux 實測、make install
- 驗收修正（第 1 輪）：截斷造成 session 重置時批次中止；零欄位結果不再 panic；PG URL 解析失敗只顯示固定訊息；補全開著時失焦會關閉補全，Esc 可取消查詢
- 日常使用修正：Ctrl+R 在兩句之間挑行距近的一句；PostgreSQL 改用 cursor 抓取並以 pg_cancel_backend 取消，截斷與取消都不再重置 session（交易內取消後提示 ROLLBACK）；Ctrl+P 歷史插在游標語句之後；窗格標題改為 1/1/2/3；Ctrl+/ 照 VSCode；權限 warning 縮短
- 驗收修正（第 2 輪）：未連線按 Ctrl+P 插入歷史不再 panic（無連線時以 MySQL 方言切語句）；PostgreSQL cursor 外包的交易改為一般 BEGIN，不再唯讀，nextval、setval、SELECT FOR UPDATE 恢復可用
- 待做：第 3 輪驗收；Miyago 以 shop-testing 做第一次正式啟動與實測

---

## Completed Phases

<!-- Phase 完成後用 spec-archive.sh phase <slug> 將 phase block 搬到 archive/ -->
