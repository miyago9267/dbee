---
spec: dbee-mouse
created: 2026-11-30
---

# Progress: dbee 滑鼠友善

> Spec: `docs/specs/dbee-mouse/SPEC.md`

## Phase 1: 基礎（版面、區域表、多擊、拖曳狀態機）

> Status: completed

- 目標：工具列版面、`regions()`、多擊追蹤、拖曳狀態機、`wheelDelta` 修正、AllMotion。
- 對應 TASKS：T1-T4。
- 起跑條件：Miyago 核准 SPEC.md；另一個修改 `internal/ui`、`internal/sqlparse`、`internal/db` 的 workflow 已合併。

## Phase 2: 窗格與結果區

> Status: completed

- 目標：窗格拖曳與 `ui.json`、左欄單擊／雙擊／展開、結果區選取／捲動／排序。
- 對應 TASKS：T5-T8。

## Phase 3: 選單與彈出視窗

> Status: completed

- 目標：確認視窗按鈕、歷史、儲存格視窗、連線選擇視窗、右鍵選單、工具列功能與 hover。
- 對應 TASKS：T9、T11、T12。

## Phase 4: 編輯區與收尾

> Status: completed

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

## 實作紀錄（2026-11-30，T1-T14 完成）

- T1-T14 已提交（T9 與 T10 的 App 端共用一個 commit，右鍵選單的取消按鈕派發在 T11 commit）；`go vet ./...`、`make test` 全綠；tmux 實測見 TESTS.md 各列狀態。
- 與 v0.1 不同的非鍵盤行為（ADR-8 要求記錄）：結果區點最後一列之下不再選最後一列（R21）；`wheelDelta` 不再把 Wheel Left/Right 當垂直；資料表列前綴為 `+`／`-`；排序後鍵盤 `C`、`J` 的輸出依畫面順序。
- 與 SPEC 的差異：(1) 沒有 `itemAt()`，命中由 `regions()` 走 `treeRows()` 取項目；(2) 右鍵選單的目標快照是 `resultView` 的值複本（`rv := a.res`），不是 `*db.Result` 參照，效果相同；(3) `TestMultiClickCount` 的「中間夾右鍵」改成右鍵點工具列：原本右鍵點在編輯區，現在會開選單，下一個左鍵就落在選單上，驗證的仍是右鍵不影響左鍵計數；(4) 資料表選單「重新載入 schema」完成後狀態列顯示「已重新載入 schema」，因此多了 `App.reload` 旗標；(5) SELECT 範本的欄名與表名都加引號（MySQL 反引號、PostgreSQL 雙引號）。
- R17 欄名截斷已在驗收修正 第 2 輪解決（排序欄加寬 2 欄）。
- 沒有做：R4 在真實終端機（macOS Terminal／iTerm2）手動試 Shift 拖曳；50x14 的連線選擇視窗 tmux 實測；ui.json 為目錄或權限 0000 的啟動測試；縮小視窗（resize-window）後版面的 tmux 實測；R41 長內容的滾輪 tmux 實測（只有單元測試）。
- 安全檢查（T13）：`ui.json` 以 0700 目錄與 0600 暫存檔加 chmod 寫入（tmux 實測 0700／0600）；剪貼簿只有 `tea.SetClipboard` 與編輯器內部 `clip`，程式裡沒有讀系統剪貼簿的路徑；選單「執行選取範圍」、工具列「執行」都走 `execute()`，正式庫的非唯讀語句一律先開確認視窗（tmux 實測選單雙擊不會執行，點「是」才執行）；表格選單「預覽」只送 `SELECT * ... LIMIT 100`，與鍵盤 Enter 相同、不經確認。
- T4 量測：連續 1000 個 motion 的 Update 加 View 約 314ms（每個約 0.31ms）。

## 驗收修正 第 1 輪（2026-11-30）

- P2（medium，成立）：連線進行中改點使用中的連線（左欄單擊或 `ovConns` 選取），原本不遞增 `connSeq`，前一下的 connect 回來照樣成為使用中。已重現（單元測試先失敗）。修法：新增 `App.connWait` 標記進行中的連線，使用中連線被點時呼叫 `dropPendingConnect()` 遞增 `connSeq` 作廢並把狀態列還原為「已連線：<名稱>」；閒置時點使用中連線仍不動 `connSeq`（R5 不變）。測試：`TestClickActiveConnCancelsPendingConnect`、`TestPickActiveConnCancelsPendingConnect`。
- 未做 tmux 重驗：以單元測試用真實 connect 的 msg 驗證順序，未重跑 tmux 兩下連點。

## 驗收修正 第 2 輪（2026-11-30）

已修（每項先寫會失敗的測試）：
1. 斷線後 panic（v0.1 就有）：`session.Schema`、`UseDatabase` 在 `conn == nil`（reconnect 失敗後）改回傳「連線已中斷，請重新連線」，UI 狀態列顯示失敗、程式不結束。測試 `TestNilConnReturnsErrorNotPanic`（`internal/db`）。
2. 右鍵選單上框：`box` 標題為空時不再留兩格空白，上框連續 `─`；其他呼叫者的標題都非空，輸出不變。測試 `TestBoxEmptyTitleHasContinuousTopBorder`。
3. R3：`Update` 處理滑鼠訊息的入口先檢查 `layout()`，視窗小於 50x14 時 click、release、motion、wheel 全部直接忽略，不改任何狀態（原本右鍵會關選單、左鍵會更新 clicks 與 drag）。測試 `TestTooSmallKeepsMenuAndMouseState`：開選單、縮到 49x14 送各種滑鼠事件、放大回來選單仍開著。
4. 狀態列「重新載入 schema…」改為「重新載入 schema」（ADR-9 只允許 `…` 用在規定處）。
5. R17：排序欄放不下「名稱 ^」時顯示寬加 2（`colW`），完整欄名與 `^`／`v` 都看得到；其他欄不變，取消排序恢復原寬。SPEC R17、TESTS R17 已更新。測試 `TestSortedNarrowColumnShowsFullNameAndMarker`；舊的 `TestSortHeaderMarker` 的 `very_long_name` 期望值隨新寬度調整。
6. TESTS.md 17 列 `[ ]` 依驗收者 tmux 證據勾選 14 列；R4、邊界 3（300 欄）、邊界 1（ui.json 目錄與權限 0000）維持 `[ ]` 並寫明原因。

已知限制（這次不修）：
- 220x60、有結果表時，一次灌入 1000 個 motion 事件會積壓 0.8 到 1.9 秒（驗收者量測：工具列掃動 1.9s、編輯區 1.6s、結果區網格 1.4s），原因是 Bubble Tea v2 每次 `Update` 後都會呼叫 `View`。真實滑鼠的事件率跟得上（100x30 下 1000 個約 340ms，單個約 0.3ms），所以不修。

## Completed Phases

<!-- Phase 完成後用 spec-archive.sh phase <slug> 將 phase block 搬到 archive/ -->
<!-- 這裡只留已封存 phase 的簡要記錄 -->
