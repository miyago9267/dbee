---
id: spec-dbee-mouse
title: dbee 滑鼠友善
status: approved
created: 2026-11-30
updated: 2026-11-30
revision: 3
author: Miyago
tags: [go, bubbletea, tui, mouse]
priority: medium
---

# dbee 滑鼠友善

## Background

v0.1 的滑鼠只做到「點窗格聚焦、滾輪捲動、編輯區點擊定位與拖曳選取」（v0.1 R8）。左欄的點擊只移動游標、不會連線；結果區點了只選儲存格；沒有右鍵、沒有工具列，彈出視窗完全不接滑鼠（`Update` 在有 overlay 時直接丟掉所有滑鼠事件）。Miyago 要的是不碰鍵盤也能完成「連線 -> 看表 -> 預覽 -> 排序 -> 複製」。

成功標準：下面 R1-R57 全部能用 TESTS.md 指定的方式驗過；既有鍵盤操作一個都沒變。

本規格依據 2026-11-30 讀過的現況（只讀 code，未動）：

- `internal/ui/view.go`：`View()` 是 value receiver，已設 `MouseMode = tea.MouseModeCellMotion`；版面 `layout()` 在 `app.go`，四個矩形，左欄寬 `min(max(w/4,26),40)`，編輯區高 `min(max(bh*2/5,5),bh-5)`，`bh = h-1`（只扣狀態列），最小 50x14；左欄的 `a.tree` 是「資料庫／資料表」項目清單，`treeList.cur` 是項目索引，`list.fix` 直接拿它跟 `top` 比。
- `internal/ui/app.go`：`Update` 在 `a.ov.kind != ovNone` 時整個丟掉滑鼠事件；`mouse()` 依 `layout()` 逐窗格判斷，點擊只在 press 處理；編輯區拖曳時用 `inside = true` 強制轉送（移出編輯區也持續）。`wheelDelta` 把 `MouseWheelLeft/Right` 當成「向下 +3」，是現有錯誤，本規格要修。
- `internal/editor/keys.go`：`Model.Update` 接 `tea.Mouse*Msg`，座標需已換算成相對編輯器左上角；`mouse()` 只處理左鍵 press/motion/release 與四向滾輪；`dragging` 是編輯器內部狀態。補全視窗的矩形只在 `overlayPopup` 內算，且由 `idx` 決定視窗起點。`m.clip` 是編輯器私有剪貼簿，`copy` 同時呼叫 `tea.SetClipboard`；沒有選取時複製的是整行。
- `internal/ui/results.go`：`resultView` 的 `fix()` 把 `leftCol` 綁在游標欄 `cc` 上（`leftCol <= cc`），所以水平捲動目前一定跟著游標；`click()` 點到最後一列以下會選最後一列。
- `internal/ui/overlay.go`：`render` 是指標 receiver，但 `View` 是 value receiver，所以 `ovCell` 對 `o.top` 的 clamp 發生在 View 的副本上，不會回到 model。歷史清單的視窗起點由 `hcur` 推出（`top = max(hcur-(ih-2), 0)`）。
- `internal/db`：`Result.Rows` 是 `[][]*string`，沒有欄位型別；`Schema.Tables` 是 `table -> columns`，左欄展開欄位的資料已經有。
- Bubble Tea v2.2.0：`tea.Mouse{X, Y, Button, Mod}`，座標 0 起算；有 `MouseModeNone / CellMotion / AllMotion`；滑鼠訊息有 Click、Release、Motion、Wheel 四種，Wheel 有 Up/Down/Left/Right。

## Requirements (EARS)

「點擊」一律指左鍵 press，除非另外說明。座標以 0 起算（tmux 的 SGR 序列是 1 起算，見 TESTS.md）。

### 全域

- **R1**: The system shall 一律啟用滑鼠，不提供切換鍵或設定。
- **R2**: The system shall 讓所有 v0.1 既有鍵盤操作的行為與按鍵都不變。
- **R3**: If 視窗小於 50x14, then the system shall 照舊顯示「視窗太小，請放大到至少 50x14」且不處理滑鼠事件。
- **R4**: When 使用者按住 Shift 拖曳, the system shall 不介入（由終端機做原生選字）；README shall 說明這個用法。

### 左欄

- **R5**: When 單擊連線列, the system shall 移動連線游標並聚焦左欄；If 該列不是使用中的連線, then the system shall 連線並設為使用中（等同在該列按 Enter）；If 該列已是使用中的連線, then the system shall 只移動游標與聚焦、不重連（不關閉現有 session，進行中的交易與 SET 不會遺失）。鍵盤 Enter 維持 v0.1 行為（會重連）。右鍵選單「連線」與連線選擇視窗（`ovConns`）的單擊同樣不重連使用中的連線：選單把「連線」顯示為暗色，`ovConns` 點使用中那列只關閉視窗。
- **R6**: When 單擊資料庫列, the system shall 移動游標並切換到該資料庫（等同 Enter；已是目前資料庫則不動作）。
- **R7**: When 單擊資料表列, the system shall 移動游標、選取該表，並切換展開／收合其欄位列。
- **R8**: When 雙擊資料表列, the system shall 執行 `SELECT * FROM <表> LIMIT 100`，且不改動編輯區；雙擊的第二下 shall 不再切換展開狀態。
- **R9**: While 資料表處於展開狀態, the system shall 在該表下方以暗色縮排顯示其欄位；欄位列只供顯示，不可被鍵盤游標選到，點擊欄位列只聚焦左欄。
- **R10**: When 滾輪在左欄的連線或資料庫窗格, the system shall 捲動該窗格；捲動不改變游標；資料庫窗格的捲動上限以「顯示列總數（含展開的欄位列）」計，可捲到最後一個顯示列且不超過。
- **R11**: When 連線列或資料庫列被多擊（同一目標的第二下以後）, the system shall 不重複連線或重複切換。
- **R54**: While 資料庫窗格有展開的資料表, the system shall 讓鍵盤 ↑、↓、窗格縮放、schema 重載後，游標所在的顯示列始終落在 `treeRows()` 的可見視窗內（即使游標上方展開的欄位數大於窗格高度）。

