---
id: spec-dbee-v0.2
title: dbee v0.2 補短版
status: draft
created: 2026-12-01
updated: 2026-12-01
revision: 3
author: Miyago
tags: [go, bubbletea, tui, database, security]
priority: high
---

# dbee v0.2 補短版

## 目的

dbee 的賣點是「不分模式」和「滑鼠友善」：打字就是打字，不用先切模式；不碰鍵盤也能連線、看表、排序、複製。v0.1 加上滑鼠規格之後，日常查詢已經夠用，但和同類工具比還缺幾塊：正式庫只靠一次確認、密碼得明文寫在設定檔、連線一多就難找、寫入前看不到影響幾筆、結果不能直接改、只有一個編輯區、匯出只能走剪貼簿、看不到檢視和函式、補全不認別名。

這一輪補上 10 項，而且每一項都要守住兩個賣點：鍵盤直接能用、不引入模式，滑鼠也能完成。

成功標準：R1-R107 全部能用 TESTS.md 指定的方式驗過；v0.1 與滑鼠規格的既有操作，除了「相容性」一節列出的例外，一個都沒變。

本規格依據 2026-12-01 的 master（`6ddb5be`），只讀 code、沒有改檔。內容整合自三份設計稿（連線與安全、結果與資料、編輯與日常），稿與稿之間的衝突怎麼裁決都寫在 ADR，標成「裁決」。

前置規格：`docs/specs/dbee-structure/`（表結構分頁與資料庫收合）要先實作並合併。

## 範圍與非目標

### 範圍（10 項）

| 組 | 項目 | 需求 |
| ---- | ------ | ------ |
| 連線與安全 | (1) 每連線唯讀（server 旗標加用戶端先擋，只防手誤） | R6-R11、R26 |
| | (2) 連線清單模糊過濾與分組 | R12-R19 |
| | (3) `password_cmd`，密碼只放記憶體 | R20-R24 |
| 結果與資料 | (4) 寫入先看影響筆數，交易中執行再選 COMMIT／ROLLBACK | R25-R36 |
| | (5) 結果就地編輯（改值、刪列） | R37-R48 |
| | (6) 多分頁 | R49-R60 |
| | (7) 串流匯出到檔案，畫面列數上限可設定 | R61-R68 |
| 編輯與日常 | (8) 用 `$EDITOR` 開目前語句 | R69-R79 |
| | (9) 物件樹補齊檢視、具體化檢視、函式、預存程序 | R80-R92 |
| | (10) 模糊補全，認得 FROM／JOIN 別名與 CTE | R93-R100 |
| 跨項目 | 核心原則、遮蔽、Esc 與取消、穿透保護、小視窗 | R1-R5、R101-R107 |

### 非目標

- 收藏查詢、SSH tunnel、MongoDB、Redis、keyring 都不在這一輪。
- 不做 vim 模式。需要 vim 的人用 R69 的 `$EDITOR`。
- 就地編輯不做新增列（INSERT 要處理預設值、自動編號與整列輸入），也不做樂觀鎖。
- 不做互動式 `password_cmd`（2FA、pinentry-curses 這類要搶終端機的指令）。
- 唯讀不是權限邊界：`dblink`、終止別人的連線、自訂函式的副作用擋不完整，正式環境仍建議用唯讀帳號（ADR-5）。
- 已知限制（安全審查 S12，延後）：MariaDB 的 `/*M! … */` 會被用戶端當成一般註解，`NO_BACKSLASH_ESCAPES`（MySQL）與 `standard_conforming_strings=off`（PostgreSQL）會讓字串邊界和用戶端解析不同。這幾種都要刻意構造才碰得到，而唯讀本來只防手誤（S13），server 旗標加每句後讀回（R6、R7）是第二道防線，所以這輪不處理。
- 分頁不做拖曳排序，也不做「關閉其他分頁」（ADR-1）。
- 子查詢衍生表（`FROM (SELECT …) s`）的欄位不補全。
- 不新增工具列按鈕；滑鼠入口走右鍵選單、分頁列與視窗按鈕。
- 不引入新的 Go 依賴（`go.mod` 的 require 清單前後比對無新增）。

## 核心原則：不分模式、滑鼠友善

- **不分模式**：沒有「先按某鍵才能打字或下指令」的狀態。同一個鍵在同一個焦點位置永遠代表同一件事；彈出視窗內的鍵只作用在該視窗，這和 v0.1 的確認、歷史視窗相同。守門（例如有未套用的修改時按 Ctrl+R 會先開套用視窗）不算模式，因為鍵的意思沒變，只是先處理會被丟掉的東西。
- **滑鼠友善**：每個新功能都能只用滑鼠完成。真的需要打字的欄位（過濾字串、儲存格新值、匯出路徑）都有預設值或替代路徑。
- **鍵盤直達**：每個新功能都有鍵盤路徑。只在右鍵選單裡的項目，靠 R3 的「開選單鍵」補上。

下表是驗收依據，每一格都要有內容（TESTS.md 的 R1、R2 逐列檢查）：

| 功能 | 鍵盤 | 滑鼠 |
| ------ | ------ | ------ |
| 唯讀 | 設定檔開關；被擋時看狀態列 | 看「唯讀」標記與狀態列 |
| 過濾連線 | 連線窗格直接打字；Esc 清除；Ctrl+O 搜尋 | 單擊群組列收合；標題 `[x]` 清除；工具列 `[ 連線 ]` 開搜尋視窗後點選 |
| 收合群組 | 群組列上 Enter | 單擊群組列 |
| 中止 `password_cmd` | Esc | 工具列 `[ 取消 ]` |
| 寫入預覽 | y COMMIT，其他鍵 ROLLBACK | `[ COMMIT (y) ]`、`[ ROLLBACK ]`、點視窗外 |
| 就地編輯 | e／F2 編輯、Delete 標記刪除、Ctrl+Z 撤掉暫存、Ctrl+S 套用 | 儲存格右鍵選單、儲存格視窗 `[ 編輯 ]`、下框 `[ 套用 N 處 ]` |
| 多分頁 | Ctrl+T 新增、Ctrl+PgDn／PgUp 或 Alt+.／Alt+, 切換、Alt+W 關閉 | `[+]`、單擊標籤、`x`、中鍵、右鍵選單、`<` `>` |
| 匯出 | 結果區 E，視窗內 Tab 換格式、Enter 匯出 | 儲存格或表頭右鍵「匯出到檔案…」、視窗按鈕 |
| 列數上限 | `settings.json` | 同左（設定檔） |
| 外部編輯器 | Alt+E 或 F6 | 編輯區右鍵「用外部編輯器開啟」 |
| 物件樹 | 節標題 Enter 收合；d 看定義；c 複製名稱 | 單擊節標題；雙擊函式看定義；右鍵選單 |
| 定義視窗 | c 複製、i 插入、Enter 關閉 | `[ 複製 c ]`、`[ 插入編輯區 i ]`、點外面 |
| 模糊補全 | 照常打字；`.` 叫出欄位 | 單擊候選、滾輪（既有） |
| 選單項目的鍵盤路徑 | Alt+M 或 Shift+F10 | 右鍵（既有） |

## 現況（只列和本輪有關的）

- `config.Connection` 只有 id、name、type、url、prod。`Load` 遇到權限寬於 600／700 時只給 warning；`ImportDbee` 直接把 nvim-dbee 的 persistence.json 解成 `[]Connection`。
- `db.Session` 只有 `Exec`、`Schema`、`UseDatabase`、`Dialect`、`Close`。`session` 持有一條固定 `*sql.Conn`，`kill()` 從 `s.db` pool 另開副連線取消查詢。`connect()` 是 `Open`、自動重連與 PostgreSQL `UseDatabase` 共用的入口。PostgreSQL 用 `sql.Open("pgx", url)`，密碼只在 URL 裡，所以 `wrap()` 與 `db.Sanitize(msg, config.Connection)` 都只遮得到 URL 裡的密碼。
- `runCursor` 在 idle 時自己下一般的 `BEGIN`。`IsReadOnly` 把 USE 算唯讀，SET、BEGIN、COMMIT、ROLLBACK 算寫入；`FOR UPDATE`、資料修改 CTE、`SELECT … INTO` 都判成寫入（`writeWords` 含 UPDATE、DELETE、INTO）。`words()` 不輸出引號內容，所以看不到 `"set_config"(…)` 與字串參數。
- `App` 把連線狀態（`active`、`connSeq`、`connWait`、`sess`、`schema`、`tree`、`expanded`、`cat`）、`ed`、`res`、`running`、`cancel`、`status` 都放在同一層；`execDoneMsg`、`connectedMsg`、`schemaMsg` 只靠 `seq` 或 `sess` 判斷歸屬。
- 正式庫確認只寫在 `execute()`；`start()` 自己不檢查，`previewTable()` 直接呼叫它。`rowLimit` 是常數 1000；`buffer.sql` 只存一份。
- 左欄的 `connList.cur`、`ovConns` 的 `hcur`、`regConnRow.idx` 都是 `a.conns` 的索引；啟動時焦點在連線窗格；`treeItem{db, table}` 用 `table == ""` 代表資料庫列。
- 編輯器：`prefix()` 遇到 `.` 就停，`typeText` 打到非識別字字元會關補全；`move()` 會把 `alt+` 改成 `ctrl+`；沒有公開的「替換區間」API。補全來源 `catalog.complete` 只比前綴，`referenced()` 不認別名與 CTE。`fuzzyScore` 在 `overlay.go`。
- 版面：y=0 工具列，本體 `bh = h-2`，最下一行狀態列，最小 50x14（此時左欄寬 26、編輯區寬 24）。框標題是 `1 連線`、`1 資料庫`、`2 編輯區`、`3 結果`。工具列完整版門檻 `toolbarFullMin = 59`。
- Bubble Tea v2.2.0 的 `ExecProcess` 在事件迴圈裡同步執行，訊息通道沒有緩衝；外部編輯器開著時 dbee 不處理任何訊息。
- 測試庫：`cmd/dbee-testdb` 起 go-mysql-server（GMS）與 embedded-postgres 17，種子表 `hotel`、`hotel_room`、`orders`。GMS 在沒有交易時不做唯讀檢查、DDL 一律放行，所以 MySQL 的 server 端強制只能在真的 MySQL 上證明。

## Requirements (EARS)

「點擊」一律指左鍵 press。引用舊規格時寫成「v0.1 R14」「mouse R53」，沒有前綴的 R 都是本規格。「目前分頁」指使用者正在看的分頁；「使用中連線」指目前分頁的連線。

### 全域與核心原則

- **R1**: The system shall 讓本規格每個新功能都有鍵盤路徑，且不引入任何需要先切換才能打字或下指令的模式（見「核心原則」對照表）。
- **R2**: The system shall 讓本規格每個新功能都能只用滑鼠完成（點擊、右鍵選單、分頁列或視窗按鈕）；需要輸入文字的欄位 shall 有預設值或替代路徑。
- **R3**: When 按 Alt+M 或 Shift+F10, the system shall 在焦點目標（連線游標列、資料庫游標列、選中的儲存格、編輯區游標）旁開啟和右鍵相同的選單，內容與 mouse R23-R31 及本規格新增的項目相同；沒有可開選單的目標時只維持焦點、不開選單。
- **R4**: The system shall 讓 v0.1 與滑鼠規格的既有按鍵與滑鼠行為不變，只有「相容性」一節列出的例外。
- **R5**: The system shall 在全域按鍵處理先攔截本規格新增的全域鍵（Ctrl+O、Ctrl+T、Ctrl+S、Ctrl+PgUp、Ctrl+PgDn、Alt+E、Alt+M、Alt+W、Alt+.、Alt+,、F6、Shift+F10），不讓它們進到編輯器。

### 唯讀連線

- **R6**: When `read_only: true` 的連線建立固定連線（`Open`、`Clone`、自動重連、PostgreSQL 切換資料庫）, the system shall 在送出任何使用者語句前設定 session 唯讀並讀回確認：
  - MySQL 用 `SET SESSION TRANSACTION READ ONLY`，以 `SHOW SESSION VARIABLES LIKE 'transaction_read_only'` 讀回，沒有這個變數時改查 `tx_read_only`。
  - PostgreSQL 用 `SET SESSION CHARACTERISTICS AS TRANSACTION READ ONLY`，以 `SHOW default_transaction_read_only` 讀回。讀回一律用 `SHOW`，不受 search_path 影響，也不會被同名函式蓋掉。
  - If 讀回不是開啟, then 關閉這條連線，回報「無法把 <名稱> 設成唯讀，已中止連線」。
- **R7**: When 唯讀 session 跑完一句（含 `Exec`、`Stream`，語句失敗時也一樣）, the system shall 用 R6 的 `SHOW` 再讀回一次設定（PostgreSQL 的 cursor 路徑在 ROLLBACK 回到 idle 之後才讀）；If 發現被關掉, then 關閉這條連線並回報「唯讀設定被這句改掉，已中止連線」，不把旗標設回去（這句已通過 R8，沒有可解釋的原因；而且 PgBouncer transaction pooling 下，重設的 `SET` 會再污染共用的後端連線，見 ADR-5）；If 讀回本身失敗, then 當作已經關掉，直接關閉連線。
- **R8**: `sqlparse.ReadOnlyOK(stmt)` shall 只在兩種情況回傳 true：(1) `IsReadOnly(stmt)` 為 true，而且整句（含字串、引號識別字、註解）轉小寫後不含 `set_config`、`transaction_read_only`、`tx_read_only`、`dblink`；(2) 整句只有 `ROLLBACK`。
- **R9**: While session 是唯讀, the system shall 讓 db 層所有會送使用者語句的方法（`Exec`、`Stream`、`Begin`、`ApplyTx`）收到 `ReadOnlyOK` 為 false 的語句時不送出，回傳 `db.ErrReadOnly`；`Session` shall 提供 `ReadOnly() bool`。
- **R10**: While 唯讀 session 走 PostgreSQL cursor 路徑, the system shall 沿用一般的 `BEGIN`（不加 `READ WRITE`），讓交易繼承唯讀；server 拒絕（例如 `nextval`）後 shall ROLLBACK，交易狀態回到 idle。
- **R11**: The system shall 在左欄連線列、連線搜尋視窗與工具列連線按鈕，為唯讀連線顯示 accent 色的「唯讀」；同時是正式庫時「正式」「唯讀」都顯示；寬度不夠時只截名稱、不截標記。工具列短版為 `[ 連線 唯讀 ]`；唯讀時完整版門檻從 59 欄改為 64 欄。
  - 唯讀是 session 變數，session 自己改得回來，只防手誤，真正的邊界是帳號權限（ADR-5）；README 同樣照這句寫。

