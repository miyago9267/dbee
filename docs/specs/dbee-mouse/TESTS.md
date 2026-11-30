---
spec: dbee-mouse
batch: 1
revision: 3
created: 2026-11-30
---

# Tests: dbee 滑鼠友善

> Spec: `docs/specs/dbee-mouse/SPEC.md`

## 驗證方式

- **(a)** Go 單元測試：直接對 `App.Update`（或 `editor.Model.Update`）送 `tea.MouseClickMsg`、`MouseReleaseMsg`、`MouseMotionMsg`、`MouseWheelMsg`，沿用 `ui_test.go` 的 `newApp`、`send`、`settle`。座標 0 起算。時間用注入的 `now`。樣式（hover、暗色）在 (a) 斷言 model 狀態（`a.hover`、`menuItem.enabled`、`btn.enabled`），不斷言 ANSI。
- **(b)** tmux 實測：用 `tmux send-keys -l` 把 SGR 滑鼠序列送進 pane，再用 `tmux capture-pane -p` 斷言畫面文字；樣式（hover 反白、暗色）用 `capture-pane -p -e` 斷言 SGR（反白 `\e[7m`、暗色 `\e[90m` 或實作用的色碼）。
- 每條 R 都標明用哪一種；標 (a)+(b) 的表示單元測試是主要證據、tmux 是整合確認。

### SGR 序列速查

SGR 座標 **1 起算**，tea 的座標 0 起算，所以螢幕格 (col, row) 要送 `col+1`、`row+1`。

| 事件 | 序列 |
|------|------|
| 左鍵按下 / 放開 | `\e[<0;X;YM` / `\e[<0;X;Ym` |
| 右鍵按下 / 放開 | `\e[<2;X;YM` / `\e[<2;X;Ym` |
| 滾輪上 / 下 | `\e[<64;X;YM` / `\e[<65;X;YM` |
| 滾輪左 / 右 | `\e[<66;X;YM` / `\e[<67;X;YM` |
| Shift+滾輪上 / 下 | `\e[<68;X;YM` / `\e[<69;X;YM`（按鈕碼 +4） |
| 左鍵拖曳 motion | `\e[<32;X;YM`（按鈕碼 +32） |
| 無按鍵 motion（hover） | `\e[<35;X;YM` |

`tmux send-keys -l` 不會展開 `\e`，要先用 `printf` 或 `$'...'` 產生真正的 ESC 字元：

```sh
sgr() { tmux send-keys -t "$S" -l "$(printf "$1")"; }
click()  { sgr "\033[<0;$1;$2M\033[<0;$1;$2m"; }              # 單擊
dclick() { sgr "\033[<0;$1;$2M\033[<0;$1;$2m\033[<0;$1;$2M\033[<0;$1;$2m"; }  # 雙擊：兩下放在同一次 send-keys
tclick() { sgr "\033[<0;$1;$2M\033[<0;$1;$2m\033[<0;$1;$2M\033[<0;$1;$2m\033[<0;$1;$2M\033[<0;$1;$2m"; }
rclick() { sgr "\033[<2;$1;$2M\033[<2;$1;$2m"; }
wheel()  { sgr "\033[<$1;$2;$3M"; }                            # $1 = 64/65/66/67/68/69
drag()   { sgr "\033[<0;$1;$2M\033[<32;$3;$4M\033[<0;$3;$4m"; } # 從 (1,2) 拖到 (3,4)
```

兩下同位置、在同一次 `send-keys` 送出，間隔遠小於 400ms；測「超過 400ms 不算雙擊」時，兩次 `click` 之間 `sleep 0.6`。

### tmux 實測環境

每個 (b) 測試都必須隔離，不碰真實連線檔與狀態：

```sh
T=$(mktemp -d); mkdir -p "$T/config/dbee" "$T/state"
export XDG_CONFIG_HOME=$T/config XDG_STATE_HOME=$T/state
make build                                              # 產生 bin/dbee
tmux new-session -d -s tdb -x 100 -y 30 \
  "go run ./cmd/dbee-testdb --mysql-port=0 --pg-port=0 >$T/conns.json 2>$T/db.err"
# 等 $T/db.err 出現「就緒」後，用 jq 再複製一筆設 prod:true，寫成 $T/config/dbee/connections.json（0600）
S=dbee; tmux new-session -d -s $S -x 100 -y 30 \
  "XDG_CONFIG_HOME=$T/config XDG_STATE_HOME=$T/state bin/dbee"
# 每個測試之後 tmux kill-session -t $S；全部結束 kill-session -t tdb
```

等待畫面用輪詢（`until tmux capture-pane -p -t $S | grep -q ...; do sleep 0.2; done`，加逾時），不要盲目 sleep。固定 `-x 100 -y 30`，並用 `-x 80 -y 24`、`-x 50 -y 14` 各跑一輪退化情況。

### 100x30、沒有 ui.json 時的基準座標（0 起算螢幕格）