### 結果區

- **R12**: When 單擊儲存格, the system shall 聚焦結果區並選中該格。
- **R13**: When 雙擊儲存格, the system shall 開啟儲存格內容視窗（等同選中後按 Enter）。
- **R14**: When 單擊表頭（每一次 press 都算一次單擊，連點也一格一格前進）, the system shall 對目前已抓到的列循環排序：升冪 -> 降冪 -> 原順序；換點別欄時從升冪開始。
- **R15**: While 某欄的值（排除 NULL）全部符合數字格式, the system shall 以數值大小比較該欄；否則以字串（byte 序）比較。
- **R16**: The system shall 讓 NULL 在升冪與降冪都排最後，且相同鍵值保持原順序（穩定排序）。
- **R17**: While 某欄有排序, the system shall 在表頭名稱後以 ASCII `^`（升冪）或 `v`（降冪）標示，且排序欄放不下「名稱 ^」時，該欄寬度加 2 欄，讓完整欄名與標示都看得到；其他欄寬不變，取消排序即恢復原寬。
- **R18**: While 結果有排序, the system shall 讓儲存格選取、複製全部（CSV／JSON）、複製整列都依畫面上的順序。
- **R19**: When 滾輪在結果區, the system shall 垂直捲動；When Shift+滾輪或 `MouseWheelLeft/Right`, the system shall 水平捲動（每個刻度一欄）。
- **R20**: When 以滾輪捲動結果區, the system shall 不移動選取的儲存格，也不因此被拉回游標位置；When 之後用鍵盤移動游標, the system shall 捲回讓游標可見。
- **R21**: When 單擊結果區沒有資料的空白處（最後一列之下、最後一欄之右）, the system shall 不改變選取。
- **R22**: The system shall 不改動 `db.Result` 的資料，只改顯示順序。

### 右鍵選單

- **R23**: When 右鍵點擊儲存格、資料表列、連線列或編輯區, the system shall 在點擊位置彈出對應選單（右側或下方放不下時翻到另一側、再 clamp 在畫面內）。
- **R24**: When 右鍵點擊結果表頭, the system shall 彈出只含「複製欄名、複製全部（CSV）、複製全部（JSON）」的選單。
- **R25**: When 右鍵點擊資料庫列、欄位列、文字結果、空白處, the system shall 只聚焦該窗格、不彈選單。
- **R26**: The system shall 在儲存格選單提供：複製值、複製整列（JSON）、複製欄名、複製全部（CSV）、複製全部（JSON）。
- **R27**: The system shall 在資料表選單提供：預覽前 100 筆、複製表名、在編輯區插入 SELECT 範本、重新載入 schema。
- **R28**: The system shall 在連線選單提供：連線、複製名稱。
- **R29**: The system shall 在編輯區選單提供：剪下、複製、貼上、全選、執行選取範圍。
- **R30**: While 編輯區沒有選取, the system shall 把「執行選取範圍」顯示為暗色且點了無效；While 編輯器內部剪貼簿為空, the system shall 同樣處理「貼上」。
- **R31**: When 右鍵點擊編輯區, the system shall 聚焦編輯區且保留現有選取與游標。
- **R32**: When 點選單項目, the system shall 執行該動作並關閉選單；When 點選單外, the system shall 只關閉選單、不穿透到下方元件。
- **R33**: While 選單開啟, the system shall 讓 ↑、↓ 移動（跳過暗色項目）、Enter 執行、Esc 關閉；其他按鍵（Ctrl+Q 除外）shall 被吞掉、不漏到下層。
- **R34**: While 選單開啟, the system shall 讓滑鼠移到項目上時高亮該項（終端機有送 motion 時）。
- **R35**: When 開啟選單時又有補全視窗開著, the system shall 先關補全視窗；Esc 優先順序 shall 為：選單 -> 補全 -> 取消執行中查詢 -> 關浮窗。

### 彈出視窗

