---
spec: dbee-content-filter
created: 2026-12-01
---

# Progress: dbee 內容頁分頁、排序與篩選

> Spec: `docs/specs/dbee-content-filter/SPEC.md`

## Phase 1: 規格

> Status: in progress

- 2026-12-01：寫完 SPEC、TASKS、TESTS（R1-R44、T0-T11）。同日經主 session 與 plan-critic 審過並依審查紀錄修訂（SPEC「審查紀錄與處置」）。T11 安裝要等獨立驗收。

## Phase 2: db（組句、`CountRows`、整合測試）

> Status: pending

- 對應 TASKS：T0（sqlparse）、T1、T2、T3、T8。

## Phase 3: ui（預設內容頁、輸入列、分頁、排序、右鍵）

> Status: pending

- 對應 TASKS：T4、T5、T6、T7。

## Phase 4: 文件與收尾

> Status: pending

- 對應 TASKS：T9、T10；T11（安裝）要等獨立驗收通過。
- 2026-12-01：實作提交依序是 4e5d129、2810311、ae055cf、3e3e851、941315f、f0af3cb、fa67f15。
- 2026-12-01：獨立驗收 CONFIRMED：`go test -count=1 ./...` 全過，MySQL 和 PG 都在 tmux 手動操作過。
- 2026-12-01：只有自動化測試、沒有手動驗證的項目：R6 的 `?`、R10、R11、R16、R34 的 `\r` 和 NUL、R39。
- 2026-12-01：已知的取捨：條件裡的副作用函式不擋（A4）；MySQL 的 COUNT 每次用專用連線（B5）。