實作後要用 `capture-pane` 對照確認；若與下表不同，先修表再跑測試。

| 元件 | 位置 |
|------|------|
| 工具列 | y=0；`[ 執行 Ctrl+R ]` x=0-14、`[ 取消 Esc ]` x=16-27、`[ 歷史 Ctrl+P ]` x=29-43、`[ 連線: … ]` x=45 起 |
| 左欄寬 lw | 26（`max(100/4, 26)`） |
| 連線框 | x=0-25，y=1-9；第一筆連線列 y=2 |
| 資料庫框 | x=0-25，y=10-29-1；第一列 y=11 |
| 垂直分隔線 | x=25 與 x=26，y=1-28 |
| 編輯區 | x=26-99，y=1-11；內容起點 (27, 2) |
| 水平分隔線 | y=11 與 y=12，x=26-99 |
| 結果區 | x=26-99，y=12-28；表頭 y=13，第一筆資料 y=14 |
| 狀態列 | y=29 |

## 驗收條件 (EARS)

### 全域

| R | 條件（When/While/If -> Shall，詳見 SPEC） | 方式 | 驗證做法 | 狀態 |
|---|---|---|---|---|
| R1 | 滑鼠一律啟用，沒有切換鍵 | (a) | `View().MouseMode == tea.MouseModeAllMotion`；對全部既有按鍵送一輪，確認沒有任何一個改變 MouseMode | [x] (a) 完成（T4） |
| R2 | 既有鍵盤操作不變 | (a) | v0.1 的 `ui_test.go`、`editor` 測試除 T1 的 y 座標調整外**不修改**即通過；加一個測試逐一送 Esc、Ctrl+P、Alt+1/2/3、Tab、Enter 在各窗格的路徑，與 v0.1 預期相同 | [x] (a) 既有鍵盤測試未修改即通過；另外 驗收者用 tmux 驗到（2026-11-30）：同一串 README 快捷鍵在 v0.1 binary 與新版逐畫面 diff，只差 `+` 展開標記與確認視窗按鈕列（SPEC 指定）。逐鍵對照單元測試仍未寫 |
| R3 | 視窗小於 50x14 顯示警語並忽略滑鼠 | (a) | 送 `WindowSizeMsg{49,14}` 與 `{50,13}`，View 含「視窗太小」，送各種滑鼠事件 model 不變 | [x] (a) 完成 |
| R4 | Shift 拖曳不被攔截；README 說明 | (b)+文件檢查 | tmux 內 `shift` 拖曳是終端機行為，無法用 SGR 模擬；驗證 = `grep "Shift" README.md` 含「按住 Shift 拖曳」說明，並在真實終端機（macOS Terminal／iTerm2）手動試一次，記在 PROGRESS | [ ] README 已含「按住 Shift 拖曳」；真實終端機（macOS Terminal／iTerm2）手動試 Shift 拖曳未做：tmux 無法模擬，驗收者在 Linux 工作站，需 Miyago 在 Mac 上試 |

### 左欄