- **R36**: The system shall 在正式庫確認視窗畫出 `[ 是 (y) ]` 與 `[ 否 ]` 兩個按鈕，沒有預設焦點，鍵盤行為不變（只有 y 執行，其餘任何鍵——含 Enter——取消）；按鈕固定畫在方框內框的最後一行，高度不足時 shall 先縮減提示行、空白行與語句清單，按鈕列任何尺寸下（視窗下限 50x14、待確認 1 至 5 句以上）都不被裁掉。
- **R37**: When 單擊 `[ 是 (y) ]`, the system shall 執行待確認語句；When 單擊 `[ 否 ]` 或視窗外, the system shall 取消並顯示「已取消執行」。
- **R38**: If 確認視窗開啟不到 400ms, or 該次點擊是多擊序列的一部分, then the system shall 忽略對 `[ 是 (y) ]` 的點擊。
- **R39**: When 單擊補全候選, the system shall 接受該候選；When 滾輪在補全視窗上, the system shall 每刻度移動一個候選（視窗隨之捲動）。
- **R40**: When 單擊歷史清單某列, the system shall 選取並放回編輯區（等同 Enter）、聚焦編輯區並關閉；When 滾輪, the system shall 每刻度移動三列；When 點歷史視窗外, the system shall 關閉。
- **R41**: When 滾輪在儲存格內容視窗上, the system shall 捲動內容（捲動量在 Update 端 clamp）；When 點視窗外, the system shall 關閉。
- **R42**: When 沒有連線時按歷史且編輯區有內容並放回, the system shall 不 panic（`insertHistory` 已有 `a.sess != nil` 保護、沒有連線時用 MySQL 方言；本條只保留回歸測試）。
- **R56**: When 左鍵 press 讓圖層改變, the system shall 記下 guard = {x, y, until = now + 400ms}；While guard 有效, the system shall 把同一格（x、y 完全相同）的左鍵 press 整個吞掉：不觸發任何動作、不關閉剛開的視窗、不計入多擊。「圖層改變」包括：開啟或關閉選單、彈出視窗（確認、儲存格、歷史）、連線選擇視窗；觸發連線、切換資料庫、執行；讓指標底下的內容換掉（schema 重載、tree 重建）。`now` shall 可在測試注入（同 R52）。
- **R57**: When 開啟右鍵選單, the system shall 在開啟當下存一份目標快照（儲存格值與是否為 NULL、整列的值、欄名、「複製全部」用的 `Result` 物件參照），動作執行時 shall 只用快照；While 選單開著且 `execDone` 換掉結果, the system shall 關閉以儲存格或表頭為目標的選單；results 所有用索引讀值的地方 shall 做範圍檢查（列、欄超出時回傳空值而非 panic）。
- **R55**: When 在 50x14 顯示正式庫確認視窗, the system shall 讓 `hit()` 在 `[ 是 (y) ]`、`[ 否 ]` 的實際（裁切後）座標回傳 `regConfirmYes`、`regConfirmNo`。

### 編輯區

- **R43**: The system shall 保留現有的點擊定位與拖曳選取（含移出編輯區後持續）。
- **R44**: When 雙擊編輯區, the system shall 選取游標所在的一個字（依 `wordClass`）；When 三擊, the system shall 選取整行（不含換行）。

### 窗格尺寸

- **R45**: When 拖曳左欄與右側之間的垂直分隔線或編輯區與結果區之間的水平分隔線, the system shall 即時調整尺寸，並套用最小尺寸：左欄寬 >= 20、右側寬 >= 30、編輯區與結果區各 >= 5 列。
- **R46**: When 拖曳放開, the system shall 把比例存進 `ui.json`；When 下次啟動, the system shall 還原；While 視窗太小放不下, the system shall 自動縮到最小尺寸以內，且不覆寫已存的比例。

### 工具列

- **R47**: The system shall 在最上面一行畫工具列：`[ 執行 Ctrl+R ] [ 取消 Esc ] [ 歷史 Ctrl+P ] [ 連線: <名稱> ]`，只用 ASCII 與中文。
- **R48**: When 單擊執行、歷史, the system shall 等同 Ctrl+R、Ctrl+P；When 單擊連線, the system shall 開啟連線選擇視窗，該視窗可單擊連線（等同左欄單擊）、可用 ↑↓ Enter Esc、點外面關閉。
- **R49**: While 沒有查詢在執行, the system shall 把取消顯示為暗色且點了無效；While 查詢執行中, the system shall 讓單擊取消等同 Esc。
- **R50**: While 滑鼠停在可用按鈕上且終端機有送 motion, the system shall 以反白顯示該按鈕（hover）；終端機不送 motion 時 shall 沒有 hover 但功能完整。
- **R51**: While 終端機寬度不足以放完整標籤, the system shall 退化為不含快捷鍵提示的短標籤 `[ 執行 ] [ 取消 ] [ 歷史 ] [ 連線 ]`；完整版至少需要 59 欄（前三顆按鈕與空白共 45 欄，加連線按鈕 `[ 連線: ` 8 欄、名稱至少 4 欄、` ]` 2 欄 = 14 欄），少於 59 欄用短版。

### 多擊

- **R52**: When 左鍵 press 與上一次左鍵 press 命中同一個目標且間隔 400ms 以內, the system shall 把點擊次數 n 加一（上限 3，下一次回到 1）；If 這一下與上一下命中的目標不同（含兩下之間目標消失或換成別的視窗）或超過 400ms, then n shall 回到 1（但若 R56 的 guard 仍有效且座標相同，這一下整個被吞掉，不進入派發）；時間來源 shall 可在測試注入。「同一個目標」：編輯區 = 相同 X、Y 的格；結果區儲存格 = 相同列與欄；表頭 = 相同欄；其餘 = 相同 region 種類與索引。
- **R53**: The system shall 只對重複執行會有害的目標，在 n >= 2 時忽略動作（只保留第一下已做的）：連線列、資料庫列、工具列「執行」、確認視窗的 `[ 是 (y) ]`；穿透保護（R56）另行處理「第一下讓圖層改變」的情況。其餘目標每次 press 照常處理（R56 的 guard 期間同格除外）：表頭每次都前進一格排序、資料表 n==2 = 預覽（不再切換展開）、儲存格 n==2 = 開視窗、編輯區 n==2 = 選字、n==3 = 選行，其他沒有定義升級動作的目標 n >= 2 當單擊。

## Non-goals

- 不做切換滑鼠開關的鍵或設定；原生選字靠 Shift 拖曳。
- 不做連線／資料庫窗格之間的分隔線拖曳（左欄上下比例照舊）。
- 不做滑鼠在結果區拖曳選多格、欄寬拖曳、欄位重排。
- 不做雙擊後以字／行為單位延伸拖曳（雙擊後放開即結束）。
- 不做資料庫列、欄位列的右鍵選單。
- 不做排序到資料庫端（只排已抓到的最多 1000 列，`Truncated` 時畫面上仍只代表前 1000 列，狀態列照舊顯示）。
- 不引入 bubblezone 或任何新依賴（包含不把 `golang.org/x/text` 由 indirect 變成 direct；寬度檢查用 `charmbracelet/x/ansi` 與明確的 rune 範圍）。
- 不做 Windows 原生 console 的測試。
- 不做觸控板慣性捲動調校。

