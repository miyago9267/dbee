---
spec: dbee-mouse
created: 2026-11-30
---

# Progress: dbee 滑鼠友善

> Spec: `docs/specs/dbee-mouse/SPEC.md`

## Phase 1: 基礎（版面、區域表、多擊、拖曳狀態機）

> Status: not-started

- 目標：工具列版面、`regions()`、多擊追蹤、拖曳狀態機、`wheelDelta` 修正、AllMotion。
- 對應 TASKS：T1-T4。
- 起跑條件：Miyago 核准 SPEC.md；另一個修改 `internal/ui`、`internal/sqlparse`、`internal/db` 的 workflow 已合併。

## Phase 2: 窗格與結果區

> Status: not-started

- 目標：窗格拖曳與 `ui.json`、左欄單擊／雙擊／展開、結果區選取／捲動／排序。
- 對應 TASKS：T5-T8。

## Phase 3: 選單與彈出視窗

> Status: not-started

- 目標：確認視窗按鈕、歷史、儲存格視窗、連線選擇視窗、右鍵選單、工具列功能與 hover。
- 對應 TASKS：T9、T11、T12。

## Phase 4: 編輯區與收尾

> Status: not-started

- 目標：補全點選、雙擊選字、三擊選行、README、tmux 實測。
- 對應 TASKS：T10、T13。

---

## 規格階段紀錄（2026-11-30）

- 完成：讀過 `internal/ui`、`internal/editor` 現有滑鼠處理與版面計算，寫出 SPEC.md（R1-R53、ADR-1 至 ADR-8）、TASKS.md（T1-T13）、TESTS.md。沒有改動任何 code，沒有 commit。
- 已查證：Bubble Tea v2.2.0 有 `MouseModeNone/CellMotion/AllMotion` 與 Wheel Up/Down/Left/Right；bubblezone v2 README 稱支援 Bubble Tea v2，但自己建議改用 bloom 並警告 lipgloss v2 compositor 相容性（go.mod 抓取 404，未實際引入驗證）。
- 待 Miyago 決定／確認：
  1. ADR-1 偏離「View 產生區域表」的建議，改成 View 與 Update 都呼叫同一個純函式，理由見 SPEC。
  2. 三擊選整行不含換行字元（VSCode 含換行）。
  3. 複製全部（CSV／JSON）改依排序後的畫面順序。
  4. 資料庫列、欄位列沒有右鍵選單。
  5. 資料表雙擊後維持第一下造成的展開狀態。
  6. 單擊使用中的連線不重連（R5）；若要「點了就重連」會中斷交易，需你決定。

## 規格修訂 2（2026-11-30，依審查意見）

- 已處理：(1) ADR-5 寫明項目索引到顯示列的換算（`rowOf`／`itemAt`／`totalRows`／`treeFix`）與五處共用，ADR-8 列為 `key()` 路徑必要改動，新增 R54；(2) 新增 ADR-9，確認視窗按鈕固定在內框最後一行、小視窗先縮提示／空白／語句，新增 R55；(3) R52／R53／ADR-2：多擊只在同一目標累加、目標改變歸 1，只忽略有害目標（連線、切庫、執行、確認「是」），表頭連點照常循環；(4) R5 使用中連線不重連，選單與 `ovConns` 一致；(5) P3：移除 `insertHistory` 的「現有 bug」說法、R51 門檻改 59、T1 不改 editor 測試、端到端案例 3 改斷言「沒有執行」、R47 不引入 `x/text`。
- 沒有不同意的項目。

## 規格修訂 3（2026-11-30，審查 Blocker）

- 新增 R56（連點穿透 guard）、R57（選單快照與範圍檢查），改寫 ADR-2、R52、R53、ADR-4；TESTS 新增六個穿透案例與 R57 案例；TASKS 新增 T14；SPEC status 改 approved（Miyago 2026-11-30 以選單同意，R5 採不重連）。

## T4 量測（2026-11-30）

- `TestMotionThroughput`（`internal/ui/mouse_test.go`）：160x45、連續 1000 個無按鍵 motion，每個都 `Update` 加 `View`，總耗時約 314ms（每個約 0.31ms），遠低於可感門檻（單格 16ms）。實際在 tmux 的終端機繪圖不含在內。
- T4 的 `App.drag` 目前只有 idle 與 editor 兩個狀態；resizeV／resizeH 在 T5 加入（沒有分隔線處理就沒有用到的狀態）。
- 工具列「執行」「歷史」的點擊與連線列、資料庫列的單擊／切庫，為了驗 R53、R56 已在 T3 做最小派發；`ui_test.go` 原本沒有 App 層滑鼠測試，所以 T1 沒有座標需要調整。

## Completed Phases

<!-- Phase 完成後用 spec-archive.sh phase <slug> 將 phase block 搬到 archive/ -->
<!-- 這裡只留已封存 phase 的簡要記錄 -->