| R | 條件 | 方式 | 驗證做法 | 狀態 |
|---|---|---|---|---|
| R5 | 單擊連線列 -> 游標、聚焦；非使用中才連線並設為使用中；使用中的列不重連 | (a)+(b) | (a) 點第 1 筆：`connList.cur==0`、`focus==paneConns`、cmd 執行後 `active==0 && sess!=nil`；**已連線時單擊 `active` 那一列：`connSeq` 不變、`sess` 是同一個物件（指標相等、未 Close）、`focus==paneConns`、沒有 connect cmd**；鍵盤 Enter 在同一列仍會重連（`connSeq` +1，與 v0.1 相同）；右鍵選單對使用中連線的「連線」為暗色（`enabled==false`）、點了無效；`ovConns` 點使用中那列：視窗關閉、`connSeq` 不變；(b) click (5,2)，pane 出現「已連線」與 `*` 標記；再 click 同一列（>400ms）狀態列沒有再次「已連線」 | [x] (a)+(b) 完成（T13 tmux 2026-11-30）：單擊 ovConns 連線、再點使用中連線狀態列沒有重連 |
| R6 | 單擊資料庫列 -> 切換 | (a)+(b) | (a) 點非目前資料庫，`schema.Current` 變為該庫；點目前資料庫不送 `loadSchema`；(b) click 該列，狀態列「已切換到 …」 | [x] (a)+(b) 完成（T13 tmux 2026-11-30） |
| R7 | 單擊資料表 -> 選取並展開／收合 | (a)+(b) | (a) 點表：`treeList.cur` 指向該表、`expanded[t]==true`；再點一次（>400ms）收合；(b) click 表列，capture 出現縮排欄位 | [x] (a)+(b) 完成（T13 tmux 2026-11-30） |
| R8 | 雙擊資料表 -> 預覽 SELECT，編輯區不變 | (a)+(b) | (a) 兩次點擊間隔 100ms：執行的語句 == `SELECT * FROM <表> LIMIT 100`，`ed.Value()` 前後相同，`expanded` 僅被第一下切換一次；(b) `dclick` 後結果區出現資料，編輯區內容不變 | [x] (a)+(b) 完成（T13 tmux 2026-11-30） |
| R9 | 展開時顯示暗色縮排欄位 | (a) | 展開後 `treeRows()` 含該表所有欄位、類型為欄位列；`View()` 該列有縮排；↑↓ 游標不停在欄位列；點欄位列：只聚焦、不改 `treeList.cur` | [x] (a)+(b) 完成（T13 tmux 2026-11-30）：展開後欄位縮排 |
| R10 | 左欄滾輪捲動、不動游標 | (a)+(b) | (a) 填 100 張表，wheel down：`treeList.top` +3、`cur` 不變，上限 clamp；(b) `wheel 65` 後 capture 的第一列變了 | [x] (a) 完成，(b) 資料庫窗格滾輪已驗 |
| R11 | 連線／資料庫列雙擊不重複動作 | (a) | 在 `now` 注入下連點兩次同一連線列：只產生一個 connect cmd（`connSeq` 只 +1）；資料庫列同理只一個 `loadSchema` | [x] (a) 完成，(b) 未跑 |
| R54 | 展開表後鍵盤與滾輪的可見性與 clamp | (a) | 造一張欄位數 > 窗格高度的表，展開，並讓它在游標上方：連按 `down` 到最後一項再連按 `up` 回第一項，每一步 `rowOf(treeList.cur)` 都落在 `[treeList.top, top+h)`（即 `treeRows()` 的可見視窗）；游標下方再展開另一張大表，結果相同；`WindowSizeMsg` 縮小高度、schema 重載（含展開集合改變）後同一斷言成立；滾輪 down 連續捲到底：`top == max(totalRows-h, 0)`、最後一個顯示列可見、再多滾不超過；wheel up 回到 `top==0`；點擊命中：展開表之下的資料表列，點擊選到的是該畫面列的項目（不是依項目索引推算的列）；沒有展開表時 `top`、`cur` 的軌跡與 v0.1 逐步相同 | [x] (a) 完成，(b) 未跑 |

### 結果區

| R | 條件 | 方式 | 驗證做法 | 狀態 |
|---|---|---|---|---|
| R12 | 單擊儲存格 -> 聚焦並選中 | (a)+(b) | (a) 點 (row,col)：`res.cr/cc` 符合、`focus==paneResult`；(b) click 後反白格位置正確（`capture-pane -e` 找 `\e[7m`） | [x] (a) 完成；驗收者用 tmux 驗到（2026-11-30）：`capture -e` 的 `\e[7m` 落在點擊的那一格 |
| R13 | 雙擊儲存格 -> 開內容視窗 | (a)+(b) | (a) 雙擊後 `ov.kind==ovCell`、`ov.text` 為該格內容（JSON 格為排版後）；(b) `dclick` 後出現「儲存格內容」標題 | [x] (a)+(b) 完成（T13 tmux 2026-11-30） |
| R14 | 點表頭循環排序，連點也前進 | (a)+(b) | (a) 注入 `now`，間隔 **100ms** 連點同一表頭三下：asc -> desc -> none（`order` 為 identity），每一下都生效（不因 n>=2 被丟掉）；第 4 下回到 asc；間隔 >400ms 連點同樣 asc -> desc -> none；換欄從 asc 開始；(b) 單一 `sgr` 內連送三次 click 表頭（`click` 函式連呼三次，不 sleep），capture 的資料列順序為原順序（三下一輪）；分開三次 click 依序為升、降、原順序 | [x] (a) 完成；驗收者用 tmux 驗到（2026-11-30）：分三次單擊依序升、降、原順序；同一次 send-keys 連點三下回原順序 |
| R15 | 整欄數字才數值比較 | (a) | 欄值 `["10","9","100"]` 升冪 = 9,10,100；`["10","9","a"]` 整欄字串比較，byte 序為 10,100,9,a（`["10","9","a","100"]` 的結果）；`["", "5"]` 整欄字串；`"1e3"`、`"-2.5"`、`"+7"`、`".5"` 為數字；`"NaN"`、`"0x10"`、`"1_0"` 不是；19 位 bigint `9007199254740993` 與 `…992` 能正確比出大小 | [x] (a) 完成 |
| R16 | NULL 永遠最後、穩定排序 | (a) | 含 NULL 的欄升冪與降冪 NULL 都在最後；兩列鍵值相同時保持原順序（升冪與降冪各驗一次） | [x] (a) 完成 |
| R17 | 表頭 ASCII `^`/`v`；排序欄放不下「名稱 ^」時加寬 2 欄，完整欄名與標示都看得到 | (a)+(b) | (a) 升冪 `View` 表頭含 `名稱 ^`、降冪 `v`；hotel `stars` 欄排序後表頭為 `stars ^`、取消排序恢復原寬、其他欄寬不變、命中座標跟著加寬；欄名被 `maxColWidth` 截斷時仍為 `…` + 標示；(b) capture 表頭含 `stars ^` | [x] (a)+(b) 完成（T13 tmux 2026-11-30） |
| R18 | 排序後選取與複製依畫面順序 | (a) | 排序後點第 1 列，`cell()` 是畫面第 1 列的值；`csv()`、`json()` 的列順序等於 `order`；複製整列選單用的也是畫面列 | [x] (a) 完成 |
| R19 | 滾輪垂直、Shift+滾輪與 Wheel Left/Right 水平 | (a)+(b) | (a) 1000 列：`MouseWheelDown` 使 `top`+3 且 clamp；`MouseWheelDown` + `Mod: ModShift` 使 `leftCol`+1；`MouseWheelRight`/`Left` 同；`wheelDelta` 不再把 Left/Right 當垂直；(b) `wheel 65`、`wheel 69`（Shift）、`wheel 67`（右）各送一次，capture 的可見列／欄改變 | [x] (a)+(b) 完成（T13 tmux 2026-11-30）：滾輪、Shift+滾輪、右滾輪 |
| R20 | 滾輪不移動選取，之後鍵盤移動會捲回游標 | (a) | 選中 (0,0)，水平捲到 `leftCol=3` 後 `cc` 仍為 0；按 `down` 後 `leftCol` 回到可見 `cc` | [x] (a) 完成 |
| R21 | 空白處點擊不改選取 | (a) | 只有 3 列時點第 10 列、最後一欄右側：`cr/cc` 不變 | [x] (a) 完成 |
| R22 | 排序不改動 `db.Result` | (a) | 排序前後 `r.Rows` 的位址與內容相同（深比較） | [x] (a) 完成 |