## Alternatives Considered

### 命中判定

- 方案 A：自己寫，區域表（本規格選擇）。
- 方案 B：lrstanley/bubblezone v2。查證（2026-11-30，來源 README，go.mod 抓取 404，未實際 `go get`）：v2 路徑 `github.com/lrstanley/bubblezone/v2`，README 範例用 `charm.land/bubbletea/v2` 與 `charm.land/lipgloss/v2`，所以支援 Bubble Tea v2，但 README 自己寫「Consider bloom instead」，並警告「v2 may not work with lipgloss v2 canvas/compositor」。做法是在 `View` 內容裡塞零寬標記，根 view 用 `zone.Scan` 剝掉並登記矩形。
- 方案 C：每個元件各自處理自己的座標（現況）。

### 雙擊判定

- 方案 A：App 層追蹤上一次 press（本規格選擇）。
- 方案 B：用 `tea.Tick` 延遲單擊，等 400ms 才決定單擊或雙擊。

### hover 的 MouseMode

- 方案 A：一律 `MouseModeAllMotion`（本規格選擇）。
- 方案 B：維持 `CellMotion`，放棄 hover。

## Rabbit Holes

1. 不要讓 View 把區域表塞進共享指標再給 Update 用：`View` 與 `Update` 都是 value receiver，測試也不會先呼叫 View，容易讀到過時資料。
2. `overlay.render` 在 View 副本上改 `top`，Update 端看不到；滾輪捲動 `ovCell` 必須在 Update 端自己 clamp。
3. 工具列讓所有 y 座標加 1，現有 `ui_test.go` 的點擊座標都要跟著改；這個階段要等另一個正在改 `internal/ui` 的 workflow 合併後才能動手。
4. SGR 的 Shift 在大多數終端機被拿去做原生選字，Shift+滾輪可能根本送不到程式；所以水平捲動不能只靠 Shift+滾輪，`MouseWheelLeft/Right` 與鍵盤才是保底。
5. `ParseFloat` 接受 `NaN`、`Inf`、十六進位浮點，不能拿來判斷「像數字」；用明確的 regexp。
6. 編輯區的 `m.clip` 是私有的，選單「貼上」貼的是它，不是系統剪貼簿（Bubble Tea 讀不到系統剪貼簿）；系統貼上仍走終端機的 paste。
7. 雙擊時第一下就已執行單擊動作（連線、展開、選儲存格），第二下對有害的目標（連線、切庫、執行、確認「是」）不能再執行一次，R53 只針對這幾個；表頭連點則是預期的循環排序，不忽略。

## Architecture

### 版面（工具列加入後）

```
y=0        工具列（1 行，無外框）
y=1..h-2   本體 bh = h-2：左欄（連線 / 資料庫）| 右側（編輯區 / 結果）
y=h-1      狀態列
```

`layout()` 回傳的矩形 y 全部 +1；本體高度由 `h-1` 變 `h-2`。硬下限仍是 50x14（此時 bh=12，連線 5 / 資料庫 7、編輯 5 / 結果 7，既有 `min(max(...), bh-5)` 公式不用改）。

### 區域表

新檔 `internal/ui/hit.go`：

```go
type regionKind int // regToolbar, regDivV, regDivH, regConnRow, regTreeRow, regResGrid,
                    // regEditor, regMenuItem, regMenuBox, regConfirmYes, regConfirmNo,
                    // regOverlayBox, regHistRow, regConnPickRow ...
type region struct{ r rect; kind regionKind; idx int }

func (a App) regions() []region   // 純函式，最上層優先
func (a App) hit(x, y int) (region, bool)
```

優先順序（上到下）：選單 > 彈出視窗（確認、儲存格、歷史、連線選擇）> 工具列 > 分隔線 > 窗格內容。補全候選視窗屬於編輯器，由 `editor` 自己判斷（見 ADR-1）。

### 滑鼠事件流

```
tea.Mouse*Msg
 -> Update: 若 drag 進行中 -> 走拖曳狀態機（不查表）
 -> 否則 hit(x,y) -> 依 region.kind 派發
    左鍵 press：先算多擊次數 n，再派發（動作都在 press 時發生）
    右鍵 press：開選單
    wheel：依 region 或焦點窗格捲動
    buttonless motion：只更新 a.hover
```

## ADR

### ADR-1: 命中判定用「純函式區域表」，自己寫，不用 bubblezone

- 決策：新增 `regions()`，輸入只有 `App` 狀態，輸出每個可點元件的矩形清單（工具列按鈕、兩條分隔線、連線列與資料庫／欄位列、結果區格、選單項目、確認視窗兩個按鈕、歷史列、連線選擇列）。`View()` 與 `Update()` 都呼叫它，各自重算，不存快取。結果區格不為每一格存矩形，改存整個格區的 rect，再用 `resultView.at(x, y) (row, col, isHeader)` 依 `leftCol`、`widths` 解析；清單類只存可見列。兩邊共用同一組幾何函式（`toolbarLayout`、`histWindow`、`menuRect`、`confirmButtons`），繪圖與命中不各算一份。補全候選的矩形由 `editor` 提供（新增 `Model.PopupRect`）並由 `editor.mouse` 自己處理點擊與滾輪。
- 與 Miyago 建議的差異：建議是「View 產生、Update 查」；實作改成「兩邊都呼叫同一個純函式」。原因是 value receiver 下 View 沒有地方把表存回 model，用共享指標（像 `cat *catalog`）會有過時問題，而且單元測試只送 `Update`、不會先 `View`。
- 為什麼不用 bubblezone：
  1. 它的標記是塞進字串的跳脫序列，而 dbee 的 `overlayAt`、`fit`、`ansi.Truncate/TruncateLeft` 會在任意欄位切字串，標記被切掉就命中失效（README 也警告 MaxWidth 會切壞 zone）。
  2. README 明說有 lipgloss v2 compositor 的相容疑慮，並建議改用 bloom，生態不穩。
  3. dbee 的版面全是矩形、座標早就在 `layout()` 算好，標記法解的是「巢狀字串版面不知道座標」的問題，這裡沒有。
  4. 多一個依賴與全域 `zone.NewGlobal()` 狀態；純函式更好測。