### 連線分組與過濾

- **R12**: The system shall 把沒有 `group` 的連線排在最前面、不加群組列，這部分畫面與 v0.1 逐字相同；有 `group` 的連線依群組第一次出現的順序排在後面，群組列寫成 `- <群組> (<數量>)`，收合時為 `+`，成員縮排兩格；收合的群組含使用中連線時，群組列尾端加 `*`。
- **R13**: When 單擊群組列，或游標在群組列上按 Enter, the system shall 切換收合並存進 `ui.json` 的 `collapsed_groups`；同一群組列的多擊（mouse R52 的第 2、3 下）shall 忽略；右鍵群組列只聚焦、不開選單（比照 mouse R25）。
- **R14**: While 焦點在連線窗格, when 按下沒有 Ctrl、Alt 的可列印鍵, the system shall 把字元加進過濾字串，Backspace 刪最後一字；過濾字串非空時，窗格改成平面清單：只列 `fuzzyScore` 對「名稱」或「群組/名稱」比得上的連線，取較好的分數排序，游標移到第一筆，群組以暗色 `群組/` 前綴顯示；沒有符合時顯示暗色「沒有符合的連線」。
- **R15**: While 過濾字串非空, the system shall 在連線窗格框標題顯示 `1 連線 > <字串> [x]`，放不下時從左截字串，`[x]` 一定看得到；While 焦點在連線窗格、字串為空且寬度夠, 標題 shall 顯示 `1 連線（打字過濾）`。
- **R16**: When 單擊 `[x]`、焦點在連線窗格時按 Esc（R102 的最後一格），或在過濾清單上選了連線（Enter 或單擊）, the system shall 清除過濾，游標停在原本選中或剛選的那條連線；焦點離開窗格時過濾保留。
- **R17**: When 按 Ctrl+O 或單擊工具列連線按鈕, the system shall 開啟連線搜尋視窗：第一行是搜尋列 `> <字串>`，打字過濾規則同 R14，字串非空時右端有可單擊的 `[x]`；↑↓、Enter、單擊、滾輪、Esc、點外面照 mouse R48。啟動提示 shall 改成「Enter 連線，Ctrl+O 找連線，Ctrl+R 執行，Ctrl+Q 離開」。
- **R18**: `ImportDbee` shall 只匯入 id、name、type、url（prod 照 v0.1 R1 由名稱推得），來源檔帶 `group`、`read_only`、`password_cmd`、`preview_writes` 都忽略；寫出的 connections.json 與 v0.1 逐字相同。
- **R19**: When 切換分頁, the system shall 把連線游標移到新分頁的連線；它在收合群組裡時停在群組列；過濾中而且不在清單裡時游標不動。`*` 標記與 mouse R5 的「使用中」都以目前分頁判斷。

### password_cmd

- **R20**: When 開新 session 而該連線設了 `password_cmd`, and 沒有可沿用的密碼（R22）, the system shall 以 `/bin/sh -c` 執行它：工作目錄是使用者家目錄（取不到時連線失敗）、stdin 是 `/dev/null`、開新 session（沒有控制終端機）、stderr 丟掉；取 stdout 第一行、去掉結尾 `\r` 當密碼，注入解析後的 driver 設定（不拼回 URL），並蓋過 URL 裡的密碼。
- **R21**: If `password_cmd` 超過 10 秒、exit 非 0、stdout 超過 4 KiB 或第一行是空的, then the system shall 殺掉整個 process group 並讓連線失敗；錯誤只含連線名稱與原因（逾時、exit 碼、輸出過長、沒有輸出），exit 127 時補「找不到指令？」，並提示到終端機自己跑一次看原因；錯誤 shall 不含指令內容、stdout 或 stderr。
- **R22**: The system shall 只把密碼放在 session 的 driver 設定裡：
  - 自動重連、取消查詢的副連線、PostgreSQL 切換資料庫、取定義的 pool 連線都沿用這份密碼，不重跑指令。
  - 副連線（`kill()`）與取定義的 pool 連線遇到認證錯誤（MySQL 1045、PostgreSQL 28P01，密碼過期或已輪替）時 shall 停止重試、不再開新連線，提示「密碼可能已過期，在使用中連線按 Enter 重連」；取消時對副連線的連線嘗試最多 1 次，不能每秒重試。
  - 開新 session 時，若有其他分頁的 session 正連著同一條連線，shall 以 `Clone` 從它沿用密碼，不重跑指令；新 session 用連線的預設資料庫。If `Clone` 認證失敗（密碼已輪替）, then shall 改跑一次指令再連，並遵守：
    - 只認 MySQL 1045、PostgreSQL 28P01；帳號已鎖或 pg_hba 拒絕不重跑。
    - 最多重跑一次；新密碼和舊的相同就不再連。
    - 連線與指令都吃呼叫端的 ctx，Esc 取消得了，總逾時照 R24。
    - 走同一個 `RunPasswordCmd`，R21 的輸出規則與 R23 的停用判斷照用，`wrap()` 新舊密碼都遮。
  - 在目前分頁的使用中連線上按 Enter（v0.1 的重連）shall 一律重跑指令。
  - 最後一個用到它的 session 關閉時，密碼就跟著丟掉。
- **R23**: If connections.json（解析 symlink 後）或它實際所在的目錄可以被 group 或 other 寫入，或擁有者不是目前使用者, then the system shall 停用全部 `password_cmd`、啟動時在狀態列警告，連線時回報「connections.json 可被他人改寫，已停用 password_cmd：請 chmod 600 檔案、chmod 700 目錄」。只是讀得到時照 v0.1 R2 給 warning。
  - 讀設定檔時 shall 對同一個已開啟的 fd 做權限與擁有者檢查（`fstat`），不先讀檔再對路徑 `Stat`，檢查和讀取之間換檔就看不到。
  - 判定預設拒絕：`Connection.CmdAllowed` 零值是 false，只有 `Load` 檢查通過才設 true；db 的 `Open`、`Clone`、重跑（Enter 重連）三處在執行指令前都要判斷，不允許時回報同一則訊息。
- **R24**: While 目前分頁正在連線（含跑 `password_cmd`）, the system shall 在狀態列顯示「連線中：<名稱>（取得密碼）…」；When 按 Esc（R102 第 4 格）、工具列 `[ 取消 ]`、在同一分頁開始另一個連線、關閉該分頁或 Ctrl+Q, the system shall 取消連線並殺掉 process group，狀態列顯示「已取消連線」。有 `password_cmd` 的連線總逾時 25 秒（指令 10 秒加連線 15 秒）。

### 執行閘門

- **R25**: The system shall 讓所有執行入口都經過同一個 `gate()`，`start()` 只能由 `gate()` 呼叫。入口包括：Ctrl+R／F5／Ctrl+Enter、工具列執行、選單「執行選取範圍」、資料表與檢視預覽、確認後執行、`$EDITOR` 帶回之後的執行；就地編輯的套用只走 `gate()` 的第 1、3 關（第 2 關「有暫存修改」對套用本身不適用），之後交給套用視窗（R44）。
- **R26**: When 要執行一批語句, the system shall 依序判斷，第一個成立的就決定結果：
  1. 目前分頁有查詢在跑、正在連線，或正在切換資料庫、載入 schema：顯示「查詢執行中，先按 Esc 取消」（既有訊息；切換或載入時顯示「資料庫切換中，請稍候」），不執行。切庫失敗會還原舊連線，這段時間確認的批次可能跑在使用者以為已離開的資料庫。
  2. 目前分頁有未套用的修改：開套用視窗（R46），不執行。
  3. 唯讀連線且任一句 `ReadOnlyOK` 為 false：整批不執行、不寫歷史、不開確認，狀態列紅字「<名稱> 是唯讀連線：第 N 句（<首關鍵字>）不是唯讀語句，整批未執行」。
  4. 全部 `IsReadOnly`：直接執行（正式庫也不問，和現況相同）。
  5. 正式庫：開既有確認視窗（v0.1 R14、mouse R36-R38）；按 y 之後，`preview_writes` 開且可預覽就進預覽，否則直接執行。確認視窗 shall 註明接下來是哪一種，不能預覽時寫出原因。
  6. `preview_writes` 開且可預覽：進預覽（R30）。
  7. `preview_writes` 開但不可預覽：開確認視窗，標題寫出原因（例如「含 DDL，MySQL 會隱式提交」）。
  8. 其他：直接執行。
- **R27**: While 使用中連線是正式庫, the system shall 在使用者對確認視窗按 y（或點 `[ 是 (y) ]`）之前，不送出任何非唯讀語句，包括預覽交易裡的語句與 `BEGIN`；每批恰好經過一次這個確認。就地編輯的套用視窗在正式庫上就是這個確認（R44）。確認視窗的鍵盤 y 與點擊一樣有 400ms 保護（R31）。
- **R28**: 連線欄位 `preview_writes` 沒設定時 shall 等於 `prod`。

### 寫入預覽

- **R29**: 「可預覽」shall 以下條件同時成立：session 不在使用者自己開的交易中；整批沒有交易控制語句（BEGIN、START、COMMIT、ROLLBACK、SAVEPOINT、RELEASE、`SET autocommit`、`SET TRANSACTION`、LOCK、UNLOCK、XA）；每個非唯讀語句都是 DML（INSERT、UPDATE、DELETE、REPLACE、MERGE、WITH…DML）；UPDATE、DELETE 都有 WHERE；MySQL 另外要求目前資料庫沒有非交易引擎的表，而且語句裡沒有 `a.b` 形式的名稱。
- **R30**: When 進入預覽, the system shall 立刻開預覽視窗（顯示「執行中」與 `[ 取消 ]`），在目前分頁的 session 上 `Begin` 後依序執行，每句送出前先確認上一句沒有回報 session 重置（R33）；完成後列出每句影響筆數（SELECT 顯示筆數），按鈕是 `[ COMMIT (y) ]` `[ ROLLBACK ]`。
- **R31**: While 預覽等待決定, the system shall 只把 y／Y 當成 COMMIT，其他任何鍵（含 Enter、Esc）與點視窗外都是 ROLLBACK；進入等待後 400ms 內的 y 與點擊、多擊的第二下 shall 忽略（同 mouse R38、R53、R56）。
  - 預覽執行中收到的 y／Y 一律忽略（不 ROLLBACK、不排隊）；400ms 從最後一次被忽略的 y 重新起算，按住 y 不會在執行完後變成 COMMIT。
  - 同一條 400ms 規則（從視窗開啟或最後一次被忽略的 y 起算）也適用於確認視窗（R26 第 5、7 關）與套用視窗（R44）的鍵盤 y；點擊的保護照 mouse R38、R53、R56。
- **R32**: While 預覽等待決定, the system shall 顯示「交易進行中，持有鎖，N 秒後自動 ROLLBACK」並倒數；When 到了 `preview_timeout_sec`（預設 60）, the system shall 自動 ROLLBACK。
- **R33**: If 預覽中任一句失敗或被取消, then the system shall ROLLBACK、顯示錯誤、不提供 COMMIT。
  - `Begin` 送出後，只要任一句回報 session 重置（錯誤含 `ErrSessionReset`，或成功結果的 `Result.SessionReset` 為 true），the system shall 立刻停止：不再送出後續語句、不呼叫 `Commit`、不提供 COMMIT，改呼叫 `Rollback` 清掉中斷標記（見下一項，不送任何語句），並說明「交易已由 server 回滾，沒有寫入」；之後這個分頁的查詢照常執行。舊連線斷掉時 server 會回滾整個交易，新連線上又沒送過任何語句，這句話才成立。
  - db 層 shall 再擋一次：`Begin` 開的交易期間，固定連線只要被重建（含 `recoverConn`，以及 `Exec` 開頭 `s.conn == nil` 時的靜默重連），session 就標成「交易已中斷」，`InTx()` 回 false；之後的 `Exec`、`Stream`、`Commit` 不送出、也不重連，直接回傳 `ErrSessionReset`，直到呼叫端 `Rollback`（這時不送任何語句，只清掉標記）。標記的範圍是凡 `s.conn` 被設成 nil 或換成新連線的地方，不只 `recoverConn` 與靜默重連：MySQL 截斷後重連失敗卻回成功（`SessionReset=false`）的路徑，以及 PostgreSQL `UseDatabase` 換掉 `s.conn` 都算。檢查排在所有重連之前：交易期間一律不重連，連觸發重連的那一句也不送，所以新連線不會收到任何 autocommit 的語句。`ApplyTx` 自己開的交易在回傳前自己清掉標記。這條只管 `Begin` 與 `ApplyTx` 開的交易；使用者自己打的 BEGIN 照現況（`start()` 在重置那一句停下整批）。
  - `Commit` 送出前先確認固定連線還活著，已斷就照上一項處理（交易確定已回滾）。If COMMIT 送出後才斷線, then the system shall 說「COMMIT 送出後連線中斷，無法確認是否已提交，請重新查詢確認」，不說已回滾；db 層這時回傳的錯誤包 `ErrCommitUnknown`。