### 右鍵選單

| R | 條件 | 方式 | 驗證做法 | 狀態 |
|---|---|---|---|---|
| R23 | 右鍵彈出對應選單，位置翻轉與 clamp | (a)+(b) | (a) 在左上、右下角、右下極端位置右鍵，`menuRect` 完全落在畫面內且左上角在點擊處或翻轉後的一側；(b) `rclick` 儲存格，capture 出現「複製值」 | [x] (a)+(b) 完成（T13 tmux 2026-11-30） |
| R24 | 表頭右鍵只有三項 | (a) | 右鍵表頭：`menu.items` 恰為複製欄名、複製全部（CSV）、複製全部（JSON） | [x] (a) 完成 |
| R25 | 資料庫列／欄位列／文字結果／空白處不彈選單 | (a) | 各右鍵一次：`menu.open==false`，但 `focus` 改為該窗格 | [x] (a) 完成 |
| R26 | 儲存格選單五項與內容 | (a)+(b) | (a) 對每項執行，攔截 `tea.SetClipboard` 的字串：值、單列 JSON（欄序、NULL=null）、欄名、CSV、JSON；(b) 點「複製欄名」後狀態列「已複製」（OSC52 實際寫入系統剪貼簿屬終端機行為，與 v0.1 R 同樣不在 tmux 內驗證） | [x] (a) 完成；(b) 複製值已驗（狀態列已複製儲存格） |
| R27 | 資料表選單四項 | (a)+(b) | (a) 預覽 = 與雙擊相同語句；複製表名；SELECT 範本放進編輯區且 `ed.Value()` 含 `SELECT … FROM <表> LIMIT 100`；重新載入 schema 送出 `loadSchema` 且展開集合只留存在的表；(b) 點「在編輯區插入 SELECT 範本」後編輯區出現範本 | [x] (a) 完成；驗收者用 tmux 驗到（2026-11-30）：點「在編輯區插入 SELECT 範本」後編輯區出現範本，另驗預覽、複製表名、重新載入 schema |
| R28 | 連線選單兩項 | (a) | 「連線」與單擊相同結果；「複製名稱」剪貼簿 == 連線名稱 | [x] (a) 完成 |
| R29 | 編輯區選單五項 | (a)+(b) | (a) 有選取時：剪下（文字被移除、剪貼簿有值）、複製、貼上（插入 `m.clip`）、全選（選取 == 全文）、執行選取範圍（只跑選取）；(b) 全選後 `rclick` -> 點「複製」 -> 再點「貼上」，編輯區文字加倍 | [x] (a) 完成；驗收者用 tmux 驗到（2026-11-30）：全選、複製、貼上、剪下、執行選取範圍都跑過，貼上後文字加倍 |
| R30 | 無選取／空剪貼簿時對應項暗色且無效 | (a) | 無選取：執行選取範圍 `enabled==false`，點它選單不關、不執行；`m.clip==""`：貼上同理；↑↓ 跳過這些項 | [x] (a) 完成 |
| R31 | 編輯區右鍵保留選取與游標 | (a) | 先選一段，在編輯區別處右鍵：`SelectedText()` 與 `CursorOffset()` 不變 | [x] (a) 完成 |
| R32 | 點項目執行並關閉；點外面只關閉不穿透 | (a)+(b) | (a) 點選單外的儲存格：選單關閉且 `res.cr/cc` 不變；點項目：動作發生、選單關閉；右鍵放開事件不觸發項目；(b) 開選單後 click 空白處，選單消失、選取格不變 | [x] (a) 完成；驗收者用 tmux 驗到（2026-11-30）：選單開著點別的儲存格只關選單、選取格不變；點工具列「執行」只關選單 |
| R33 | 選單鍵盤：↑↓ Enter Esc，其餘吞掉 | (a)+(b) | (a) 開選單後送 `x`、`ctrl+r`、`tab`：`ed.Value()`、`running`、`focus` 都不變；`ctrl+q` 仍離開；↑↓ 跳過暗色項；Enter 執行；Esc 關閉；(b) `rclick` -> `Down` -> `Enter` 執行第 2 項 | [x] (a) 完成；驗收者用 tmux 驗到（2026-11-30）：開選單後 x、Tab、Ctrl+R 被吞掉，Down、Enter 執行第 2 項 |
| R34 | 選單 hover 高亮 | (a)+(b) | (a) 送 `MouseMotionMsg{Button: MouseNone}` 到第 3 項：`menu.cur==2`；(b) `sgr 35` 移到項目上，`capture-pane -e` 該列含 `\e[7m` | [x] (a) 完成；驗收者用 tmux 驗到（2026-11-30）：hover 第 3 項該列含 `\e[7m` |
| R35 | Esc 順序：選單 -> 補全 -> 取消查詢 -> 關浮窗 | (a) | 構造同時有補全視窗、執行中查詢、選單開著：連按 Esc 依序關掉；選單關閉後的三層與 v0.1 測試相同；右鍵開選單時補全視窗立刻關閉 | [x] (a) 完成 |