- 取捨：自己寫要維護「畫的跟命中的一致」。緩解：TESTS 加一個一致性測試，對每個 region 取矩形左上角，檢查 `View()` 同一格的文字符合預期。
- 以上 bubblezone 的結論來自 README 與搜尋，未實際引入驗證；若之後要換方案要先小試。

### ADR-2: 雙擊與三擊在 App 層判定，時間可注入

- 決策：`App` 增加 `clicks struct{ key targetKey; btn tea.MouseButton; at time.Time; n int }` 與 `now func() time.Time`（預設 `time.Now`，測試替換）。`targetKey` 由 `hit()` 的結果算出：`{kind, idx}`，結果區儲存格的 idx 含列與欄、表頭含欄，編輯區內容用 `{regEditor, X, Y}`（選字需要同一格）。每次左鍵 press：先 `hit()`，key 與按鈕和上一次相同且 `now - at <= 400ms` 則 `n++`（`n==3` 後下一次回 1），否則 `n=1`；每次 press 以上一次 press 為基準。算完才派發，並把 `n` 帶給處理函式。右鍵與其他按鈕不計。
- 命中目標改變時 n 回到 1：n 只在這一下與上一下命中同一個目標時才累加。但「目標改變」不能當成安全的新單擊：第一下點工具列「連線」開了 `ovConns`，第二下同座標會命中 `ovConns` 的列，若當新單擊就會穿透（連到別的連線）。所以改用穿透保護（R56）：左鍵 press 若讓圖層改變，就記 `guard = {x, y, until = now + 400ms}`；guard 期間同一格的左鍵 press 在計算 n 之前就整個吞掉（不計入多擊、不動作、不關閉剛開的視窗）。`now` 與 `clicks` 共用同一個注入點。圖層改變的判定在派發之後比對：選單／overlay／確認視窗的開關、`connSeq`、`loadSchema` 次數、execute 次數、`a.tree` 或 schema 是否換新。
- 按下立即動作、不延遲：單擊的動作（連線、展開、選儲存格、排序）照常在第一下發生。第二下以後只對「重複執行會有害」的目標忽略（連線列、資料庫列、工具列執行、確認「是」），其餘照常處理：表頭每次 press 都是一次單擊（連點三下 = 升冪 -> 降冪 -> 原順序，這是 Miyago 決定的循環，不是要避免的重複）；資料表 n==2 = 預覽、儲存格 n==2 = 開視窗、編輯區 n==2／3 = 選字／選行；沒有升級動作的目標 n>=2 當單擊。
- 不用 `tea.Tick` 延遲單擊：會讓每個單擊慢 400ms，連線與選取都有感。
- 編輯區：App 照舊先轉送單擊給 `editor`（定位、設 `anchor`），再於 `n==2` 呼叫 `ed.SelectWord()`、`n==3` 呼叫 `ed.SelectLine()`（新增，使用既有的 `wordClass`）；選完把 `dragging` 設 false。選行不含換行字元。
- 正式庫確認的保險：確認視窗記錄開啟時間 `openedAt`，開啟 400ms 內的點擊不算 `[ 是 (y) ]`；n>1 也不算。從選單「執行選取範圍」雙擊的情境，第二下先被 R56 的 guard 吞掉，`openedAt` 是第二層保險。

### ADR-3: 拖曳狀態機與 MouseMode

- 決策：`App.drag` 有四個狀態：`idle`、`editorSel`、`resizeV`、`resizeH`。
  - press（左鍵）：命中編輯區內容 -> `editorSel`（App 照舊把 press 轉給編輯器）；命中垂直／水平分隔線 -> `resizeV`／`resizeH`，記錄 `offset = mouse - 分隔線位置`，避免第一個 motion 就跳動；其他 -> `idle`。已在拖曳中又收到 press（上一次 release 在視窗外遺失）-> 直接重置後重新判斷。
  - motion（帶左鍵）：`editorSel` -> 轉給編輯器（座標可以在編輯區外，現有「移出編輯區持續轉送」改成由此狀態顯式持有，取代 `inside = true` 的特例）；`resizeV/H` -> 依滑鼠位置算新尺寸、套最小值、立即 `resize()`；`idle` -> 忽略。
  - release：`editorSel` -> 轉給編輯器；`resizeV/H` -> 回傳一個 `saveUICmd`（寫 `ui.json`）；全部回 `idle`。
  - 拖曳期間不查區域表，也不處理 wheel；非左鍵事件忽略。
- 分隔線命中格：垂直分隔線是 x = `lw-1`（左欄右框）與 `lw`（右側左框）兩欄、y 為整個本體；水平分隔線是 `edit.y+edit.h-1` 與 `res.y` 兩列、x 只在右側。因為兩個 box 緊貼沒有間隙，命中範圍取兩格較好抓。
- MouseMode：`CellMotion` 只在按著按鈕時送 motion（SGR 碼 32+按鈕），足夠拖曳；`AllMotion` 連沒按按鈕的移動也送（碼 35），hover 需要它。選 `AllMotion`，因為工具列 hover 是規格要求。代價是每次移動都觸發一次 `Update` 與 `View`；緩解：buttonless motion 只在 hover 目標改變時才改 model，其他情況直接 return。任務 T4 量測：連續 1000 個 motion 不應造成可感延遲。終端機若不送 motion，hover 沒有、其餘功能不受影響（R50）。
- 非左鍵 motion（按著右鍵等）在 `idle` 時忽略。