- **R34**: When ROLLBACK 完成, the system shall 在結果區顯示「已 ROLLBACK，變更沒有保存」；When COMMIT 完成, the system shall 顯示每句影響筆數，且不重載 schema（可預覽的批次只有 DML，見 R91）。
- **R35**: The system shall 在歷史記下預覽執行的每一句，以及之後的 `COMMIT` 或 `ROLLBACK`；就地編輯的套用記參數化 SQL（`$1`、`?`），值不寫進歷史（R44）；含密碼記號的語句照 R106。
- **R36**: When 預覽視窗開著時按 Ctrl+Q, the system shall 先 ROLLBACK（5 秒逾時）再離開。

### 就地編輯

- **R37**: 結果 shall 只在以下條件全部成立時可以編輯：
  - 來源是單表的 `SELECT * 或欄位清單 FROM 表 [別名] [WHERE] [ORDER BY] [LIMIT/OFFSET]`，欄位清單只含裸欄名或 `別名.欄`；
  - 表有主鍵，或有欄位全為 NOT NULL 的唯一鍵；鍵欄都在結果裡，型別是整數、字串或 uuid；
  - 結果欄名不重複；目前資料庫與執行當時相同；連線不是唯讀；session 不在使用者自己開的交易中（與 R29 同一個判斷，否則套用會把使用者的交易一起提交）。
