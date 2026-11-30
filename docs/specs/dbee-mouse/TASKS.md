---
spec: dbee-mouse
batch: 1
revision: 3
created: 2026-11-30
---

# Tasks: dbee 滑鼠友善

> Spec: `docs/specs/dbee-mouse/SPEC.md`
> Batch: 1

## 前置條件

- [x] Miyago 核准 SPEC.md（2026-11-30 Miyago 以選單選定範圍並同意，R5 採不重連）
- [ ] 另一個修改 `internal/ui`、`internal/sqlparse`、`internal/db` 的 workflow 已合併；本批從合併後的 HEAD 開分支
- [ ] `go test ./...` 在起點是綠的（記下基準，之後每步都要維持）
- [ ] 每步依 TDD：先寫 TESTS.md 對應的失敗測試，再實作

驗收記法：每步結尾的「驗收」列出要通過的 TESTS.md 編號；做完一步就跑 `go test ./internal/...` 與（有標 tmux 的）對應實測，並把 TESTS.md 的狀態改成 [x]。

## 實作步驟

- [x] **T1 版面與工具列繪製**：`layout()` 所有矩形 y+1、`bh = h-2`；`View()` 在 y=0 畫工具列（先不接功能，完整／短兩級標籤）；調整 `ui_test.go`（App 層螢幕座標）現有滑鼠測試的 y 座標；`editor` 收的是窗格內相對座標，其測試不改。驗收：R3、R47、R51（畫面部分，門檻 59 欄）、R2（既有測試全綠）。
- [x] **T2 區域表**（`confirmButtons` 併入 T9、`menuRect` 併入 T11：對應元件尚未存在，無從畫出可比對的畫面）：新增 `internal/ui/hit.go`：`region`、`regions()`、`hit()`；共用幾何函式（`toolbarLayout`、`histWindow`、`menuRect`、`confirmButtons`，後者依 ADR-9 以縮減後的實際位置回報）；`resultView.at(x,y)`；`overlay` 的 `ovCell` 捲動 clamp 改到 Update 端可呼叫的純函式。驗收：一致性測試（每個 region 左上角與 `View()` 文字相符）、`hit()` 的 z-order 單元測試。
- [x] **T3 多擊追蹤**（含連線列／資料庫列／工具列執行與歷史的最小派發，供 R53、R56 驗證；完整行為仍歸 T6、T12）：`App.clicks` 與可注入的 `now`；`n` 的計算（`targetKey` 相同才累加，目標改變歸 1，ADR-2）與 R53 的有害目標忽略派發骨架（連線列、資料庫列、工具列執行、確認「是」）；R56 的 guard 骨架（`guard{x,y,until}`、圖層改變偵測、同格吞掉）；表頭每次 press 都當單擊。驗收：R52、R53、R56、R14 的連點部分。
- [x] **T4 拖曳狀態機、滾輪修正、MouseMode**：`App.drag`（idle / editorSel / resizeV / resizeH）取代編輯區 `inside = true` 特例；修 `wheelDelta`（Wheel Left/Right 不再當垂直）；`View` 改 `MouseModeAllMotion`；buttonless motion 只更新 `hover`；Update 開放有 overlay 時的滑鼠事件進入新的路由（先 stub）。量測連續 1000 個 motion 的 Update+View 耗時。驗收：R43、R19（Wheel Left/Right 部分）、R1。
- [ ] **T5 窗格拖曳與 ui.json**：`uiState` 讀寫（ADR-7）、`layout()` 套比例與最小值 clamp、分隔線命中與拖曳（offset 不跳動）、放開時 `saveUICmd`、啟動讀取、視窗縮小自動 clamp 且不覆寫。驗收：R45、R46。
- [ ] **T6 左欄單擊／雙擊／展開**：連線列、資料庫列、資料表列的單擊與雙擊；`treeRows()` 與 `expanded`；`treeList.top` 改以顯示列計，並依 ADR-5 實作 `rowOf`／`itemAt`／`totalRows`／`treeFix`，把 fix（`app.go:179`、`:292`、`:570-574`）、滾輪 clamp（`:471`）、點擊命中、resize、schema 重載五處全部改走同一組換算（這是 `key()` 路徑上的必要改動，ADR-8）；單擊使用中連線列不重連（R5）；左欄滾輪不動游標。先寫 R54 的失敗測試。驗收：R5-R11、R54。
- [ ] **T7 結果區選取與捲動**：`click()` 空白處不選、雙擊開儲存格視窗、`fix()` 拆 `clamp()` / `reveal()`、垂直／Shift／Wheel Left/Right 水平捲動。驗收：R12、R13、R19、R20、R21。
- [ ] **T8 結果區排序**：`order` / `sortCol` / `sortDir`、數字欄判定、穩定排序、NULL 最後、表頭 `^`/`v`、`cell()`/`csv()`/`json()`/`click()` 走 `order`、游標跟著原列。驗收：R14-R18、R22。
- [ ] **T9 彈出視窗滑鼠**：確認視窗按鈕與 `openedAt` 保險；儲存格視窗滾輪與點外關閉；歷史單擊／滾輪／點外關閉；新增 `ovConns` 連線選擇視窗（點使用中連線只關閉）；確認視窗依 ADR-9 重排（按鈕固定在內框最後一行，高度不足先縮提示、空白、語句），`confirmButtons` 以實際位置回報；`insertHistory` 的 `sess == nil` 已有保護，只補 R42 回歸測試。驗收：R36-R38、R40-R42、R48（連線選擇視窗部分）、R55。
- [ ] **T10 編輯區**：`editor` 新增 `PopupRect`、補全單擊與滾輪（在 `editor.mouse` 內）、`SelectWord`、`SelectLine`、`Cut`、`Copy`、`Paste`、`SelectAll`、`HasSelection`、`HasClip`；App 在 `n==2/3` 時呼叫選字／選行。驗收：R39、R43、R44。
- [ ] **T11 右鍵選單**：選單開啟時存目標快照（R57）、`execDone` 換結果時關閉儲存格／表頭選單、`resultView` 索引讀值全面範圍檢查；`internal/ui/menu.go`（元件、定位翻轉、模態鍵盤、hover、暗色項目）；四種目標的選單與動作（ADR-4）；Esc 優先順序；右鍵先聚焦並選取目標；連線選單的「連線」對使用中連線為暗色（R5）。驗收：R23-R35、R57、穿透案例中屬於選單的部分。
- [ ] **T12 工具列功能與 hover**：執行／取消／歷史／連線按鈕的點擊、取消的暗色與可用狀態、hover 反白。驗收：R47-R50。
- [ ] **T13 收尾**：README 補滑鼠操作表與「按住 Shift 拖曳可用終端機原生選字」；跑完 TESTS.md 的 tmux 實測；`go vet ./...`；安全檢查（`ui.json` 權限、剪貼簿只寫不讀、選單動作不繞過正式庫確認）；更新 PROGRESS.md 與 v0.1 SPEC 的 R8 備註（只在合併後由 Miyago 決定要不要動 v0.1 文件）。驗收：R1、R2、R4、全部 tmux 項目。
- [ ] **T14 dbee-testdb 乾淨停止**：`cmd/dbee-testdb` 收到 SIGTERM、SIGHUP 時與 SIGINT 一樣乾淨停掉 embedded-postgres（現況用 `tmux kill-session` 會留下孤兒 postgres 佔住 35432）；啟動時 port 被佔用要給出清楚的錯誤。驗收：對 testdb 送 SIGTERM／SIGHUP 後沒有殘留 postgres；port 被佔時錯誤訊息指出是哪個 port。

## 驗證

- [ ] 所有步驟完成
- [ ] `go test ./...` 通過，`go vet ./...` 乾淨
- [ ] TESTS.md 全部 [x]（或註明未驗證原因）
- [ ] 既有鍵盤測試無修改即通過（R2；只允許 T1 調整滑鼠座標）
- [ ] README 更新

## 備註

- 每個 tmux 實測都要把 `XDG_CONFIG_HOME`、`XDG_STATE_HOME` 指到暫存目錄，連線用 `cmd/dbee-testdb`，不碰真實連線檔。
- 任務有依賴：T2 先於 T4-T12；T3 先於 T6-T12；T8 依賴 T7；T11 依賴 T6、T7、T10；T12 依賴 T9、T11。
- Batch 完成後用 spec-archive.sh tasks dbee-mouse 封存。