### ADR-4: 右鍵選單是獨立元件，Esc 與焦點優先順序

- 決策：新檔 `internal/ui/menu.go`，`App.menu menu`（`open bool`、錨點 x y、`items []menuItem{label, act, enabled}`、`cur`、`target`）。不併進 `overlay`：選單是疊在窗格上、可與補全視窗並存判斷的輕量元件，且要保留「點擊當下的目標快照」（儲存格的列／欄、表名、連線索引、編輯區選取），動作執行時用快照，不用當下游標。
- 快照（R57）：選單打開時就複製目標的值（儲存格值與 NULL 旗標、整列值、欄名，以及「複製全部」用的 `*db.Result` 參照），動作只讀快照，不讀當下游標或 `a.res`。選單開著時若 `execDone` 換掉結果，以儲存格或表頭為目標的選單直接關閉。`resultView` 所有以索引取值的函式（`cell`、`lines`、`csv`、`json`、`click`、`at` 等）都做列、欄範圍檢查，超出回傳空值；文字結果（沒有表格）一律安全。
- 選單開啟時為模態：`key()` 先處理 `ctrl+q`（照舊離開），其次 `esc`、`up`、`down`、`enter`，其餘按鍵吞掉；滑鼠事件先交給選單（命中項目 -> 執行；選單外 -> 關閉並吞掉這次點擊）。
- Esc 順序：選單 -> 補全視窗 -> 取消執行中查詢 -> 關浮窗。後三項保持現有順序不變。
- 開選單時：補全視窗先關；`a.ov` 開著時不處理右鍵（ignored）。右鍵先聚焦並選取目標（儲存格選中、連線／表游標移到該列），編輯區例外：只聚焦、保留選取與游標。
- 選單項目只在 press 時觸發，右鍵的 release 事件被忽略，避免放開右鍵誤觸。
- 暗色（disabled）項目：鍵盤跳過、滑鼠點了無效（選單不關）。
- 位置：左上角放在點擊處；右側或下方放不下就翻到另一側，最後 clamp 在畫面內。寬度 = 最長標籤寬 + 4，用既有的 `box()` 畫，疊圖用 `overlayAt`。
- 動作對應既有函式：複製走 `a.copied()`；預覽走 `start()`；連線走 `connect()`；執行選取範圍走 `execute()`（正式庫確認照常生效）；編輯區剪下／複製／貼上／全選在 `editor` 新增 `Cut() tea.Cmd`、`Copy() tea.Cmd`、`Paste()`、`SelectAll()`、`HasSelection()`、`HasClip()`；SELECT 範本以 `SELECT <欄位逗號分隔> FROM <引用表名> LIMIT 100` 經 `insertHistory` 的同一套「插在游標語句之後」邏輯放入。

### ADR-5: 工具列、版面退化與連線選擇視窗

- 決策：工具列 1 行、無外框，畫在 y=0，`regToolbar` 每顆按鈕一個 region。標籤分兩級，依終端機寬度選擇：
  - 完整：`[ 執行 Ctrl+R ] [ 取消 Esc ] [ 歷史 Ctrl+P ] [ 連線: <名稱> ]`，前三顆按鈕加空白共 45 欄（15+12+15 加三個空格），連線名稱截斷到剩餘寬度；80 欄時名稱最多約 26 欄。
  - 短：`[ 執行 ] [ 取消 ] [ 歷史 ] [ 連線 ]`，共 35 欄。
  - 完整版放不下就用短版：連線按鈕最少 `[ 連線: ` 8 欄 + 名稱 4 欄 + ` ]` 2 欄 = 14 欄，所以門檻是 45 + 14 = 59 欄；寬度 < 59 用短版。50 欄時用短版，仍放得下。
  - 80x24：bh=22，完整標籤放得下，其餘版面照公式。
- 字元：只用 ASCII 與中文，寬度用 `ansi.StringWidth` 算，不用 `▶ ■ ●` 這類寬度有歧義的符號（v0.1 在 tmux 已因此錯位）。排序標示也用 ASCII `^`、`v`。
- 樣式：一般 = 預設色；hover = 反白；取消按鈕在沒有查詢執行時 = 暗色。
- 連線選擇視窗是新的 `ovConns` overlay，沿用 `overlay` 的機制（Esc 關閉、點外面關閉），內容是連線清單（正式庫照舊標紅「正式」）；↑↓ 移動、Enter 連線、單擊連線（等同左欄單擊，連線後關閉視窗）。這是新視窗，沒有既有鍵盤行為要相容。
- 資料表展開列的資料模型：`a.tree` 維持「資料庫／資料表」的項目清單，讓鍵盤游標語意不變；展開的欄位列只在顯示時由 `treeRows()` 產生（不進 `a.tree`），所以 ↑↓ 與 Enter 的對象與 v0.1 完全一致，欄位列不可被游標選到。展開集合 `expanded map[string]bool`，schema 重載或切換資料庫時只保留仍存在的表。
- 捲動單位與換算（修正上一版的不一致）：`treeList.cur` 仍是項目索引（鍵盤語意不變），`treeList.top` 是**顯示列**索引。唯一的換算是 `a.rowOf(i)`：項目 i 的顯示列 = `i + 在 i 之前、已展開的表的欄位數總和`；反向 `a.itemAt(row)` 回傳該顯示列對應的項目索引（欄位列回傳「無項目」）；`a.totalRows() = len(a.tree) + 全部已展開表的欄位數`。五個用到 `cur` 與 `top` 的地方全部走同一組函式，不得直接拿 `cur` 和 `top` 比：
  1. `fix`：新增 `a.treeFix(h)`，用 `rowOf(cur)` 取代 `cur` 與 `top` 比（`app.go:179`、`:292`、`:570-574` 的呼叫點都改呼叫 `treeFix`，`list.move` 的樹狀版本同樣先動 `cur` 再 `treeFix`）。
  2. 滾輪 clamp：`top` 的上限 = `max(totalRows() - h, 0)`，取代 `app.go:471` 的 `len(a.tree)`，所以能捲到最後一個顯示列且不超過。
  3. 點擊命中：`row = top + (y - 內框 y)`，經 `itemAt(row)` 取得項目；欄位列只聚焦。
  4. resize：視窗改變高度後呼叫 `treeFix(h)`。
  5. schema 重載：`top=0` 後呼叫 `treeFix`；重載後展開集合改變時 `cur` 的顯示列隨之改變，同樣經 `treeFix`。
  展開／收合（單擊資料表）之後也呼叫 `treeFix`。連線窗格與歷史等沒有展開列的清單照舊使用 `list.fix`，不受影響。複雜度：每次呼叫 O(len(tree))，tree 規模（數百張表）可忽略，不做快取。