- **R38**: When 在不能編輯的結果上要求編輯, the system shall 在狀態列說明是哪一條不符（例如「有 AS 改名」「沒有主鍵」「唯讀連線」）。
- **R39**: When 在可編輯的儲存格按 e、F2、選單「編輯…」或儲存格視窗的 `[ 編輯 ]`, the system shall 開編輯視窗：欄名與型別、原值、輸入框、`[ 確定 ]` `[ 設為 NULL ]` `[ 取消 ]`；Enter 確定、Alt+Enter 換行、Ctrl+N 設為 NULL、Esc 取消。目前分頁有查詢在跑時 shall 不開，顯示既有的「先按 Esc 取消」。
- **R40**: 鍵欄、產生欄、二進位／bit／幾何型別欄 shall 不能編輯；NOT NULL 欄的「設為 NULL」shall 顯示暗色、點了無效。
- **R41**: 輸入框留空 shall 代表空字串，NULL 只能用「設為 NULL」設定；值 shall 以文字參數送出，由資料庫依欄位型別轉換。
- **R42**: When 在結果區按 Delete 或選單「標記刪除此列／取消刪除」, the system shall 切換該列的刪除標記。
- **R43**: The system shall 以原始列索引暫存修改：改過的格黃字、標記刪除的列紅字；和原值相同的修改不暫存；排序不影響暫存；複製（c、C、J）照舊輸出原始值。選單「復原此格」shall 撤掉該格的暫存；焦點在結果區時 Ctrl+Z shall 撤掉上一筆暫存。
- **R44**: While 有暫存修改, the system shall 在結果區下框畫 `[ 套用 N 處 ]`（窄時 `[ 套用 N ]`）；When 按 Ctrl+S、點它或選單「套用修改…」, the system shall 開套用視窗：列出將執行的 SQL（值以字面值顯示，只供視窗閱讀；字面值依 `Dialect` 跳脫：兩種方言都跳脫 `'`，MySQL 另外跳脫 `\`，讓該字串在該方言是單一字面值；實際送出與寫進歷史的都是參數化 SQL），按鈕 `[ 套用 (y) ]` `[ 全部捨棄 (d) ]` `[ 返回 ]`；y 套用、d 全部捨棄、其他鍵與點外面都是返回。正式庫時標題紅字「正式庫：<名稱>」，並具備和確認視窗相同的保護：沒有預設焦點、開啟 400ms 內與多擊的 `[ 套用 (y) ]` 忽略、mouse R56 guard；鍵盤 y 比照 R31 的 400ms 規則。沒有暫存修改時按 Ctrl+S 只在狀態列提示「沒有未套用的修改」。
- **R45**: When 確認套用, the system shall 在單一交易中逐列處理：先 `SELECT 1 FROM 表 WHERE <鍵> FOR UPDATE` 確認恰好 1 列，再執行 UPDATE 或 DELETE（PostgreSQL 要求影響 1 筆、MySQL 不超過 1 筆）；任一列不符就 ROLLBACK、保留暫存並指出第幾列；全部成功才 COMMIT、清空暫存，然後重跑來源語句（不重載 schema；暫存已清空，所以不會觸發 R26 第 2 關）。交易中任一步回報 session 重置（含靜默重連）時 shall 立刻中止：不送剩下的語句、不 COMMIT，清掉 R33 的中斷標記後回傳 `ErrSessionReset`，暫存保留並說明「連線中斷，交易已由 server 回滾，沒有寫入」，之後的查詢照常；COMMIT 送出後才斷線時回傳 `ErrCommitUnknown`，暫存保留並提示重新查詢確認（重套時已提交的 UPDATE 只寫入相同的值，已刪的列會在鎖檢查被擋下）。
  - 套用前 db 層的 `ApplyTx` 先確認 session 不在交易中（使用者自己開的 BEGIN 或 `Begin` 的預覽交易）；在的話回傳 `ErrInTx`、不送任何語句，使用者的交易不會被順手提交，MySQL 也不會因 `START TRANSACTION` 隱式提交前一個交易。
  - 表名、欄名一律由 db 套件依方言加引號（MySQL 反引號、PostgreSQL 雙引號，名稱內的引號字元加倍）；PostgreSQL 由 `TableMeta` 在固定連線上解析出表所在的 schema，SQL 一律寫 `"schema"."table"`，不依賴 search_path（套用前改了 search_path 仍改到原表，或被拒絕）。ui 不再自己拼表名（拿掉以 `.` 切名稱的 `quoteTable`）。
- **R46**: While 目前分頁有暫存修改, when 要執行、換連線、切資料庫或關閉這個分頁, the system shall 不做該動作，改開套用視窗並在標題寫「先套用或捨棄 N 處修改」；處理完之後由使用者重做原本的動作（不自動接續）。要關的是背景分頁時 shall 只在狀態列說明「分頁 N 有未套用的修改」。
- **R47**: While 連線是唯讀, the system shall 不允許暫存與套用：選單項目暗色，按 e、F2、Delete、Ctrl+S 只在狀態列提示；db 層的 `ApplyTx` 也回傳 `db.ErrReadOnly`。
- **R48**: When 任一分頁有暫存修改時按 Ctrl+Q, the system shall 第一次只提示「有 N 處未套用（分頁 …），再按一次離開」，第二次才離開。

### 多分頁

- **R49**: The system shall 支援最多 9 個分頁；每個分頁有自己的連線、session、schema 樹（含展開與節收合狀態）、補全目錄、編輯區、結果、暫存修改、執行狀態與狀態列訊息（歸屬見 ADR-9）。
- **R50**: When 按 Ctrl+T、點 `[+]` 或分頁選單「新分頁（同連線）」, the system shall 開新分頁並切過去；目前分頁已連線時，新分頁以 `Clone` 用同一條連線另開 session（沿用密碼，R22），再以 `UseDatabase` 切到來源分頁目前的資料庫，然後載入 schema；SET、search_path 與交易不沿用。已有 9 個時只提示「最多 9 個分頁」。
- **R51**: When 按 Ctrl+PgDn／Ctrl+PgUp（或 Alt+.／Alt+,）或單擊分頁標籤, the system shall 切到下一個／上一個／該分頁；單擊時另外聚焦編輯區，用鍵切換時不動焦點。
- **R52**: When 按 Alt+W、單擊分頁的 `x`、中鍵點標籤或分頁選單「關閉分頁」, the system shall 關閉該分頁並關掉它的 session；If 該分頁有查詢、匯出或連線在跑, then 不關，並在狀態列說明「先按 Esc 取消」；有暫存修改時照 R46；只剩一個分頁時不畫 `x`，也不能關。
- **R53**: While 背景分頁有查詢、匯出或連線在跑, the system shall 繼續執行；完成後結果與訊息留在該分頁、標籤變粗體，不自動切換、不開視窗。
- **R54**: While 有任何彈出視窗或選單開著, the system shall 不新增、不切換、不關閉分頁。
- **R55**: When 點左欄連線或在連線上按 Enter, the system shall 只替目前分頁換連線。
- **R56**: The system shall 把分頁標籤畫在編輯區方框的上框，例如 `2 [1 shop-replica x] [2 shop-prod x] [+]`（只有一個分頁時不畫 `x`）：目前分頁反白、正式庫名稱紅字、執行中加 `~`、有暫存修改加 `!`；放不下時先縮成只剩編號，再縮成只顯示目前分頁附近，兩端畫 `<` `>`（點了切上一個／下一個）。
- **R57**: When 右鍵點分頁標籤, the system shall 彈出選單：新分頁（同連線）、關閉分頁（不能關時暗色）。
- **R58**: When 離開, the system shall 把每個分頁的 SQL 與連線 id 存進 `tabs.json`（0600），並把目前分頁的 SQL 寫進 `buffer.sql`；When 啟動, the system shall 從 `tabs.json` 還原分頁但不自動連線（連線 id 已不存在的分頁當成未連線）；`tabs.json` 不存在時把 `buffer.sql` 當第 1 個分頁。
- **R59**: When 連線、schema、執行、匯出、預覽、套用或取定義的訊息抵達, the system shall 依分頁 id 送回對應分頁；分頁已關時丟掉訊息，並關掉隨訊息回來的 session。
- **R60**: When 離開, the system shall 取消所有分頁進行中的查詢、匯出與連線，並關閉所有 session。

### 匯出與上限

- **R61**: When 在結果區按 E，或在儲存格、表頭選單點「匯出到檔案…」, the system shall 開匯出視窗：來源語句、格式 `(*) CSV ( ) JSON`、路徑輸入框（預設 `<表名或 result>-YYYYMMDD-HHMMSS.csv`，放在這次執行中上次匯出的目錄，沒有就放啟動目錄）、`[ 匯出 ]` `[ 取消 ]`；Tab 切換格式（副檔名跟著換）、Enter 匯出、Esc 取消。
- **R62**: The system shall 只重跑產生目前結果的那一句，而且只在它 `IsReadOnly`（唯讀連線則 `ReadOnlyOK`）時才跑；遇到寫入語句、文字結果，或目前資料庫和執行當時不同, shall 拒絕並說明原因；視窗 shall 註明「會重新執行，結果可能和畫面不同」。
- **R63**: The system shall 在目前分頁的 session 上邊讀邊寫，不受 `row_limit` 限制，記憶體用量與總列數無關；匯出期間該分頁算「執行中」。
- **R64**: The system shall 先用 `os.CreateTemp` 在同目錄建暫存檔（隨機檔名、`O_EXCL`、0600，不跟隨事先放好的同名檔或 symlink），完成後 fsync 再改名；取消或失敗時刪掉暫存檔；目標檔已存在時，視窗 shall 先以紅字提示會覆寫。
- **R65**: While 匯出中, the system shall 在結果區下框與分頁標籤顯示列數與大小（每 250ms 更新，進度由原子計數器提供，不阻塞串流）；When 按 Esc、工具列取消或點下框 `[ 取消 ]`, the system shall 中止匯出並在 server 端取消查詢。
- **R66**: 路徑 shall 只展開開頭的 `~/`；相對路徑以啟動目錄為準；目錄不存在時報錯，不自動建立。
- **R67**: CSV、JSON 格式 shall 與複製全部（v0.1 R30）相同：NULL 在 CSV 是空字串，在 JSON 是 null。
- **R68**: 畫面列數上限 shall 讀 `settings.json` 的 `row_limit`（預設 1000，範圍 1-100000，不合法時用預設並在狀態列提示）；PostgreSQL cursor 的 FETCH 筆數與「只顯示前 N 筆」都跟著它。　內容頁（`dbee-content-filter`）的頁大小沿用此上限：每頁筆數等於 `row_limit`（預設 1000），第 N 頁 SQL 帶 `LIMIT row_limit+1`，理由見該規格 ADR-10。

### 外部編輯器

- **R69**: When 按 Alt+E 或 F6，且沒有選單或彈出視窗開著, the system shall 以 `tea.ExecProcess` 用外部編輯器開啟目前分頁的「範圍」：有選取時是選取部分；沒有選取時是游標所在語句（與 Ctrl+R 同一套 `StatementAt`）；整個 buffer 沒有語句時是整個 buffer。
- **R70**: When 在編輯區右鍵選單點「用外部編輯器開啟 (Alt+E)」, the system shall 等同按 Alt+E，範圍用右鍵前保留的選取與游標。
- **R71**: If 目前分頁有查詢在跑或正在連線, then the system shall 不開編輯器，顯示「查詢執行中，先按 Esc 取消」；背景分頁的工作 shall 不擋，編輯器開著時照常在背景進行，結果在回到 dbee 後送達。
- **R72**: The system shall 依序使用 `$VISUAL`、`$EDITOR`、`vi`；Unix 上以 `sh -c '<值> "$1"' dbee <檔>` 執行；建暫存目錄前先用 `exec.LookPath` 查值的第一個字，都找不到時顯示「找不到編輯器，請設定 $EDITOR」且不建暫存檔。
- **R73**: The system shall 把範圍寫進 `StateDir()/edit-XXXX/query.sql`（目錄 0700、檔案 0600、`O_EXCL`）；編輯器結束後不論結果都 `RemoveAll` 整個目錄。
- **R74**: The system shall 在寫檔時，範圍結尾沒有換行才補一個；讀回時 CRLF 轉 LF，並只拿掉當初補的那一個換行。When 編輯器以 0 結束，而且內容和原文不同、也不是全空白, the system shall 把原範圍換成新內容、選取新內容、聚焦編輯區，這次替換只算一筆 undo。
- **R75**: If 編輯器非 0 結束、內容全空白或沒有變動, then the system shall 不改編輯區、不留 undo，狀態列分別顯示「編輯器以錯誤結束，未套用」「內容為空，未套用」「內容沒有變動」。
- **R76**: The system shall 在帶回後不自動執行；之後的執行一律走 `gate()`（R26）。
- **R77**: If 帶回時編輯區全文和開啟時不同, then the system shall 不覆寫，改用 `insertHistory` 插在游標語句之後並提示（防禦用，事件迴圈阻塞時不該發生）。
- **R78**: The system shall 讓編輯器子行程只繼承 dbee 啟動時的環境，參數只有暫存檔路徑，不帶任何連線資訊或密碼。
- **R79**: When 編輯器結束回到 dbee, the system shall 恢復 alt screen、滑鼠模式（AllMotion）與視窗大小，在 tmux 裡也一樣。

### 物件樹

- **R80**: When 載入 schema, the system shall 在目前資料庫底下分節列出資料表、檢視、具體化檢視（只有 PostgreSQL）、函式、預存程序；節標題寫成 `- 檢視 (3)`，空的節不顯示；只有資料表時也顯示節標題。
- **R81**: The system shall 預設展開資料表、檢視、具體化檢視，收合函式與預存程序；收合狀態存在分頁裡，跨 schema 重載保留，不寫檔。
- **R82**: When 單擊節標題，或游標在節標題上按 Enter, the system shall 切換展開；雙擊的第二下不再切換；收合節裡的物件不進 `a.tree`，鍵盤游標停不到看不見的項目。
- **R83**: The system shall 讓檢視與具體化檢視的行為和資料表相同：單擊展開欄位，雙擊或 Enter 先開結構頁（`docs/specs/dbee-structure/` 之後；預覽改在內容頁，第一次切到才跑 `SELECT * FROM <名> LIMIT 100`）。　〔`dbee-content-filter` 之後：Enter、雙擊改進內容頁，結構頁用 `s` 或右鍵「看結構」。〕
- **R84**: The system shall 把函式與預存程序顯示成 `名稱(參數)`（PostgreSQL 用 identity arguments 區分多載，MySQL 只有名稱）；單擊只選取，雙擊或 Enter 開定義視窗。
- **R85**: While 焦點在資料庫窗格, when 在檢視、具體化檢視、函式、程序上按 `d`, the system shall 開定義視窗；When 按 `c`, the system shall 複製游標所在物件（含資料表）的名稱；在其他列上這兩個鍵不動作。連線窗格的可列印鍵一律是過濾（R14）。
- **R86**: The system shall 讓定義視窗先顯示「載入中…」再非同步填入，沿用儲存格視窗的捲動、滾輪、Enter 關閉與點外面關閉；內框最後一行放 `[ 複製 c ]`、`[ 插入編輯區 i ]`，插入走 `insertHistory`、聚焦編輯區、不執行。
- **R87**: If 取定義失敗或沒有權限（MySQL `SHOW CREATE` 的定義欄是 NULL）, then the system shall 在視窗顯示已遮蔽的錯誤（R101）或「沒有權限看定義」，不影響使用者的 session 與交易。
- **R88**: The system shall 用連線池的另一條連線取定義（不用 session 的固定連線、不拿 `s.mu`），所以查詢執行中也能看；逾時 10 秒；識別字由 db 套件依方言加引號（MySQL 的 `SHOW CREATE` 用 `` `db`.`name` ``，PostgreSQL 以 nspname、relname 綁參數查，不拼字串）；視窗已關、換了物件或 session 已換時丟掉回應。
- **R89**: The system shall 提供右鍵選單：檢視與具體化檢視有預覽前 100 筆（開內容頁）、看結構、看定義、複製名稱、在編輯區插入 SELECT 範本、重新載入 schema；函式與程序有看定義、複製名稱、重新載入 schema；節標題比照資料庫列，只聚焦、不彈選單。　〔`dbee-content-filter` 之後：「預覽前 100 筆」改名「開啟內容」，內容頁為分頁。〕
- **R90**: The system shall 讓 PostgreSQL 的關聯、欄位、函式改從 `pg_catalog` 取得，排除 `pg_catalog`、`information_schema`、`pg_*` 開頭的 schema、子分割區與 extension 擁有的函式；`server_version_num` 小於 110000 時不列函式並提示；具體化檢視的欄位能展開與補全；`Schema.Tables` 維持「所有有欄位的關聯」，種類另存。
- **R91**: When 成功執行的語句全部是 DML（INSERT、UPDATE、DELETE、REPLACE、MERGE）或 BEGIN、START、SET、SAVEPOINT, the system shall 不重載 schema；其他寫入（含使用者自己下的 COMMIT、ROLLBACK，以及 CALL、DO 與判斷不出來的）照舊重載；預覽的 COMMIT／ROLLBACK 與就地編輯的套用不重載。
- **R92**: The system shall 讓資料庫窗格只繪製可見範圍內的列。

### 模糊補全

- **R93**: The system shall 不分大小寫比對，分兩級，前綴級優先於子序列級；子序列只在前綴至少 2 個字元時啟用，而且第一個字元要落在字首（開頭、`_` 或 `.` 之後、小寫轉大寫處）；關鍵字只比前綴。
- **R94**: The system shall 在同一級裡依群組排序：可見來源的欄位 > CTE 名、別名、表、檢視 > 其他欄位 > 關鍵字；前綴級在群組內維持現有順序（v0.1 R23 與 `TestCompletionSource` 不變）；子序列級在群組內依 `fuzzyScore`、長度、字母排序；最多回傳 200 個。
- **R95**: When 輸入 `.` 且前一字元是識別字字元或結尾引號, the system shall 以空前綴叫出補全；限定詞解析不到就不開視窗（`1.5` 與不認得的名稱都不跳）；用 Backspace 刪回 `o.` 時視窗 shall 留著並列出 `o` 的全部欄位。
- **R96**: The system shall 依序解析限定詞，解析到之後只列該來源的欄位：包住游標的最內層別名 > CTE 名 > FROM／JOIN 裡沒有別名的表（全名或簡名）> 目前資料庫的表或檢視 > PostgreSQL 的 schema 名（補該 schema 的表）。
- **R97**: The system shall 讓 CTE 欄位取 `WITH x(a, b)` 明確列出的欄位；沒有時取內部 SELECT 清單的簡單項目（`AS` 別名、裸別名、`t.col`、`col`），`*`、`t.*` 用 schema 展開，沒有別名的運算式略過；沒有 schema 時 CTE 欄位只靠文字也補得出來。
- **R98**: When 語句不完整（打字中、字串沒關、FROM 在游標後面，例如 `SELECT o.| FROM orders o`）, the system shall 解析整句盡量補全，不 panic、不卡住。
- **R99**: The system shall 在 2,000 表 × 50 欄、5,000 行 buffer 下，讓 `go test -bench` 量到的單次補全平均小於 5ms；catalog 在 `set()` 時先建好小寫名與去重後的欄位表。
- **R100**: The system shall 讓補全視窗的操作沿用現有設計（Tab／Enter 接受、↑↓、Esc、單擊接受、滾輪），`accept()` 與 `popupMouse` 不改；Kind 新增 `cte`、`alias`、`view`、`mview`。

### 秘密、取消與共用保護

- **R101**: The system shall 讓 db 套件對外回傳的所有錯誤（`Open`、`Clone`、`Exec`、`Stream`、`Begin`、`Commit`、`Rollback`、`ApplyTx`、`TableMeta`、`Schema`、`UseDatabase`、`Definition`）先遮掉 URL 裡的密碼與 `password_cmd` 取得的密碼，含原文、QueryEscape、PathEscape、userinfo 編碼四種形式。連線密碼與 `password_cmd` 的輸出 shall 不出現在畫面、狀態列、歷史、`buffer.sql`、`tabs.json`、`ui.json`、`settings.json`、`$EDITOR` 暫存檔或任何 log；UI 不再自己呼叫 `db.Sanitize`（ADR-8）。範圍只到連線密碼：使用者在語句裡自己打的密碼（例如 `CREATE USER … IDENTIFIED BY`）歷史照 R106 處理，`buffer.sql`、`tabs.json` 原樣保存編輯區內容（README 說明）。
- **R102**: When 按 Esc, the system shall 依序只做第一個成立的動作：
  1. 選單開著：關選單。
  2. 補全開著：關補全。
  3. 目前分頁有查詢、預覽執行、套用或匯出在跑：取消。
  4. 目前分頁正在連線：取消連線（R24）。
  5. 有彈出視窗：關閉；預覽等待決定時等於 ROLLBACK，套用視窗等於返回，編輯與匯出視窗等於取消。
  6. 焦點在連線窗格且過濾字串非空：清除過濾（R16）。
- **R103**: The system shall 讓工具列 `[ 取消 ]` 在 R102 第 3、4 格成立時可用（點了等同 Esc），其餘時候暗色；工具列連線按鈕顯示目前分頁的連線。
- **R104**: The system shall 把 mouse R53 的「有害目標」擴充為：群組列、節標題、`[+]`、分頁 `x`、`[ COMMIT (y) ]`、`[ 套用 (y) ]`、`[ 匯出 ]`；把 mouse R56 的「圖層改變」擴充為：分頁數量或目前分頁改變、暫存修改數改變、過濾清除、群組或節收合切換、開關本規格新增的視窗。mouse R52、R56 原本只管左鍵；中鍵 press 落在分頁標籤或 `x` 時 shall 比照左鍵計數與立 guard，連點只關一個分頁。
- **R105**: While 視窗是 50x14, the system shall 讓本規格新增的視窗（預覽、套用、編輯、匯出、定義、連線搜尋）都落在畫面內，按鈕列固定在內框最後一行、永不被裁（縮減順序沿用 mouse ADR-9：先縮提示、空白，再縮語句或內容），且 `hit()` 回報裁切後的實際座標；分頁標籤依 R56 退化。
- **R106**: When 要寫進歷史的語句（含預覽與套用的每一句）含 `IDENTIFIED` 或 `PASSWORD` 記號（不分大小寫，用 `tokens()` 判斷，字串與註解內的不算；欄名叫 `password` 也會中，多記標記的方向安全）, the system shall 不記 SQL 與錯誤訊息，只寫一筆標記（時間、連線與「含密碼記號的語句，未記錄」）；歷史檔權限維持 0600。
- **R107**: The system shall 以 0700 建立 state 目錄（`StateDir()` 與其下的 history、`tabs.json`、`edit-*` 的上層）；目錄已存在而權限較寬時收緊到 0700（`MkdirAll` 不會收緊，建立後再 `Chmod`；擁有者不是目前使用者時只警告）。

## 按鍵與滑鼠總表

「新」欄標 ★ 的是本規格新增或改變的。

### 鍵盤

| 範圍 | 鍵 | 動作 | 新 |
| ------ | ---- | ------ | ---- |
| 全域 | Ctrl+Q | 離開（有暫存修改時按兩次，預覽中先 ROLLBACK） | ★ 行為補充 |
| 全域 | Ctrl+R、F5、Ctrl+Enter | 執行（經 `gate()`） | |
| 全域 | Ctrl+P | 歷史 | |
| 全域 | Alt+1、Alt+2、Alt+3 | 聚焦左欄（連線／資料庫切換）、編輯區、結果區 | |
| 全域 | Tab、Shift+Tab | 切窗格（編輯區以外） | |
| 全域 | Esc | 依 R102 的順序 | ★ 多兩格 |
| 全域 | Ctrl+O | 連線搜尋視窗 | ★ |
| 全域 | Ctrl+T | 新分頁 | ★ |
| 全域 | Ctrl+PgDn／Ctrl+PgUp、Alt+.／Alt+, | 下一個／上一個分頁 | ★ |
| 全域 | Alt+W | 關閉分頁 | ★ |
| 全域 | Ctrl+S | 套用視窗 | ★ |
| 全域 | Alt+E、F6 | 外部編輯器 | ★ |
| 全域 | Alt+M、Shift+F10 | 開焦點目標的選單 | ★ |
| 編輯區 | 方向鍵、Home、End、Ctrl+←／→、Ctrl+Home／End、PgUp／PgDn（加 Shift 選取）、Ctrl+A／C／X／V、Ctrl+Z／Y、Ctrl+Shift+Z、Ctrl+/、Tab、Shift+Tab、Enter、Ctrl+Space、Backspace、Delete、Ctrl+Backspace、Alt+Backspace、Ctrl+W、Ctrl+H | v0.1 R17-R24 | |
| 編輯區 | `.` | 照常插字，另外叫出欄位補全 | ★ |
| 連線窗格 | ↑↓、Enter | 移動、連線（群組列上 Enter 收合） | ★ 群組列 |
| 連線窗格 | 可列印字元、Backspace | 過濾 | ★ |
| 資料庫窗格 | ↑↓、Enter | 移動、切庫／預覽（節標題收合、函式開定義） | ★ 新列種 |
| 資料庫窗格 | d、c | 看定義、複製名稱 | ★ |
| 結果區 | 方向鍵、PgUp／PgDn、Home／End、Ctrl+Home／End、Enter、c、C、J | v0.1 R27-R30 | |
| 結果區 | e、F2 | 編輯儲存格 | ★ |
| 結果區 | Delete | 標記刪除／取消 | ★ |
| 結果區 | Ctrl+Z | 撤掉上一筆暫存 | ★ |
| 結果區 | E | 匯出到檔案 | ★ |
| 確認視窗 | y／其他 | 執行／取消 | |
| 預覽視窗 | y／其他（含 Enter、Esc） | COMMIT／ROLLBACK | ★ |
| 套用視窗 | y／d／其他 | 套用／全部捨棄／返回 | ★ |
| 編輯視窗 | Enter、Alt+Enter、Ctrl+N、Esc，其餘同編輯區 | 確定、換行、設為 NULL、取消 | ★ |
| 匯出視窗 | Tab、Enter、Esc，其餘同編輯區 | 切格式、匯出、取消 | ★ |
| 定義視窗 | c、i、Enter、↑↓、PgUp／PgDn | 複製、插入、關閉、捲動 | ★ |
| 連線搜尋視窗 | 可列印字元、Backspace、↑↓、Enter、Esc | 過濾、移動、連線、關閉 | ★ 過濾 |
| 歷史、儲存格視窗、選單、補全 | 不變 | | |

刻意不用：Ctrl+W、Ctrl+H（編輯器刪字）；Ctrl+E（readline 行尾習慣）；Ctrl+I、Ctrl+M、Ctrl+J、Ctrl+[（舊編碼等於 Tab、Enter、換行、Esc）；Ctrl+B（tmux prefix）；Ctrl+Tab、Ctrl+Shift+*（需要 keyboard enhancement 才收得到）。

### 滑鼠

| 位置 | 左鍵 | 雙擊 | 右鍵 | 其他 | 新 |
| ------ | ------ | ------ | ------ | ------ | ---- |
| 工具列 | 執行、取消（連線中也可）、歷史、連線搜尋 | 執行忽略 | — | hover 反白 | ★ 取消條件 |
| 連線列 | 選取並連線（使用中不重連） | 忽略 | 連線、複製名稱 | 滾輪 | |
| 群組列 | 收合／展開 | 忽略 | 只聚焦 | | ★ |
| 連線框標題 `[x]` | 清除過濾 | | | | ★ |
| 資料庫列 | 切庫 | 忽略 | 只聚焦 | 滾輪 | |
| 節標題 | 收合／展開 | 忽略 | 只聚焦 | | ★ |
| 資料表、檢視、具體化檢視 | 選取並展開欄位 | 預覽 | 選單（檢視多「看定義」） | | ★ 檢視 |
| 函式、程序 | 選取 | 定義視窗 | 看定義、複製名稱、重新載入 schema | | ★ |
| 分頁標籤 | 切換並聚焦編輯區 | | 新分頁（同連線）、關閉分頁 | 中鍵關閉 | ★ |
| `[+]`、`x`、`<`、`>` | 新分頁、關閉、上一個、下一個 | `[+]`、`x` 忽略 | | | ★ |
| 編輯區 | 定位、拖曳選取 | 選字（三擊選行） | 剪下、複製、貼上、全選、執行選取範圍、用外部編輯器開啟 | | ★ 選單項 |
| 儲存格 | 選取 | 儲存格視窗 | 複製值、複製整列、複製欄名、複製全部 CSV／JSON、編輯…、設為 NULL、標記刪除此列／取消刪除、復原此格、套用修改…、匯出到檔案… | 滾輪 | ★ 選單項 |
| 表頭 | 排序 | 照常前進 | 複製欄名、複製全部 CSV／JSON、匯出到檔案… | | ★ 選單項 |
| 結果區下框 | `[ 套用 N 處 ]`、匯出中的 `[ 取消 ]` | | | | ★ |
| 儲存格視窗 | `[ 編輯 ]`（可編輯時） | | | 滾輪、點外關 | ★ 按鈕 |
| 預覽視窗 | `[ COMMIT (y) ]`、`[ ROLLBACK ]`、執行中 `[ 取消 ]` | COMMIT 忽略 | | 點外 = ROLLBACK | ★ |
| 套用視窗 | `[ 套用 (y) ]`、`[ 全部捨棄 (d) ]`、`[ 返回 ]` | 套用忽略 | | 點外 = 返回 | ★ |
| 編輯、匯出視窗 | 按鈕、格式選項、輸入框定位與拖曳選取 | `[ 匯出 ]` 忽略 | | 點外 = 取消 | ★ |
| 定義視窗 | `[ 複製 c ]`、`[ 插入編輯區 i ]` | | | 滾輪、點外關 | ★ |
| 連線搜尋視窗 | 連線、`[x]` 清除 | | | 滾輪、點外關 | ★ `[x]` |

## 設定與檔案變更

### `~/.config/dbee/connections.json`（檔案 600、目錄 700）

新增四個選填欄位，寫出時 `omitempty`：

```json
[
  {"id": "shop-prod", "name": "shop-prod", "type": "postgres", "group": "shop", "prod": true,
   "url": "postgres://app@db.example.com:5432/shop?sslmode=require",
   "password_cmd": "gcloud secrets versions access latest --secret=db-password"},
  {"id": "shop-replica", "name": "shop-replica", "type": "mysql", "group": "shop", "read_only": true,
   "url": "app@tcp(replica.example.com:3306)/shop?tls=true",
   "password_cmd": "security find-generic-password -s shop-replica -w"},
  {"id": "shop-staging", "name": "shop-staging", "type": "mysql", "preview_writes": true,
   "url": "app:dev@tcp(127.0.0.1:3306)/shop"}
]
```

- `group`（string）：單層群組名。
- `read_only`（bool）：每連線唯讀。
- `password_cmd`（string）：取密碼的指令。
- `preview_writes`（`*bool`）：沒寫時等於 `prod`。
- `Connection` 另加 `CmdAllowed bool`（`json:"-"`，零值 false 即拒絕；`Load` 依 R23 檢查通過才設 true；db 的 `Open`、`Clone`、重跑三處判斷）。取代修訂 2 的 `CmdBlocked`：零值要是安全的那一邊。密碼不進 `Connection`，因為它會被 `writeJSON`、`dbee-testdb` 序列化，也會被複製進 UI。

### `~/.config/dbee/settings.json`（新檔，使用者手改，dbee 不寫）

```json
{"row_limit": 1000, "preview_timeout_sec": 60}
```

不含秘密、不含指令，所以不檢查權限。檔案不存在用預設；壞掉或超出範圍時用預設並在狀態列提示。

### `~/.local/state/dbee/`（目錄 700）

| 檔案 | 變更 |
| ------ | ------ |
| `ui.json` | 加 `collapsed_groups`（字串陣列），`version` 維持 1；讀取時丟掉已不存在的群組；`saveUI` 改寫整份 `uiState`，拖曳與收合共用 |
| `tabs.json`（新） | `{"version": 1, "active": 0, "tabs": [{"conn_id": "shop-replica", "sql": "SELECT 1;"}]}`，0600，先寫暫存檔再 rename；只存連線 id |
| `buffer.sql` | `tabs.json` 不存在時讀一次；離開時仍寫入目前分頁的 SQL，供降回 v0.1 使用 |
| `history.jsonl` | 格式不變；多記預覽的每一句、`COMMIT`／`ROLLBACK`、就地編輯套用的參數化 SQL（值不落地）；含 `IDENTIFIED`／`PASSWORD` 記號的語句只留標記（R106） |
| `edit-XXXX/query.sql`（暫存） | `$EDITOR` 用，0700／0600，用完整個目錄刪掉 |

匯出檔權限 0600。節收合狀態只放記憶體。`password_cmd` 不寫任何快取檔。state 目錄已存在時收緊到 0700（R107）。`buffer.sql`、`tabs.json` 原樣保存編輯區內容，語句裡自己打的密碼也在裡面（R101、README）。

### 程式介面

```go
// db.Session 新增（既有的 Exec、Schema、UseDatabase、Dialect、Close 不變）
ReadOnly() bool
Clone(ctx context.Context) (Session, error) // 同連線、同密碼、連線預設資料庫的新 session；認證失敗（1045、28P01）時照 R22 的條件改跑一次 password_cmd
Begin(ctx context.Context) error    // 已在交易中回 ErrInTx；之後 s.conn 一被設成 nil 或換新，就標成交易已中斷（R33）
Commit(ctx context.Context) error   // 交易已中斷或送出前連線已斷：不送出，回 ErrSessionReset；送出後才斷線：回 ErrCommitUnknown
Rollback(ctx context.Context) error // 交易已中斷時不送任何語句，只清掉標記
InTx() bool                         // 交易已中斷時為 false
Stream(ctx context.Context, q string, row func(cols []string, vals []*string) error) error
TableMeta(ctx context.Context, table string) (*TableMeta, error) // 欄型別、能否 NULL、產生欄、主鍵或唯一鍵；PostgreSQL 在固定連線解析出 schema，回傳 Ref（R45）
ApplyTx(ctx context.Context, stmts []Stmt) error                // 已在交易中回 ErrInTx、不送語句；識別字由 db 加引號，值走參數；任一步遇到重置就中止、不 COMMIT，回傳前清掉中斷標記（R45）
Definition(ctx context.Context, o Object) (string, error)