### 彈出視窗

| R | 條件 | 方式 | 驗證做法 | 狀態 |
|---|---|---|---|---|
| R36 | 確認視窗有兩個按鈕、鍵盤不變、按鈕不被裁 | (a)+(b) | (a) `View()` 含 `[ 是 (y) ]` 與 `[ 否 ]`；送 Enter／空白／`n`：取消；送 `y`：執行；按鈕所在列為方框內框最後一行；(b) 正式庫連線寫入語句 Ctrl+R 後 capture 看到兩個按鈕；`-x 50 -y 14` 再跑一次 | [x] (a)+(b) 完成（T13 tmux 2026-11-30）：100x30 與 50x14 |
| R37 | 點是執行、點否或視窗外取消 | (a)+(b) | (a) 注入時間跳過 400ms 後點「是」：`start` 被呼叫；點「否」、點視窗外：狀態列「已取消執行」、未執行；點視窗內非按鈕處：無事；(b) 同上用 click | [x] (a)+(b) 完成（T13 tmux 2026-11-30）：點否、點是（50x14 與 100x30） |
| R38 | 開啟 <400ms 或多擊時忽略「是」 | (a) | 開啟後 100ms 內點「是」：忽略，視窗仍在；`n==2` 的「是」（同一目標、間隔 <400ms，且開啟已超過 400ms）：忽略；從選單「執行選取範圍」連點兩下的情境完整重現（第二下落在剛開啟的確認視窗上）：不會執行 | [x] (a) 完成；(b) 見端到端案例 3 |
| R39 | 補全候選可單擊接受、滾輪移動 | (a)+(b) | (a) `editor` 測試：開補全後點第 2 個候選，文字被替換成該候選；wheel down：`idx`+1 且視窗跟著捲；點補全視窗外：關閉並定位游標；(b) 輸入 `SEL`，點候選，編輯區出現完整關鍵字 | [x] (a) 完成，(b) 單擊補全候選已驗 |
| R40 | 歷史單擊放回編輯區、滾輪、點外關閉 | (a)+(b) | (a) 點第 2 列：`ed.Value()` 含該 SQL、`focus==paneEditor`、`ov.kind==ovNone`；wheel down：`hcur`+3 且 clamp；點視窗外：關閉且編輯區不變；點搜尋列：無事；(b) Ctrl+P 後 click 一列 | [x] (a)+(b) 完成（T13 tmux 2026-11-30）：單擊歷史列、滾輪 |
| R41 | 儲存格視窗滾輪與點外關閉 | (a)+(b) | (a) 長內容：wheel down 後捲動量增加並在 Update 端 clamp 到上限（再多滾也不超過）；點視窗外：關閉；點視窗內：不關；(b) 開長 JSON 格，`wheel 65`，capture 內容往下走 | [x] (a) 完成；驗收者用 tmux 驗到（2026-11-30）：200 行儲存格連捲 100 下停在 171-200 行，往上捲一下回 168（Update 端 clamp） |
| R42 | 無連線時放回歷史不 panic（回歸測試） | (a) | `sess==nil`、編輯區有內容時送歷史 Enter 與單擊：不 panic、內容被插入（程式已有 `a.sess != nil` 保護，此條只防回歸） | [x] (a) 完成 |