### ADR-6: 結果排序用排列索引，不動資料

- 決策：`resultView` 增加 `order []int`（顯示列 -> 原列索引）、`sortCol`、`sortDir`（none / asc / desc）。所有讀取（`cell()`、`lines()`、`csv()`、`json()`、`click()`）都經 `order`。穩定排序（`sort.SliceStable`），降冪用反向比較器而不是反轉切片，確保等值列仍維持原順序；NULL 永遠排最後。
- 數字判定：整欄逐值檢查，所有非 NULL 值都符合 `^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$`（先 `TrimSpace`）才算數字欄；用 `big.Rat` 比較以免 bigint 超過 float64 精度。只要有一個值不符（含空字串）整欄就當字串。逐欄決策而不是逐值，避免混合型別造成不具傳遞性的順序。
- 排序後游標跟著同一筆資料（以原列索引重新定位），並 `reveal()` 讓它可見。
- 表頭標示：`名稱 ^` 或 `名稱 v`，佔右側 2 欄；`widths[c]` 不變，由 `colW(c)` 回傳顯示寬：排序欄在 `名稱寬+2 > widths[c]` 時加 2，其餘欄原寬（命中、捲動、繪製都用 `colW`）。只有欄名本身被 `maxColWidth` 截斷時才會出現 `…`，標示一定留著。（驗收修正 第 2 輪，主 session 定案：原本欄寬不變會把窄欄截成 `st… ^`）
- 水平捲動：`fix()` 拆成 `clamp()`（只限制 `leftCol` 範圍，resize 與滾輪用）與 `reveal()`（讓游標可見，鍵盤移動與點擊用），滾輪水平捲動只改 `leftCol`。滾輪單位：垂直 3 列，水平 1 欄。
- 複製全部（CSV／JSON）依畫面順序：這讓鍵盤 `C`、`J` 在排序後的輸出順序也隨之改變，只影響已排序的結果；未排序時完全不變。

### ADR-7: ui.json 格式、位置與權限

- 位置：`filepath.Join(config.StateDir(), "ui.json")`（遵守 `XDG_STATE_HOME`，預設 `~/.local/state/dbee/ui.json`），與 `buffer.sql` 同目錄。
- 格式：

```json
{"version": 1, "left_ratio": 0.2500, "edit_ratio": 0.4000}
```

  `left_ratio` = 左欄寬 / 終端機寬；`edit_ratio` = 編輯區高 / 本體高（bh）。兩欄皆可省略，省略時用 v0.1 的預設公式（`lw = min(max(w/4,26),40)`、`eh = min(max(bh*2/5,5),bh-5)`），所以沒拖過的人版面完全不變。
- 存比例不存格數：視窗大小改變後仍合理；有效尺寸每次 `layout()` 時才用最小值 clamp（左欄寬 `clamp(round(r*w), 20, w-30)`、編輯區高 `clamp(round(r*bh), 5, bh-5)`），不回寫已存的比例，視窗放大後自動回到原比例。
- 寫入時機：拖曳放開時一次（不是每個 motion），沒有變動不寫。寫入 = `MkdirAll(dir, 0700)` -> 同目錄暫存檔 0600 -> `rename` -> `chmod 0600`（沿用 `quit()` 的做法）。寫入失敗只顯示狀態列錯誤，不中斷。
- 讀取：啟動時讀一次；檔案不存在、JSON 壞掉、`version` 不是 1、比例不在 (0,1) 或不是有限數，一律忽略該值並用預設，不報錯、不阻擋啟動。
- 測試用 `XDG_STATE_HOME` 指到暫存目錄；App 的檔案路徑與 `bufPath` 一樣是欄位，可注入。

### ADR-8: 鍵盤不變的保證

- 決策：所有新行為只掛在滑鼠事件與新的視覺元件上；`key()` 的既有分支語意不改。`key()` 路徑上有兩處必要改動：(1) 在最前面加「選單開啟時」的分支（選單開著本來就沒有鍵盤行為可比）；(2) 左欄 `up`／`down`（`app.go:292`）的捲動從 `list.move` 改呼叫 `treeFix`（ADR-5 的項目索引到顯示列換算）。(2) 不改變游標移動的對象與順序，只修正有展開表時 `top` 的計算，沒有展開表時結果與 v0.1 逐位元相同；沒有它，展開後鍵盤游標會跑出畫面。
- 具體對照：
  - 左欄 ↑↓：沒有展開的表時與 v0.1 相同；有展開時游標仍只在項目間移動，且游標列始終可見（R54）。
  - 正式庫確認：任何鍵（含 Enter）仍是取消、只有 y／Y 執行；按鈕只接滑鼠、沒有鍵盤焦點。
  - 資料表上 Enter 仍是預覽；連線列上 Enter 仍會重連（只有滑鼠單擊使用中連線不重連）；欄位列不可被游標選到，↑↓ 不會停在欄位上。
  - 補全視窗、歷史、儲存格視窗的按鍵不變。
  - 左欄游標與滑鼠游標共用同一個 `connList.cur`／`treeList.cur`。