// db.Schema 新增欄位（Tables 不變，仍是所有有欄位的關聯）
Objects []Object // 依 Kind、Schema、Name、Args 排序
NonTx   []string // MySQL 非交易引擎的表

type ObjKind int // ObjTable, ObjView, ObjMatView, ObjFunc, ObjProc
type Object struct{ Kind ObjKind; Schema, Name, Args string }

var ErrReadOnly = errors.New("唯讀連線，語句未送出")
var ErrCommitUnknown = errors.New("COMMIT 送出後連線中斷，無法確認是否已提交")
var ErrInTx = errors.New("session 已在交易中，語句未送出")

// 就地編輯的語句由 db 組，ui 不拼 SQL、不加引號（R45）
type Ref struct{ Schema, Name string }          // TableMeta 解析出的表
type Cell struct{ Col string; Val *string }     // 值一律是文字參數（R41）
type Stmt struct{ Op StmtOp; Ref Ref; Set, Key []Cell; Want int } // StmtOp: OpUpdate、OpDelete
func (s Stmt) Literal(d Dialect) string                  // 只給套用視窗顯示（R44）
func (s Stmt) Param(d Dialect) (sql string, args []any)  // 實際送出與寫歷史（R35）
```

- `db.Open` 先判斷 `CmdAllowed`（R23；`Clone` 與重跑同樣先判斷），再在內部依 R20 呼叫 `config.RunPasswordCmd(ctx, cmd)`；`session` 新增 `pw`（只在記憶體）與 `poolMu sync.RWMutex`（保護 PostgreSQL `UseDatabase` 換掉 `s.db` 的那一下，`kill()` 與 `Definition` 拿讀鎖）。
- `sqlparse` 新增 `ReadOnlyOK`、`TxControl`、`DMLKind`、`HasWhere`、`SimpleSelect`，以及容錯掃描器 `Sources`、`QualifierAt`；`tokens()` 由 T2 在 `lex.go` 新增（建在 `profile.lex` 上，保留大小寫、`.`、`,`、括號與引號識別字），T13 的容錯掃描器沿用它。
- `history` 寫入前依 R106 判斷記號（用 `sqlparse` 新的 `tokens()`）；所有 state 目錄一律走同一個建立函式（R107，涵蓋 `history.go`、`app.go`、`uistate.go` 三處 `MkdirAll`）。
- `editor` 新增 `ReplaceRange(start, end int, s string)`（一次 `pushUndo`，替換後選取新內容）；`typeText` 遇到 `.` 叫出補全。
- `ui` 新增 `tab` 結構、`gate()`、`fuzzy.go`、`conns.go`、`extedit.go`；overlay 新增 `ovPreview`、`ovApply`、`ovEdit`、`ovExport`、`ovDef`；`treeItem` 加 `kind`（itDB、itSection、itObject）與 `obj`。

## 與 v0.1、滑鼠規格的相容性

保持不變：v0.1 R11-R32 與 mouse R1-R57 的按鍵、點擊、多擊、穿透保護與 Esc 前三格的順序，除了下表。

| 舊條目 | v0.2 的變化 | 原因 |
| -------- | ------------- | ------ |
| v0.1 R4 | 主要狀態改存 `tabs.json`；`buffer.sql` 仍在離開時寫入目前分頁的 SQL | 多分頁；保留降版可用 |
| v0.1 R12 | 1000 改為 `row_limit`，預設仍 1000 | R68 |
| v0.1 R13、mouse R35 | Esc 多兩格（取消連線、清除過濾），「執行中」涵蓋預覽、套用、匯出 | R102 |
| v0.1 R14 | 正式庫確認之後可能接著預覽；確認仍在任何非唯讀語句送出前出現；確認視窗的鍵盤 y 開啟後 400ms 內忽略（既有測試若立刻送 y 要改用注入時間） | R26、R27、R31 |
| v0.1 R23 | 前綴級結果不變；多了子序列級、別名與 CTE 來源 | R93-R97 |
| v0.1 R25、mouse R5 | 換連線只作用在目前分頁；「使用中」以目前分頁判斷；有 `password_cmd` 時 Enter 會重跑指令 | R22、R55 |
| v0.1 R26、mouse R6-R9 | 資料庫底下多一層節標題，資料表縮排多兩格；畫面測試的左欄基準要改 | R80 |
| v0.1 R31 | 純 DML 成功後不再重載 schema | R91 |
| mouse R25 | 群組列、節標題比照資料庫列：右鍵只聚焦 | R13、R89 |
| `dbee-structure` | 本規格以該規格為前置：資料表（含 R83 的檢視）Enter、雙擊先開結構頁，使用中資料庫列可收合；v0.2 的左欄基準與選單測試以該規格之後的行為為準 | R83、R89 |
| mouse R47、R51 | 唯讀連線多「唯讀」標記，完整版門檻 64 欄 | R11 |
| mouse R49 | 取消在連線中也可用 | R103 |
| mouse R53、R56 | 有害目標與圖層改變的清單擴充 | R104 |
| 連線窗格框標題 | 有過濾或聚焦時標題不同 | R15 |
| 編輯區框標題 | `2 編輯區` 改為分頁標籤列 | R56 |

降回 v0.1 時：`read_only`、`password_cmd`、`preview_writes`、`group` 被忽略（唯讀不再擋寫入；沒有密碼的 URL 會連不上）；`tabs.json` 被忽略，`buffer.sql` 是最後一次的目前分頁。

## Architecture

### 分頁與狀態歸屬

- `App` 以值嵌入目前分頁：`App{tab; tabs []tab; cur int; …}`，既有欄位名不改，切換時先把嵌入值寫回 `tabs[cur]` 再換入新分頁。
- 分頁持有：`id`（第一個分頁是零值 0，之後從 1 起單調遞增、不重用）、`active`、`connSeq`、`connWait`、`connCancel`、`sess`、`schema`、`tree`、`treeList`、`expanded`、`collapsed`（節）、`cat`、`ed`、`res`（另記來源 SQL 與執行時的資料庫）、`running`、`switching`（切換資料庫或載入 schema 進行中，R26 第 1 關）、`cancel`、`reload`、`status`、`edits`、`unseen`、`savedConnID`。
- 全域持有：`w`、`h`、`focus`、`conns`、`connList`（游標、過濾、收合群組）、`ov`（含 `defSeq`）、`menu`、`now`、`clicks`、`guard`、`drag`、`hover`、檔案路徑、版面比例、`settings`、`extEdit`、`runEditor`。
- `Update` 是 value receiver，寫背景分頁前先 `slices.Clone(tabs)`。所有非同步訊息帶 `tabID`。

### 區域表

沿用 mouse 規格的純函式區域表：`regions()` 只看 `App` 狀態，繪圖與命中呼叫同一個幾何函式（比照 `confirmButtons()`、`histWindow()`），`View` 不把區域存回 model。

優先順序（上到下）：選單 > 彈出視窗（既有四種，加上預覽、套用、編輯、匯出、定義）> 工具列 > 分隔線 > 框上的按鈕（分頁列、連線框標題 `[x]`、結果區下框）> 窗格內容 > `regPane`。

| kind | 位置 | `idx` | 幾何來源 | 新 |
| ------ | ------ | ------- | ---------- | ---- |
| `regTabLabel` | 編輯區上框的分頁標籤（不含 `x`） | 分頁索引 | `tabBar(w)` | ★ |
| `regTabClose` | 標籤裡的 `x` | 分頁索引 | `tabBar(w)` | ★ |
| `regTabNew` | `[+]` | 0 | `tabBar(w)` | ★ |
| `regTabStep` | 退化時兩端的 `<`、`>` | -1、+1 | `tabBar(w)` | ★ |
| `regConnGroup` | 連線窗格的群組列 | `connRows()` 的顯示列 | `connRows()` | ★ |
| `regConnClear` | 連線框標題的 `[x]` | 0 | `connTitle(w)` | ★ |
| `regResBtn` | 結果區下框的 `[ 套用 N 處 ]`、匯出中的 `[ 取消 ]` | 按鈕種類 | `resFooter(w)` | ★ |
| `regOvBtn` | 新視窗的按鈕、匯出的格式選項、儲存格視窗的 `[ 編輯 ]` | 按鈕種類 | 各視窗的按鈕函式（同 `confirmButtons()`） | ★ |
| `regOvInput` | 編輯、匯出視窗的輸入框 | 0 | 各視窗的幾何函式 | ★ |
| `regPickClear` | 連線搜尋視窗搜尋列的 `[x]` | 0 | 搜尋列幾何（比照 `histWindow()`） | ★ |
| `regConnRow` | 連線列 | 從 `a.conns` 索引改成 `connRows()` 的顯示列（ADR-11） | `connRows()` | 改 |
| `regConnPickRow` | 連線搜尋視窗的列 | 仍是 `picks` 索引，`picks` 改帶連線 id | 不變 | 改 |
| `regTreeRow` | 資料庫、節標題、資料表、檢視、函式、程序列 | 仍是 `a.tree` 索引，動作依 `treeItem.kind` 分派 | `treeRows()` | 改 |

- 多分頁的影響：區域表只描述目前分頁。分頁列畫在編輯區上框（`l.edit.y`），這一行現在會落到 `regPane`（編輯區）；分頁區域排在 `regPane` 之前，點標籤才不會只聚焦。繪圖的 `tabBorder()` 與 `regions()` 都呼叫 `tabBar(w)`。版面公式不變，既有區域的座標一個都不動（ADR-10）。
- 和分隔線的關係：`regDivV` 佔 `lw-1`、`lw` 兩欄，蓋到連線框右上角與編輯區左上角。分頁列從 `╭─` 之後開始（x ≥ `lw+3`），連線框的 `[x]` 停在右上角之前（x ≤ `lw-2`），兩者都不和 `regDivV` 重疊；`regDivH` 只在編輯區下框與結果區上框，碰不到分頁列與結果區下框。
- 選單或彈出視窗開著時，`regions()` 在前面就回傳了，分頁區域根本不存在，滑鼠碰不到分頁列；這是 R54 在滑鼠這一側的結構保證。鍵盤這一側（Ctrl+T、Ctrl+PgDn／PgUp、Alt+.／Alt+,、Alt+W）要在按鍵處理另外檢查。
- 中鍵：現在中鍵 press 走 `a.mouse()`，只聚焦指標底下的窗格；編輯器只處理左鍵 press（`editor/keys.go`）。新增的分支只在命中 `regTabLabel`、`regTabClose` 時關閉分頁（R52），其他位置維持現狀；計數與 guard 照 R104。
- 50x14：`tabBar()` 依 R56 退化後只回傳實際畫出的矩形，被縮掉的標籤沒有區域；新視窗的按鈕回報裁切後的座標（R105）。

### 執行閘門

```
入口（鍵盤、工具列、選單、預覽表、帶回後的 Ctrl+R）
 -> gate(stmts)
    1 執行中／連線中／切庫或載入 schema 中 -> 擋
    2 有暫存修改              -> 套用視窗
    3 唯讀且有 !ReadOnlyOK    -> 擋（不寫歷史）
    4 全唯讀                  -> start
    5 正式庫                  -> ovConfirm --y--> (preview_writes 且可預覽) ? 預覽 : start
    6 preview_writes 且可預覽 -> 預覽
    7 preview_writes 不可預覽 -> ovConfirm(原因) --y--> start
    8 其他                    -> start
 db 層：唯讀 session 對 !ReadOnlyOK 回 ErrReadOnly（第二道）
 server：session 唯讀旗標（第三道），每句後讀回（第四道）

