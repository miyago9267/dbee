---
spec: dbee-v0.1
batch: 1
created: 2026-11-30
---

# Tasks: dbee v0.1

> Spec: `docs/specs/dbee-v0.1/SPEC.md`
> Batch: 1

## 前置條件

- [x] Go 1.27.4 已裝在 ~/.local/go
- [ ] 確認 spec 已獲 Miyago 核准

## 實作步驟

- [x] P0 骨架：repo、規格、可編譯的套件與介面（本階段）
- [x] P1 config：Load、權限 warning、ImportDbee（TDD）
- [x] P1 sqlparse：Split、StatementAt、IsReadOnly（TDD）
- [x] P1 db：Open、Session、Schema、錯誤遮蔽；整合測試（go-mysql-server、embedded-postgres）
- [x] P2 editor：游標與選取、undo/redo、剪貼簿鍵、註解切換、縮排、chroma 上色、補全視窗（P1 與 P2 平行）
- [x] P3 ui：版面、左欄、結果區、歷史、正式庫確認、剪貼簿、buffer 還原、安裝
- [ ] P3 驗收：verifier 驗收，Miyago 以 shop-testing 實測

## 驗證

- [x] 所有步驟完成（P3 驗收的 verifier 與 shop-testing 實測除外）
- [x] 測試通過（見 TESTS.md）
- [x] 文件更新

## 備註

- P1 與 P2 的邊界是 P0 定下的介面，不要改簽名；需要改就回報。