- 已知與 v0.1 不同的非鍵盤行為（需在 PROGRESS 紀錄）：結果區點最後一列之下不再選最後一列（R21）；`wheelDelta` 修正 Wheel Left/Right；資料表列多了 `+`／`-` 前綴（ASCII）。
- `ui_test.go` 現有的（App 層、螢幕座標）滑鼠測試 y 需 +1（工具列），列在 T1；`editor` 收的是窗格內相對座標，不受工具列影響，不用改。

### ADR-9: 確認視窗的按鈕列與小視窗退化

- 決策：確認視窗的內框由上到下是「內容區」加「按鈕列」，按鈕列固定在內框**最後一行**，內容區吃掉其餘高度。現況 `overlay.go` 的方框高度是 `min(len(lines)+2, bh)`，`box()` 只畫前 `ih` 行，多出來的行（也就是排在最後的按鈕）會被裁掉；50x14 時 `bh=12`、內框 10 行，現有內容已有表頭 4 行、最多 4 行語句、空白與提示 2 行，再加按鈕列就超出。
- 內容的縮減順序（內框高度 `ih`，內容區可用 `ih-1` 行）：
  1. 完整：空行、`正式庫：<名稱>`、說明、空行、語句（最多 3 句加 `…還有 N 句`）、空行、提示行（`執行嗎？ y 執行 / 其他鍵取消（預設：否）`）。
  2. 放不下就先併掉提示行（按鈕本身已標 `(y)` 與「否」，鍵盤說明改放框標題 `正式庫確認（y 執行，其他鍵取消）`）。
  3. 再砍空白行（頂端、說明後、按鈕前依序）。
  4. 最後才縮語句清單：每次少一句，把「…還有 N 句」併到最後一個可見語句列的尾端，最少留 1 列語句。
  5. 不縮的最低保證：`正式庫：<名稱>`、說明、至少 1 列語句、按鈕列，共 4 行，所以 `ih >= 4`（方框高 6，遠小於下限 50x14 的 12）一定放得下。按鈕列永不被裁。
- 幾何函式 `confirmButtons(box rect, ih int, nStmts int) (yes, no rect)`：依上述縮減後**實際**的內容行數算出按鈕列 y（= 框內框最後一行），x 依按鈕寬置中；繪圖與 `regions()` 共用，`hit()` 因此回報裁切後的真實位置。方框高度 = `min(縮減後行數 + 2, bh)`，縮減後一定不再被 `box()` 裁切。
- 鍵盤行為不變：任何鍵取消、只有 y／Y 執行；按鈕只接滑鼠。

## Phase 計畫

### Phase 1: 基礎（版面、區域表、多擊、拖曳狀態機）

- 工具列版面（先只畫、不接功能）、`regions()`、多擊追蹤、拖曳狀態機、`wheelDelta` 修正。
- 驗收：既有測試座標調整後全綠；分隔線可拖。

### Phase 2: 窗格與結果區

- 左欄單擊／雙擊／展開、結果區選取／排序／捲動、尺寸存檔。

### Phase 3: 選單與彈出視窗

- 右鍵選單、確認視窗按鈕、歷史、補全、儲存格視窗、連線選擇視窗、工具列功能與 hover。

### Phase 4: 編輯區與收尾

- 雙擊選字、三擊選行、README、tmux 實測、PROGRESS。

## Risks

| 風險 | 影響 | 緩解 |
|------|------|------|
| 另一個 workflow 同時改 `internal/ui`、`internal/sqlparse`、`internal/db` | 衝突、座標測試重寫 | 本規格只新增 `docs/specs/dbee-mouse/`；實作要等該 workflow 合併後再開始 |
| AllMotion 讓每次移動都觸發 View | 大螢幕上卡頓 | buttonless motion 只在 hover 目標改變時才更新；T4 量測 |
| 終端機不送 Shift 修飾或不送 motion | Shift+滾輪、hover 失效 | 水平捲動另有 Wheel Left/Right 與鍵盤；hover 失效不影響功能（R50） |
| 雙擊的第二下重複第一下的動作 | 重複連線、重複執行、展開又收合 | R53 只忽略有害目標、R52 目標改變時 n 歸 1；表頭連點循環排序是預期行為；測試覆蓋每個目標 |
| 單擊使用中連線重連 | 關閉 session，進行中的交易與 SET 遺失 | R5：使用中連線列單擊、選單、`ovConns` 都不重連；若 Miyago 要「點了就重連」，會中斷交易，須明確決定 |
| 選單「執行選取範圍」被雙擊後落在 `[ 是 ]` | 誤確認正式庫寫入 | R56 guard 吞掉第二下；R38：400ms 保險與多擊忽略 |
| 第一下改變圖層、第二下穿透到底下的列 | 連到別的連線、複製錯值、誤關視窗 | R56 guard（同格 400ms 整個吞掉）；TESTS 六個穿透案例 |
| 選單開著時結果被換掉 | 索引越界 panic、複製到錯位的值 | R57 快照與範圍檢查 |
| 繪圖與命中不一致 | 點到的不是看到的 | 共用幾何函式；一致性測試 |
| README 與原生選字 | 使用者不知道怎麼選字 | R4：README 說明按住 Shift 拖曳 |