就地編輯套用：gate 1、3 -> 套用視窗（正式庫時就是確認）--y--> ApplyTx（db 層：已在交易中回 ErrInTx）
匯出：只收唯讀語句，不經 2、5-8
```

## ADR

### ADR-1: 核心原則怎麼落地

- 決策：每個新功能都要在「核心原則」表裡有鍵盤與滑鼠兩格，TESTS 逐列驗。只在選單裡的項目（復原此格、插入 SELECT 範本、重新載入 schema、設為 NULL）用 R3 的 Alt+M／Shift+F10 補上鍵盤路徑，順便讓滑鼠規格既有的選單項目也有鍵盤路徑。
- 為什麼兩個鍵：Shift+F10 是 Windows 與 GNOME 的慣例，但 Mac 筆電要按 fn；Alt+M 在 Option 設成 Meta 時可用，條件和現有 Alt+1/2/3 相同。這和 Alt+E 配 F6 是同一套做法。
- 裁決（編輯稿未決 2）：採用全域開選單鍵，不只是加分項。
- 裁決：分頁選單原本的「關閉其他分頁」沒有鍵盤路徑，開選單鍵也碰不到分頁列，所以拿掉；要關多個就連按 Alt+W。
- 裁決：連線窗格打字過濾、儲存格新值、匯出路徑本質上要打字；它們的滑鼠替代分別是群組收合加滾輪、`[ 設為 NULL ]`、預設路徑。
- 守門不是模式：有暫存修改時按 Ctrl+R 會開套用視窗，Ctrl+R 的意思沒變（ADR-13）。

### ADR-2: 按鍵分配與衝突裁決

- 決策：照「按鍵與滑鼠總表」分配。三份設計稿沒有搶同一個鍵，衝突在範圍與攔截順序：
  1. 裁決：編輯稿的 `d`、`c` 原本寫「左欄聚焦時」，但連線稿把連線窗格的可列印鍵全拿去過濾。`d`、`c` 收窄到資料庫窗格；連線窗格要複製名稱走 Alt+M 選單。
  2. 裁決：編輯器的 `move()` 會把 `alt+` 改成 `ctrl+`，Alt+M 若漏進編輯器會變成 Ctrl+M（Enter）。所有新的全域鍵在 `key()` 進編輯器之前就攔下（R5），用測試逐鍵確認編輯區內容不變。
  3. `c` 在結果區、資料庫窗格、定義視窗都是「複製」，意思一致。
  4. Ctrl+S：raw mode 會清掉 IXON，應該收得到（依 x/term 原始碼推論，未實測）；收不到時還有 `[ 套用 N 處 ]` 與選單。
  5. Ctrl+PgUp／PgDn 常被 GNOME Terminal、Konsole 吃掉，所以另給 Alt+.／Alt+,。
- 取捨：Ctrl+O、Ctrl+P 在 VS Code 內建終端機可能被攔，can't confirm；工具列按鈕是保底。

### ADR-3: Esc 與取消的單一順序

- 決策：R102 一條鏈。前三格維持 mouse R35 的順序，在「取消執行中查詢」之後插入「取消連線中」，「關浮窗」照舊，最後加「清除連線過濾」；「執行中」擴充為查詢、預覽執行、套用、匯出，都只看目前分頁。
- 裁決（編輯稿未決 1）：有視窗開著又有查詢在跑時，Esc 仍先取消查詢，不改成先關視窗。改了要動 v0.1 R13 與 mouse R35，而且定義視窗、儲存格視窗都有 Enter 與點外面可以關。
- 裁決：預覽等待決定時 Esc 不是單純關窗，而是 ROLLBACK，和「其他鍵都是 ROLLBACK」一致。
- 工具列 `[ 取消 ]` 的可用條件跟著 R102 第 3、4 格走（R103），這會修改 mouse R49。

### ADR-4: 執行閘門與正式庫確認

- 背景：寫入預覽稿讓正式庫「以預覽取代確認」，按下執行就在交易裡先跑、最後才問 COMMIT；它自己把這點列為未決。硬規則是「正式庫非唯讀語句的現有確認不能被新功能繞過」。
- 選項：(a) 預覽取代確認；(b) 先確認，再預覽，最後決定 COMMIT；(c) 正式庫一律不預覽。
- 決策：(b)。不變量寫成「正式庫上，使用者按 y 之前，任何非唯讀語句（含 `BEGIN`）都不會送出」（R27），測試斷言送出順序，不只算視窗次數。確認視窗寫明「按 y 後在交易中執行，看完影響筆數再決定 COMMIT」，兩次 y 問的是不同的事。
- 為什麼不選 (a)：交易裡先跑仍有回不去的副作用（sequence 用掉、觸發器寫非交易表、FDW、持有鎖），這就是繞過確認。為什麼不選 (c)：正式庫最需要先看影響筆數。
- 裁決：連線稿把唯讀檢查放在 `execute()` 與 `start()` 兩處，寫入預覽稿要求只有 `gate()` 能呼叫 `start()`。合併成一個 `gate()`，唯讀是第 3 關；第二道防線改由 db 層的 `ErrReadOnly` 負責，不在 `start()` 重複。閘門骨架（唯讀加既有確認）在 M1 落地，預覽在 M3 加進去，`execute()`／`start()` 只重構一次。
- 裁決：外部編輯器帶回、定義視窗插入都不執行；之後按 Ctrl+R 一樣經過 `gate()`。
- 取捨：正式庫寫入在 `preview_writes` 開時要按兩次 y。能不能省掉第一次，列為未決 1。
- 安全審查（A）：維持兩次。省掉第一次，語句就未經同意在正式庫執行，持鎖最長 60 秒，sequence、觸發器、FDW 的副作用不回滾。補強寫進 R31：預覽執行中的 y 一律忽略、400ms 從最後一次被忽略的 y 重新起算；確認視窗與套用視窗的鍵盤 y 也有 400ms 保護（原本只有點擊有）。

### ADR-5: 唯讀分四層，用來防手滑，不是權限邊界

- 選項：(a) 只靠用戶端 sqlparse；(b) 只設 server 旗標；(c) 兩邊都做；(d) 要求唯讀帳號。
- 決策：(c)，README 另外建議正式環境搭配 (d)。四層：`gate()` 先擋、訊息清楚（R26）；db 層再擋，新路徑忘了檢查也送不出去（R9）；server 旗標接住 parser 看不出的副作用，例如 `nextval`（R6）；每句後讀回，抓出 `"set_config"`、`U&"…"` 這類 parser 看不到、卻把旗標關掉的寫法（R7）。PostgreSQL 改 default 旗標只影響下一個交易，同一句裡的寫入仍被擋，所以每句後讀回能補上缺口（推論，T6 用測試驗）。
- 旗標在 `connect()` 裡用 SET 設定並讀回，不用 connector 參數：`connect()` 是 Open、重連、切庫三條路的交會點，改一處全涵蓋，讀回失敗就 fail closed；connector 參數會讓取消用的副連線也唯讀，而且 PgBouncer 會拒絕不認得的 startup 參數。
- 放行規則只用 `ReadOnlyOK`：`IsReadOnly` 加子字串黑名單，另外放行單獨的 ROLLBACK，讓 `ErrTxAborted` 的提示永遠能照著做。代價是唯讀連線不能 `SET search_path`、`BEGIN READ ONLY`（未決 4）；註解提到 `set_config` 也會誤擋；`IsReadOnly` 的 `writeWords` 含 REPLACE、SET、INTO，所以 `SELECT REPLACE(name, 'a', 'b') FROM hotel` 在唯讀連線會被擋、匯出也會拒絕（一般連線只是多一次確認）。這些誤擋方向都安全，這輪不放寬 `IsReadOnly`（v0.1 R15「無法判斷者一律視為寫入」）。
- 裁決：`Stream`（匯出）在唯讀 session 上也要 `ReadOnlyOK` 與每句後讀回（R7、R9）。取定義走 pool 連線，那條連線沒有唯讀旗標；它只跑固定的 `SHOW CREATE`、`pg_get_*def`，不送使用者語句，可以接受。
- 取捨：唯讀連線每句多一次來回。
- 定位（安全審查 S13）：「server 端強制」不是權限邊界。旗標是 session 變數，session 自己改得回來，只防手誤，真正的邊界是帳號權限；R11、README 都直接這樣寫。
- PgBouncer transaction pooling 不跑 `server_reset_query`，session 層的 SET 會留給下一個用戶端（S8）。所以 R7 發現被關時關連線、不重設（重設等於每跑一句多污染一條後端連線）；README 寫明這種連線不要開 `read_only`（T29）。
- 讀回的細節（S12）：失敗的語句之後也讀回，因為失敗的那一句仍可能已改掉旗標；讀回用 `SHOW`，不受 search_path 影響。MariaDB 的 `/*M! */`、`NO_BACKSLASH_ESCAPES`、`standard_conforming_strings=off` 延後（見非目標）。

### ADR-6: password_cmd 的執行方式與設定檔權限

- 選項：(a) argv 陣列不經 shell；(b) `$SHELL -lc`；(c) `/bin/sh -c`。
- 決策：(c)。能用管線與 `$HOME`、行為可預期；(b) 會載入 rc、慢、可能印東西；(a) 在 JSON 裡難寫。PATH 沿用啟動 dbee 時的環境。
- 執行細節：`exec.CommandContext` 加 `SysProcAttr{Setsid: true}`；`cmd.Cancel` 對 `-pid` 送 SIGKILL，連背景孫程序一起殺；`WaitDelay = 1s`，避免孫程序握著 pipe；stdout 接上限 4 KiB 的 writer。沒有控制終端機，要開 `/dev/tty` 問密碼的工具會直接失敗，不會跟 TUI 搶鍵盤。Windows 回傳「不支援 password_cmd」（build tag）。
- 權限分兩級：只是讀得到照 v0.1 給 warning；別人寫得到（g/o 可寫、或擁有者不是自己）才停用 `password_cmd`（R23）。有了 `password_cmd`，設定檔等於可執行的程式碼，該擋的是「別人改得到」；用 dotfile repo 加 symlink 管設定檔很常見，git 不保存 600 權限，只是讀得到不該讓功能失效。檢查前先 `EvalSymlinks`，檔案與它實際所在的目錄都看。
- nvim-dbee 匯入改成欄位白名單（R18），不讓沒人檢查過權限的來源檔把指令帶進來。
- 安全審查 S11：讀檔與檢查對同一個 fd，沒有先讀後 `Stat` 的空窗；`CmdAllowed` 零值是拒絕，漏接新路徑時是「不跑指令」而不是「照跑」，所以 `Open`、`Clone`、重跑三處都要判斷；`password_cmd` 的工作目錄固定為家目錄，避免相對路徑的指令在 dbee 的啟動目錄（可能是別人的專案）裡跑。

### ADR-7: 密碼生命週期與分頁

- 衝突：連線稿把密碼綁在 session、切換連線就重跑；寫入預覽稿假設密碼快取到程式結束，否則每按一次 Ctrl+T 就重跑一次。
- 選項：(a) 只放 session，每個新 session 都重跑；(b) 程序層級快取，以連線 id 為鍵；(c) 只放 session，新 session 從同連線的現存 session `Clone`。
- 決策：(c)。`Clone` 一律開在連線的預設資料庫，要沿用資料庫的呼叫端（R50）自己再 `UseDatabase`；認證失敗時改跑一次 `password_cmd`，拿到過期密碼的捐贈 session 不會讓新連線卡死。`Clone` 在 db 層內複製 driver 設定（含密碼），密碼不離開 db 套件，也不多一個快取結構；同連線只要還有一個 session 活著就不重跑，最後一個關掉密碼就消失。在使用中連線按 Enter 是手動重取密碼的入口，密碼輪替後照做。
- 裁決：「開始另一個連線就取消前一個」改成每個分頁各自計算（`connSeq`、`connCancel` 在 `tab` 裡），分頁 2 連線不會取消分頁 1 的連線。
- 安全審查 S7：副連線與取定義遇到認證錯誤就停，不重試；過期的密碼每秒重試一次會鎖掉設了 `FAILED_LOGIN_ATTEMPTS` 的帳號（鎖的是帳號，不只這條連線）。
- 安全審查 C：`Clone` 認證失敗就重跑指令，現在就套用「只認 1045／28P01、最多一次且新舊相同不再連、吃呼叫端 ctx、走同一個 `RunPasswordCmd`」；`kill()`、取定義、交易中的重連不重跑。自動重連是否也重跑指令見未決 5。
- 取捨：從 `tabs.json` 還原、還沒有任何 session 的分頁，第一次連線會跑指令；同一條連線的多個分頁若在不同時間按 Enter 重取，可能拿著不同版本的密碼。短效 token 過期後自動重連會失敗，要手動按 Enter（未決 5）。Go 字串沒辦法清零，只能保證不落地、不顯示。

### ADR-8: 錯誤遮蔽收在 db 邊界

- 衝突：寫入預覽稿與物件樹稿都寫「錯誤先經 `db.Sanitize`」，但 `Sanitize(msg, config.Connection)` 只會從 URL 推密碼，看不到只存在 session 裡的 `password_cmd` 密碼。
- 決策：db 套件對外回傳的每個錯誤，在 db 內就用 `s.wrap()` 遮好（R101），`wrap()` 同時遮 URL 密碼與 session 密碼的四種編碼。`Open`、`Clone` 失敗時 session 還不完整，也在 db 內遮好再回傳。UI 不再自己呼叫 `Sanitize`；`Sanitize` 保留給沒有 session 的情境。ADR-8 落地時要拿掉 `ui/app.go` 裡現有的三處 `Sanitize` 呼叫（連線、載入 schema、執行完成的錯誤；T7），`UseDatabase` 也要遮（S10）。
- 驗證：讓 URL 含密碼與用 `password_cmd` 的連線，分別在每個方法上失敗，斷言狀態列、視窗、`history.jsonl` 都不含任一種形式的密碼。測試密碼用含 `@:/%+ '` 的字串，四種編碼才各不相同。