### 編輯區

| R | 條件 | 方式 | 驗證做法 | 狀態 |
|---|---|---|---|---|
| R43 | 保留點擊定位與拖曳選取，含移出編輯區後持續 | (a)+(b) | (a) press (3,1) -> motion 到編輯區外（X 超出、Y 超出）-> release：選取範圍正確且 `drag` 回 idle；(b) `drag` 選一段文字，capture 反白，Ctrl+C 後貼上驗證 | [x] (a) 完成（T4）；驗收者用 tmux 驗到（2026-11-30）：拖曳選到 `SELECT`，拖出編輯區外（150,30）放開後選取持續，Ctrl+C 的 OSC52 內容正確 |
| R55 | 小視窗確認視窗的按鈕命中 | (a)+(b) | (a) `WindowSizeMsg{50,14}`，待確認語句 **1 句**與 **5 句**各一次：`View()` 含 `[ 是 (y) ]` 與 `[ 否 ]`；`hit()` 在兩個按鈕中心座標分別回傳 `regConfirmYes`、`regConfirmNo`，且該座標在 `View()` 同一格的文字屬於對應按鈕；高度更小的合法尺寸（50x14 是下限）內框 >=4 行時也成立；(b) `-x 50 -y 14` 實際觸發兩種情況，capture 看到兩個按鈕，click 否取消 | [x] (a) 完成；驗收者用 tmux 驗到（2026-11-30）：50x14 下 1 句與 5 句（3 句加「…還有 2 句」）都有 `[ 是 (y) ]`、`[ 否 ]`，點否取消、等 0.7 秒後點是才執行 |
| R44 | 雙擊選字、三擊選行 | (a)+(b) | (a) `SELECT user_id FROM t`：在 `user_id` 上雙擊選 `user_id`（`_` 算字內）；在空白上雙擊選該段空白；中文字依 `wordClass`；三擊選整行（不含換行）；超過 400ms 或位置差一格不算；(b) `dclick`／`tclick` 後 `Ctrl+C`，再貼上或看反白 | [x] (a)+(b) 完成（T13 tmux 2026-11-30）：雙擊選字、三擊選行（以 Ctrl+X 驗證選取範圍） |

### 窗格尺寸

| R | 條件 | 方式 | 驗證做法 | 狀態 |
|---|---|---|---|---|
| R45 | 拖曳分隔線與最小尺寸 | (a)+(b) | (a) 在 x=lw-1 press -> motion 到 x=40 -> release：`layout().conns.w` 對應變大；拖到 x=3：左欄寬 = 20；拖到 x=w-2：右側寬 = 30；水平分隔線拖到最上與最下：編輯區與結果區各 >= 5；press 的 offset 使第一個 motion 不跳動；(b) 用 `drag` 從 (25,5) 到 (45,5)，capture 看出左欄變寬 | [x] (a)+(b) 完成（T13 tmux 2026-11-30） |
| R46 | 存檔、還原、視窗小時自動縮小 | (a)+(b) | (a) 拖完 release：`$XDG_STATE_HOME/dbee/ui.json` 存在、內容符合格式、`stat` 權限 0600、目錄 0700；新 `App` 讀回後 `layout()` 相同；視窗從 160 縮到 60：有效寬 clamp、ui.json 沒被改寫；再放大回到原比例；壞 JSON、`version:2`、比例 `1.5` 或 `NaN`：忽略並用預設；(b) 拖曳後 `Ctrl+Q`、重啟，capture 的版面與拖曳後一致；`tmux resize-window -x 60` 後仍不錯位 | [x] (a) 完成；驗收者用 tmux 驗到（2026-11-30）：兩條分隔線拖曳後 ui.json 0600、目錄 0700，Ctrl+Q 重啟還原；resize 到 60x20、50x14 不錯位、ui.json 內容與 mtime 未變，放大回原比例 |

### 工具列

