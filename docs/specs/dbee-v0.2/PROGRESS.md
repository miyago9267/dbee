---
spec: dbee-v0.2
created: 2026-12-01
---

# Progress: dbee v0.2 補短版

> Spec: `docs/specs/dbee-v0.2/SPEC.md`
> 狀態：草稿，待 Miyago 確認

## M1：連線與安全（不寫資料）

> Status: pending

- 目標：分頁結構抽出（單分頁）、`fuzzy.go`、唯讀四層、執行閘門骨架、連線分組與過濾、Ctrl+O 搜尋、`password_cmd`、連線取消、開選單鍵、`row_limit`。
- 對應 TASKS：T1-T12。
- 起跑條件：Miyago 核准 SPEC.md 並回覆未決問題。

## M2：日常（多分頁、匯出、外部編輯器、物件樹、補全）

> Status: pending

- 目標：多分頁行為與 `tabs.json`、串流匯出、`$EDITOR`、物件樹分節與定義視窗、模糊補全與別名。
- 對應 TASKS：T13-T23（T13、T15、T24 可提前在 M1 期間平行做）。

## M3：寫入（預覽、就地編輯）

> Status: pending

- 目標：交易 API、寫入預覽（正式庫先確認再預覽）、就地編輯（改值、刪列）。
- 對應 TASKS：T24-T28。屬 risk trigger：開工前審查計畫，完成後由獨立驗收者驗一次。

---

## 規格階段紀錄（2026-12-01）

- 完成：依 `6ddb5be` 讀過 `internal/{config,db,sqlparse,editor,ui}` 的相關程式，把三份設計稿（連線與安全、結果與資料、編輯與日常）整合成 SPEC.md（R1-R105、ADR-1 至 ADR-18）、TASKS.md（T1-T28、三個里程碑）、TESTS.md。沒有改動任何程式碼，沒有提交。
- 已查證：`IsReadOnly` 對 `FOR UPDATE`、資料修改 CTE、`SELECT … INTO` 都回 false（`writeWords` 含 UPDATE、DELETE、INTO）；`db.Sanitize(msg, config.Connection)` 只從 URL 推密碼；`rowLimit` 是常數 1000、`toolbarFullMin` 是 59；框標題是 `1 連線`、`1 資料庫`、`2 編輯區`、`3 結果`；`fuzzyScore` 在 `overlay.go`；`cmd/dbee-testdb` 的種子表是 `hotel`、`hotel_room`、`orders`。
- 沒查證（推論）：raw mode 會清掉 IXON 讓 Ctrl+S 收得到；tmux 會把 Shift+F10 轉給程式；GMS 沒有 `CREATE FUNCTION`；pgx 以字串參數寫入 int、numeric、timestamp、jsonb 由 server 轉型。這些都排進對應任務的測試或 tmux 實測。

### 三份設計稿的衝突裁決（詳見 SPEC 各 ADR）

1. 正式庫確認與寫入預覽：先確認、再在交易中預覽、最後 COMMIT；正式庫上按 y 前不送任何非唯讀語句（ADR-4）。
2. 就地編輯的套用視窗在正式庫上就是那一次確認，具備同樣保護，不再另跳確認（ADR-13）。
3. 唯讀檢查從 `execute()`＋`start()` 兩處合併成單一 `gate()` 的第 3 關，第二道防線改由 db 層 `ErrReadOnly` 負責（ADR-4、ADR-5）。
4. 補全目錄歸分頁，不是全分頁共用（ADR-9）。
5. 密碼只放 session；新分頁從同連線的現存 session `Clone` 沿用，不做程序層級快取；在使用中連線按 Enter 才重跑（ADR-7）。
6. 「開始另一個連線就取消前一個」改成每個分頁各自計算（ADR-7）。
7. 預覽的 COMMIT／ROLLBACK 與就地編輯套用都不重載 schema（ADR-12）。
8. 錯誤遮蔽收在 db 邊界，UI 不再自己呼叫 `Sanitize`（ADR-8）。
9. `d`、`c` 只在資料庫窗格；連線窗格的可列印鍵一律是過濾（ADR-2）。
10. 選單限定的項目用 Alt+M／Shift+F10 補鍵盤路徑；拿掉分頁選單的「關閉其他分頁」（ADR-1）。
11. 有暫存修改時執行、換連線、切庫、關分頁改開套用視窗，不是直接擋下（ADR-13）。
12. Esc 合成一條鏈，維持既有前三格順序，插入「取消連線」並在最後加「清除過濾」（ADR-3）。
13. 外部編輯器只在目前分頁有工作時拒絕；背景工作照跑，匯出進度改用原子計數器（ADR-14、ADR-15）。
14. `Stream` 在唯讀 session 上也要 `ReadOnlyOK` 與每句後讀回（ADR-5）。
15. `buffer.sql` 離開時仍寫入目前分頁，降回 v0.1 可用（ADR-18）。
16. 新分頁沿用來源分頁的資料庫（ADR-9）。
17. 分頁結構抽出（T1）排在所有 ui 任務之前；左欄縮排改動列進相容性表（ADR-9、ADR-16）。
18. 分頁列放編輯區上框；不加工具列按鈕；節收合只放記憶體；執行中的分頁不能關（ADR-9、ADR-10、ADR-15、ADR-16）。

### 待 Miyago 決定

見 SPEC.md「未決問題」1-5：正式庫兩段式 y、`preview_writes` 預設值、就地編輯不含新增列、唯讀擋 `SET search_path`、短效 token 自動重取。

## Completed Phases

<!-- Phase 完成後用 spec-archive.sh phase <slug> 將 phase block 搬到 archive/ -->
<!-- 這裡只留已封存 phase 的簡要記錄 -->