### ADR-9: 分頁結構與狀態歸屬

- 選項：(a) 所有分頁共用一條 session；(b) 每個分頁一條；(c) 同連線的分頁共用一條。
- 決策：(b)。(a)(c) 會讓一個分頁的預覽交易或使用者自己的 BEGIN 把別的分頁語句吞進同一個交易，查詢也得全域排隊。代價是正式庫最多多出 8 條連線。
- 存放：`App` 以值嵌入目前分頁，欄位名不改（含 `active`），既有測試的 `a.sess`、`a.res`、`a.ed`、`a.treeList` 照樣編譯（見 Architecture）。`docs/specs/dbee-structure/` 新增的結果區分頁狀態（`tableView`）與資料庫收合狀態（`treeCollapsed`）一併歸分頁，T1 抽出時要帶走。`docs/specs/dbee-content-filter/` 再加入篩選文字、頁碼、排序狀態、總筆數與計數狀態（`tableView` 內），T1 抽出時同樣要帶走。
- 裁決：物件樹稿說補全目錄「所有分頁共用」，寫入預覽稿說各分頁獨立。每個分頁可以連不同連線或資料庫，所以 `cat` 歸分頁；預先建索引在各自的 `set()` 做。
- 裁決：節收合跟著資料庫樹歸分頁；取定義的序號 `defSeq` 跟著 overlay 歸全域，回應另外比對分頁 id 與 session；外部編輯器的開啟記錄 `extEdit` 歸全域（同時只會有一個），記下分頁 id；連線過濾與群組收合歸全域。
- 裁決（寫入預覽稿未決 5）：新分頁切到來源分頁目前的資料庫。從同一條連線開新分頁，多半是想接著在同一個庫查；SET、search_path、交易不沿用。
- 裁決（寫入預覽稿未決 4）：有查詢、匯出或連線在跑的分頁不能關，直接拒絕並提示 Esc，不另開確認視窗。
- 順序：分頁結構抽出（T1）排在所有會改 `internal/ui` 的任務之前。若先做別的功能，每個新增的非同步訊息（連線取消、取定義、匯出進度）都得事後補 `tabID`；先抽結構，之後的任務直接寫對。T1 只有 1 個分頁、行為不變，既有測試一行都不改就要全綠；既有測試直接送不帶 `tabID` 的 `schemaMsg`、`execDoneMsg`，所以第一個分頁的 id 定為零值 0，這些訊息自然送到它。

### ADR-10: 分頁列放在編輯區上框

- 選項：(a) 工具列下方新增一整列；(b) 畫在編輯區方框的上框；(c) 擠進工具列右側。
- 決策（寫入預覽稿未決 2）：(b)。不佔列、不動版面公式與 `toolbarFullMin`，既有座標全不變。(a) 讓 50x14 的本體從 12 列變 11 列，現有滑鼠測試的 y 座標全部再 +1；(c) 工具列短版已佔 35 欄。
- 缺點：看起來像只切換編輯區；靠標籤顯示連線名、左欄游標跟著切換（R19）來彌補。上框改由 `tabBorder()` 分段上色，不能再對整行套 `st.Render`。
- 分頁標籤不顯示唯讀（寬度有限），工具列與左欄有。

### ADR-11: 連線分組與打字過濾

- 過濾選項：(a) 按 `/` 進入過濾模式；(b) 窗格裡常駐輸入框；(c) 聚焦就能打字、字串顯示在框標題，另有 Ctrl+O 搜尋視窗。
- 決策：(c)。沒有模式切換，和歷史視窗的打字過濾同一套；50x14 時連線窗格只有 3 列內容，不能再花一列。(a) 是模式，違反核心原則。
- 取捨：啟動時焦點在連線窗格，以為自己在編輯區打字的人會打進過濾；標題與「沒有符合的連線」看得出狀況，按一次 Esc 清掉。
- 分組選項：巢狀路徑、單層 `group`、只過濾不分組。決策單層 `group`：幾十條連線夠用，資料模型只多一個字串；沒分組的連線放最前面，不用 group 的人畫面不變。過濾時不畫群組列，改用和 Ctrl+O 同一個 `connMatches()` 的排序，避開「收合群組裡有符合項目」的邊角。
- 游標：`connList.cur` 改成 `connRows()` 的顯示列索引，群組列也選得到；過濾、收合、重載、切分頁之前先記下選中的 key（連線 id 或群組名），之後再找回來，找不到落在第一列。
- 裁決：`fuzzyScore` 從 `overlay.go` 搬到 `ui/fuzzy.go`，連線過濾與補全共用，先於兩邊的任務抽出（T5）。

### ADR-12: 寫入預覽的範圍

- 選項：(a) 交易裡真的執行再決定；(b) 只用 EXPLAIN 估列數。
- 決策：(a)。EXPLAIN 估計不準，MySQL 對 UPDATE 也給不出筆數。
- 可預覽條件（R29）把這幾種情況退回「先確認」：MySQL 會隱式提交的語句、PostgreSQL 不能在交易內跑的語句、使用者自己開的交易、沒有 WHERE 的大範圍寫入。MySQL 的交易狀態 driver 不公開，用戶端追蹤 BEGIN、COMMIT、隱式提交；`SET autocommit=0` 之後一律當成在交易中。漏判時退回先確認，安全但少了預覽。
- 進入預覽就立刻開視窗，不等跑完才跳：正在打字的人不會剛好按到 y，預覽也不可能落到背景分頁（R54 禁止切換）。
- 裁決（審查 blocker）：預覽交易中途 session 被重置時（例如 MySQL 截斷的 SELECT 觸發重連，或 `s.conn == nil` 時的靜默重連），後面的語句會在新連線以 autocommit 直接寫入，等於繞過 COMMIT 決定。所以 UI 迴圈看到重置就停、不呼叫 `Commit`，db 層也在 `Begin` 開的交易中斷後拒絕 `Exec`、`Stream`、`Commit`（R33）；和唯讀的 `gate()` 加 `ErrReadOnly` 是同一套兩層做法。只靠 UI 不夠：PostgreSQL 與 MySQL 在沒有交易的連線上 COMMIT 應該都會成功（PostgreSQL 只給 warning；推論，T25 用測試驗），漏判時使用者會看到「已提交」。
- 補充（安全審查 S2）：`Begin` 之後「`s.conn` 被設成 nil 或換新」的每個地方都要標記，不只列舉的兩條路：MySQL 截斷後重連失敗卻回成功（`SessionReset=false`、`s.conn` 已是 nil）、PostgreSQL `UseDatabase` 換連線都會讓下一句在新連線 autocommit。檢查排在重連之前，觸發重連的那一句也不送（R33）。
- 裁決：寫入預覽稿要求 COMMIT 後重載 schema，物件樹稿要求純 DML 不重載。可預覽的批次只有 DML，所以預覽的 COMMIT、ROLLBACK 都不重載（R34、R91）；使用者自己打的 COMMIT、ROLLBACK 照舊重載，因為不知道交易裡做了什麼。
- 取捨：預覽會真的執行，sequence／AUTO_INCREMENT 用掉不回收；觸發器寫別庫的非交易表、FDW、dblink 都不會回滾；持有鎖最多 `preview_timeout_sec` 秒，PostgreSQL 的 `idle_in_transaction_session_timeout` 可能先斷線，這時當作已回滾。

### ADR-13: 就地編輯：判定、套用即確認、暫存守門