| R | 條件 | 方式 | 驗證做法 | 狀態 |
|---|---|---|---|---|
| R47 | 工具列內容與字元限制 | (a)+(b) | (a) `View()` 第 0 行含完整標籤；整行用 `ansi.StringWidth` 等於顯示寬度；每個 rune 必須是 ASCII（0x20-0x7E）或 CJK 統一表意文字（U+4E00-U+9FFF），斷言沒有 `▶■●` 及其他非此範圍的字元（不引入 `golang.org/x/text`，不新增直接依賴；`go.mod` 的 require 清單前後比對無新增）；(b) tmux 內第 0 行不錯位，80x24 與 100x30 各驗一次 | [x] (a)+(b) 完成（T13 tmux 2026-11-30）：100x30、80x24、50x14 |
| R48 | 點執行／歷史／連線 | (a)+(b) | (a) 點執行 == Ctrl+R（有連線時跑游標語句）；點歷史 == Ctrl+P；點連線：`ov.kind==ovConns`，點其中一列連線並關閉，`↑↓ Enter Esc` 可用，點外面關閉；(b) click 各按鈕，capture 出現對應結果／視窗 | [x] (a) 完成，(b) 點執行與連線已驗；點歷史未在 tmux 驗（用 Ctrl+P） |
| R49 | 取消只在查詢執行時可用 | (a)+(b) | (a) `running==false`：取消 `enabled==false`、點了無效；`running==true`：點取消 == Esc（`cancel` 被呼叫、狀態列「取消中…」）；(b) 對 `SELECT SLEEP(5)` 執行中 click 取消，結果「查詢已取消」；未執行時 capture -e 取消為暗色 | [x] (a)+(b) 完成（T13 tmux 2026-11-30）：PostgreSQL pg_sleep 取消、未執行時暗色 |
| R50 | hover 反白，不送 motion 時功能完整 | (a)+(b) | (a) 送 buttonless `MouseMotionMsg` 到按鈕：`hover` 為該按鈕，移開後清除；暗色的取消按鈕不 hover；(b) `sgr 35` 移到執行按鈕，`capture-pane -e` 該按鈕文字外有 `\e[7m`；不送 motion 直接 click 仍可用 | [x] (a)+(b) 完成（T13 tmux 2026-11-30） |
| R51 | 寬度不足退化為短標籤 | (a)+(b) | (a) 寬 50、58、59、80、100 各一次：**58 以下用短版、59 以上用完整版**（完整版前三顆 45 欄 + 連線按鈕至少 14 欄 = 59）；>=59 時連線名稱被截斷不換行，名稱至少 4 欄；(b) `-x 50 -y 14` 與 `-x 80 -y 24` 各截圖一次，第 0 行不超寬 | [x] (a)+(b) 完成（T13 tmux 2026-11-30） |

### 多擊

| R | 條件 | 方式 | 驗證做法 | 狀態 |
|---|---|---|---|---|
| R52 | 400ms 內同目標、同鍵遞增計數，目標改變歸 1 | (a) | 注入 `now`：0ms、100ms 同一目標 -> n=2；再 100ms -> n=3；再 100ms -> n=1（回到 1）；間隔 401ms -> n=1；編輯區位置差一格 -> n=1；結果區換儲存格或表頭換欄 -> n=1；中間夾右鍵不影響左鍵計數；每次 press 以上一次 press 為基準（不是第一次）；**第一下點工具列「連線」開了 `ovConns`，100ms 後第二下同座標：被 R56 guard 整個吞掉（不是新單擊），見 R56** | [x] |
| R53 | 只有有害目標忽略多擊 | (a) | 連線列、資料庫列、工具列「執行」、確認「是」連點兩次：各只產生一次效果（`connSeq` +1、一個 `loadSchema`、一次 `execute`、一次執行）；表頭連點照常前進（見 R14）；資料表 n==2 預覽、儲存格 n==2 開視窗、編輯區 n==2／3 選字／選行；工具列歷史、連線連點：第二下被 R56 guard 吞掉，視窗仍開著、不會重複開關 | [x] (a) 完成 |
| R56 | 左鍵 press 讓圖層改變後，400ms 內同格 press 整個吞掉 | (a) | 注入 `now`，第一下 press 後 100ms 在同一格再 press（中間必要時先送 `schemaMsg`）；六個審查者案例：(1) 歷史列，其底下是連線列；(2) `ovConns` 列，其底下是另一筆連線列；(3) 連線選單「複製名稱」，其底下是連線列；(4) 資料庫列（兩下之間先送 `schemaMsg`，tree 重建）；(5) 工具列「歷史」；(6) 工具列「連線」。斷言：`connSeq` 與 `loadSchema` 次數只反映第一下、`sess` 沒被第二下改變，工具列兩個案例的視窗第二下後仍開著；超過 400ms 或不同格的 press 照常處理 | [x] (a) 完成：六個穿透案例都有測試 |
| R57 | 選單目標快照與結果換掉的安全 | (a) | 10 列結果，在最後一列開儲存格選單，送只有 1 列的 `execDone`：選單關閉、不 panic；再送文字結果的 `execDone`：不 panic；表頭選單同理；選單開著時直接以過期索引觸發動作也不 panic、剪貼簿不會拿到錯位的值（用快照）；`resultView` 的 `cell`／`lines`／`csv`／`json`／`click` 對超出範圍的列、欄回傳空值 | [x] (a) 完成 |

## 測試案例

### 正常路徑（tmux 端到端）