- 判定選項：(a) driver 的欄位 metadata；(b) SQL 嚴格白名單加鍵 metadata；(c) 只比對結果欄名是否都在表裡。決策 (b)。(a) PostgreSQL 有 TableOID，但 go-sql-driver 不公開 org_table；(c) 會被 `SELECT name AS city FROM hotel` 騙。白名單排除 AS、運算式、DISTINCT、JOIN、逗號 FROM、GROUP BY、HAVING、UNION、子查詢、CTE 與沒有鍵的檢視，寧可少判。
- 鍵型別只限整數、字串、uuid，因為 `convert()` 對時間與二進位是有損轉換；WHERE 只用鍵，不做樂觀鎖，後寫的人贏。
- 套用採「先看 SQL 再執行」：每句該影響的筆數已知是 1，不符就整批回滾，不需要寫入預覽的「先跑再看」。
- 裁決：套用視窗在正式庫上就是那一次確認。它在任何語句送出前出現、只有 y 會執行、具備 `ovConfirm` 的全部保護（R44），符合 R27，所以不再另跳 `ovConfirm`。
- 裁決（寫入預覽稿未決 3）：原稿在有暫存修改時直接擋下執行，看起來像一種模式。改成開套用視窗（R46）：Ctrl+R 的意思不變，只是先處理會被新結果丟掉的修改，和編輯器的「未存檔」提示同一類；處理完由使用者重按，不自動接續，避免意外執行。
- 安全審查 S1：套用不能把使用者自己開的交易一起提交。PostgreSQL 在交易中再 BEGIN 只給 warning，之後的 COMMIT 會提交整個交易；MySQL 的 `START TRANSACTION` 隱式提交前一個交易。所以 R37 要求 session 不在交易中，`ApplyTx` 在 db 層再擋一次（`ErrInTx`）。
- 安全審查 S4：套用的 SQL 由 db 依方言組，識別字一律加引號、PostgreSQL 固定到解析出的 schema（R45）；保留字、大小寫混合與含引號的名稱都能正確套用，改 search_path 不會寫到別的 schema 的同名表。
- 安全審查 S5：MySQL 預設把 `\` 當跳脫字元，字面值只跳脫 `'` 時，視窗與歷史裡的 SQL 語意會和實際執行的參數不同；歷史改記參數化 SQL，值不落地，視窗字面值依方言跳脫（R44、R35）。
- 範圍：這輪做 UPDATE 與刪列，INSERT 留下一輪（未決 3）。

### ADR-14: 匯出與上限設定

- 連線選項：同分頁 session 或另開連線。決策同分頁 session：另開會丟掉 USE、SET、search_path，結果可能和畫面不同，還要再取一次密碼。匯出期間該分頁算執行中，要做別的事就開新分頁。
- 一律重跑語句，不輸出畫面上的列，因為畫面最多只有 `row_limit` 列。只收 `IsReadOnly` 的語句，所以 `SELECT REPLACE(…)` 這類被誤判成寫入的查詢不能匯出（ADR-5）。
- 裁決：外部編輯器會阻塞事件迴圈（ADR-15），所以匯出進度用原子計數器、由 250ms 的 tick 讀取，串流本身不送訊息；編輯器開著時背景匯出照常寫檔。
- 上限放 `settings.json`：使用者的意圖放 config 目錄，機器產生的狀態（`ui.json`、`tabs.json`）放 state 目錄；放 `connections.json` 則每個連線一份，太細。

### ADR-15: 外部編輯器

- 範圍選項：永遠開整個 buffer、只開目前語句、選取 > 目前語句 > 整個 buffer。決策最後一種，和 Ctrl+R 的範圍一致；要整個 buffer 先按 Ctrl+A。
- 暫存檔放 `StateDir()/edit-*`，不放共用的 `/tmp`；每次開一個子目錄，vim 的 swap 檔一起刪。不做啟動時清理，免得兩個 dbee 互刪。
- 叫起方式：`sh -c`（git 的做法），支援 `code --wait` 這類帶參數的值；不用 `strings.Fields`（處理不了引號），不用 tmux `display-popup`（只有 tmux 能用）。Windows 退回切字串、預設 `notepad`（不在實測範圍）。
- 按鍵 Alt+E 加 F6：和其他終端機 SQL 工具的慣例一致；F6 補 Option 沒設成 Meta 的 Mac。
- 裁決：`ExecProcess` 阻塞事件迴圈，所以只在目前分頁有查詢或連線在跑時拒絕（編輯器開著時 Esc 送不到 dbee）；背景分頁的工作照跑，結果等回來再送達，匯出靠 ADR-14 的原子計數器不受影響。預覽與套用視窗是模態的，Alt+E 進不去，不會在交易掛著時開編輯器。
- 裁決（編輯稿未決 3）：不加工具列按鈕，滑鼠入口是編輯區右鍵選單，`toolbarFullMin` 不動。

### ADR-16: 物件樹

- 分節選項：(a) 平鋪加種類標記；(b) 節標題是可選取的項目；(c) 節標題只顯示不可選取。決策 (b)：(a) 不能收合，上千個函式會把資料表擠出畫面；(c) 要改 `rowOf`、`totalRows`、`treeFix` 的換算，而且鍵盤收合不了。代價是資料表多縮兩格，舊的左欄畫面測試要改（相容性表）。
- 載入時機：名稱與種類跟著 schema 一起載入，定義按需取。連線時就載定義太大，展開時才查會閃。
- 取定義用 pool 的另一條連線（同 `kill()`）：用固定連線會跑在使用者的交易裡，PostgreSQL 交易中取定義失敗會讓整個交易 aborted，而且查詢執行中看不了。代價是多一條閒置連線、MySQL 要寫 `db`.`name` 全名、要補 `poolMu`。
- PostgreSQL 改用 `pg_catalog`：information_schema 看不到具體化檢視、大 schema 慢、會列出每個子分割區。物件用 `nspname`、`relname`／`proname`、identity arguments 綁參數查，不存 `oid::regclass` 文字（換連線或 `SET search_path` 後會找錯）。
- 裁決（編輯稿未決 4）：節收合不寫 `ui.json`，只放分頁記憶體；資料庫與節是動態的，存了也常對不上。
- 純 DML 不重載 schema（R91）：省掉大 schema 每次幾秒的重載；`CALL` 這類可能在裡面做 DDL 的，靠「判斷不出來就重載」兜住。

### ADR-17: 補全的別名與模糊排序

- 解析選項：完整 parser（GMS 的 vitess 只懂 MySQL，PostgreSQL 要 cgo 的 pg_query）或在 `profile.lex` 上寫容錯掃描器。決策掃描器：補全時語句幾乎都不完整，完整 parser 會直接失敗。只認 FROM／JOIN／UPDATE／INTO 後面的來源與 WITH 清單，漏判只會少補，不會補錯表。
- 排序選項：全部子序列打分、前綴級加限定字首的子序列級、只做前綴。決策中間那個：全部子序列會讓一個字母幾乎全中、v0.1 的順序也會亂；這樣 `hid` 找得到 `hotel_id`、找不到 `ship_id`。

### ADR-18: tabs.json 與 buffer.sql

- 決策：`tabs.json` 是主要來源；`buffer.sql` 只在 `tabs.json` 不存在時讀一次，不刪；離開時照舊寫入目前分頁的 SQL。
- 原因：降回 v0.1 時看到的是最後一個分頁，而不是升級前的舊內容。成本只是多寫一個小檔。

## 里程碑

### M1：連線與安全（不寫資料）

- 分頁結構抽出（單分頁）、`fuzzy.go`、唯讀四層、執行閘門骨架、連線分組與過濾、Ctrl+O 搜尋、`password_cmd`、連線取消、開選單鍵、`row_limit`。
- 價值最高、風險最低：都不會多寫資料，唯讀與 `password_cmd` 直接降低正式庫風險。
- 驗收：R1-R18、R20-R24、R25-R27 的閘門骨架部分（第 1、3、4、5、8 關）、R68、R101-R103、R106、R107。

### M2：日常（多分頁、匯出、外部編輯器、物件樹、補全）

- 多分頁行為與 `tabs.json`、串流匯出、`$EDITOR`、物件樹、模糊補全與別名。
- 驗收：R19、R49-R67、R69-R100，以及 R104、R105 的對應部分。

### M3：寫入（預覽、就地編輯）

- 交易 API、寫入預覽、就地編輯。最後做，因為它們會真的改資料；屬 risk trigger，實作完由獨立驗收者驗一次。
- 驗收：R25-R48 全部、R104、R105 剩下的部分。

## Rabbit Holes

1. `Update` 是 value receiver，背景分頁寫入前不 `slices.Clone(tabs)` 的話，舊 model 副本會共用底層陣列，出現「切回去結果不見了」這類難追的錯。
2. 編輯器的 `move()` 把 `alt+` 改成 `ctrl+`：新的 Alt 鍵只要漏進編輯器就會變成別的鍵，例如 Alt+M 變 Ctrl+M（Enter）。
3. `ExecProcess` 期間訊息通道阻塞：任何靠訊息推進的背景工作都會停住；匯出用原子計數器，預覽倒數只在模態視窗裡，不會遇到。
4. PostgreSQL 的 `set_config(..., false)` 只影響之後的交易，同一句仍被擋；別把「每句後讀回」改成「每批後讀回」。
5. GMS 的 `information_schema.tables.engine` 一律回 InnoDB，非交易引擎的退回條件只能在真的 MySQL 上驗。
6. `convert()` 會把二進位轉 hex、時間去掉小數秒，這些值不能拿來當 WHERE；鍵型別限制就是為了這個。
7. 從 `tabs.json` 還原時不能自動連線：每個分頁都連就會一次跑好幾個 `password_cmd`，而且使用者可能只是想看 SQL。

## Risks

| 風險 | 影響 | 緩解 |
| ------ | ------ | ------ |
| MySQL 的 server 端唯讀沒實測（GMS 不檢查） | README 不能宣稱 MySQL 已驗證 | 在真的 MySQL 8 與 MariaDB（`tx_read_only` 回退）手動驗一次再寫進 README |
| PgBouncer transaction pooling | session SET 會留給下一個用戶端，污染共用後端連線 | R7 發現被關時關連線、不重設；README 寫明這種連線不要開 `read_only`（T29） |
| 字串邊界在用戶端與 server 不一致（MariaDB `/*M! */`、`NO_BACKSLASH_ESCAPES`、`standard_conforming_strings=off`） | 用戶端解析可能把有副作用的語句放行 | 延後（S12）：要刻意構造才碰得到；唯讀只防手誤，第二道防線是 server 旗標加每句後讀回 |
| 預覽會真的執行 | sequence、觸發器、FDW 的副作用不回滾；持有鎖 | 正式庫先確認；可預覽條件排除高風險批次；倒數自動 ROLLBACK |
| MySQL 交易狀態只能用戶端追蹤 | 漏判 | 退回先確認 |
| 每分頁一條連線 | 正式庫最多 9 條 | 9 個上限；同連線用 `Clone` 不重跑指令 |
| 終端機吃掉 Ctrl+S、Ctrl+PgUp／PgDn、Shift+F10 | 少一個鍵 | 都有替代鍵或按鈕；tmux 實測記錄 |
| pgx 字串參數寫入 int、numeric、timestamp、jsonb | 型別錯誤要到套用才知道 | T25 整合測試逐型別驗 |
| GMS 原始碼 grep 不到 `CREATE FUNCTION`（未實測） | MySQL 函式沒實測 | 與程序共用路徑；在真的 MySQL 手動驗 |
| 編輯器自己的 swap、backup、shada 檔 | SQL 留在 dbee 管不到的地方 | SQL 本來就在 `buffer.sql` 與歷史，等級相同；密碼不進暫存檔 |
| Ctrl+Q 時殺 `password_cmd` 的 process group 只是盡力而為 | 極少數孫程序殘留 | Setsid 加 SIGKILL；tmux 實測檢查 `pgrep` |

## 未決問題（請 Miyago 決定）

1. 正式庫在 `preview_writes` 開時要按兩次 y（先確認，再 COMMIT）。若你認為「交易裡先跑、不提交」也算確認，可以省掉第一次；本規格照硬規則保守處理。
2. `preview_writes` 預設等於 `prod`：正式庫預設兩段式，其他連線預設直接執行。要不要改成全部預設關，由各連線自己開？
3. 就地編輯這輪只做改值與刪列，新增列留下一輪，可以嗎？
4. 唯讀連線會擋 `SET search_path`、`SET time_zone`、`BEGIN READ ONLY`。先擋，常用再加白名單？
   - 若選放行，必須照安全審查 B 的全部條件：(1) 只擴 `ReadOnlyOK`，不動 `IsReadOnly`（否則 SET 在正式庫不經確認），R62 改成匯出要兩者都成立；(2) 用新的 `tokens()` 對整句記號序列完全比對（`words()` 會丟掉逗號與引號識別字）；(3) PostgreSQL 只收 `SET [SESSION] search_path {TO|=} 名稱[, …]`、`SET [SESSION] TIME ZONE 字串`、`SET timezone {TO|=} 字串`；MySQL 只收 `SET [SESSION] time_zone = 字串`、`SET NAMES 名稱 [COLLATE 名稱]`，不准逗號；兩邊都不准括號與 `@`；(4) R8 黑名單與 R7 讀回照跑；(5) 不能寫成黑名單：`SET SESSION TRANSACTION READ WRITE`、`SET SESSION CHARACTERISTICS …`、`SET ROLE`、`RESET`、`DISCARD` 都不含黑名單字串。
   - 預設照現況全擋，這是零風險的選項。
5. 短效 token（例如一小時的 IAM token）過期後，自動重連會失敗。要不要在重連遇到認證錯誤時自動重跑一次 `password_cmd`？本規格先靠手動按 Enter。
   - 若選自動，必須照安全審查 C 的五個條件：(1) 只認 MySQL 1045、PostgreSQL 28P01，帳號已鎖或 pg_hba 拒絕不重跑；(2) 每次重連最多重跑一次，新密碼和舊的相同就不再連；(3) 只在使用者語句觸發的重連做，`kill()`、取定義、`Begin`／`ApplyTx` 交易中不做；(4) 重連（現在 `exec.go` 用 `context.Background()` 且握著 `s.mu`）要改吃呼叫端的 ctx，Esc 才取消得了，總逾時照 R24；(5) 走同一個 `RunPasswordCmd`，R21 輸出規則與 R23 停用判斷照用，`wrap()` 新舊密碼都遮。
   - R22 既有的「`Clone` 認證失敗就重跑」不等這題的答案，現在就套用條件 1、2、4、5。