| # | 測試 | 預期結果 | 狀態 |
|---|------|----------|------|
| 1 | 啟動 -> click 工具列連線 -> click 連線 -> click 資料表 -> dclick 資料表 -> click 表頭兩次 -> rclick 儲存格 -> 點複製值 | 一條龍不碰鍵盤完成；每一步 capture 符合預期 | [x] tmux 分段驗過（連線、展開、預覽、排序、右鍵複製值，全程沒碰鍵盤） |
| 2 | 拖曳垂直與水平分隔線 -> Ctrl+Q -> 重啟 | 版面還原，ui.json 權限 0600 | [x] 驗收者用 tmux 驗到（2026-11-30）：兩條分隔線都拖，ui.json 為 {version:1,left_ratio:0.375,edit_ratio:0.209}，權限 0600，重啟版面還原 |
| 3 | 正式庫連線：選取 `DELETE` 語句 -> rclick 編輯區 -> 在「執行選取範圍」的同一個座標連點兩下（第一下執行選取、開確認視窗；第二下同座標落在新開的確認視窗上） | **沒有執行**（capture 的狀態列與結果區沒有該語句的執行結果，R56 guard 吞掉第二下、`openedAt` 400ms 為第二層保險）；之後單點 `[ 否 ]` 取消，顯示「已取消執行」。不斷言確認視窗是否仍在（取決於第二下是否落在視窗外，視窗外 = 取消，見 R37） | [x] tmux：沒有執行，確認視窗仍在，點否顯示已取消執行 |

### 邊界案例

| # | 測試 | 預期結果 | 狀態 |
|---|------|----------|------|
| 1 | 結果為文字（影響筆數、錯誤）時點結果區、點表頭位置、右鍵 | 不 panic、不彈選單、不排序 | [x] (a) 選單不彈、不 panic |
| 2 | 0 列結果、0 欄結果點擊與排序 | 不 panic | [x] (a) TestZeroColumnResultDoesNotPanic |
| 3 | 300 欄寬表水平滾輪到最右再繼續 | `leftCol` clamp，不 panic | [ ] 部分：(a) 以較少欄數測 clamp；300 欄寬表的 tmux 實測沒有任何驗收者跑過（驗收者最多用 753 筆、數十欄的 information_schema.columns） |
| 4 | 視窗在拖曳中被縮小（`WindowSizeMsg`） | 狀態機回到合法狀態，尺寸 clamp | [x] (a) |
| 5 | 拖曳中收到新的左鍵 press（上次 release 遺失） | 重置後重新判斷 | [x] (a) |
| 6 | 滑鼠座標超出畫面（X 或 Y 負數／超過視窗） | 忽略或 clamp，不 panic | [x] (a) TestMouseEdgeCases |
| 7 | 終端機 50x14 開選單、確認視窗、連線選擇視窗 | 都落在畫面內；確認視窗的兩個按鈕仍可見且可點（R55） | [x] 驗收者用 tmux 驗到（2026-11-30）：50x14 下連線選擇視窗、表格選單、確認視窗都落在畫面內，確認視窗按鈕可點 |
| 8 | 查詢執行中點連線列、點資料庫列、點表頭 | 連線／切換顯示既有「先按 Esc 取消」；排序仍可（只改顯示） | [x] (a) TestMouseEdgeCases |
| 9 | 沒有連線時點預覽、點執行、右鍵資料表 | 顯示「尚未連線」或不彈選單，不 panic | [x] (a) TestMouseEdgeCases（預覽、執行、右鍵資料表、文字結果） |
| 10 | 連線名稱含中文與超長名稱的工具列 | 以顯示寬度截斷，不錯位 | [x] (a) TestToolbarConnNameTruncatedToFit |

### 錯誤處理

| # | 測試 | 預期結果 | 狀態 |
|---|------|----------|------|
| 1 | `ui.json` 是壞 JSON／空檔／目錄／權限 0000 | 啟動用預設版面，不報錯；之後拖曳能覆寫（或顯示一行寫入失敗訊息） | [ ] 部分：壞 JSON、版本、比例有單元測試（`TestLoadUIIgnoresBadValues`）；目錄與權限 0000 未測，tmux 實測因驗收環境 guard 擋下寫入壞檔而沒跑 |
| 2 | `XDG_STATE_HOME` 指到唯讀目錄 | 拖曳放開時狀態列顯示儲存失敗，程式不退出 | [x] (a) TestSaveFailureShowsStatus |
| 3 | 同一個 session 內連續 1000 個 motion 事件 | 無可感延遲（T4 量測值寫進 PROGRESS） | [x] (a) TestMotionThroughput（約 0.31ms/個） |
| 4 | 全套 `go test ./...`、`go vet ./...` | 全綠 | [x] go vet、make test 全綠 |

## 備註

- (b) 項目的 OSC52 剪貼簿實際寫入系統剪貼簿，tmux 內不驗；以攔截 `tea.SetClipboard` 的單元測試為準。
- Shift+滾輪在多數終端機被攔截做原生捲動，SGR 模擬只能驗證程式端對 Shift 修飾的處理，不能代表真實終端機行為。
- Batch 完成後隨 TASKS.md 一起封存。
