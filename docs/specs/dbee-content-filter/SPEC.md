---
id: spec-dbee-content-filter
title: dbee 內容頁分頁、排序與篩選
status: draft
created: 2026-12-01
updated: 2026-12-01
revision: 1
author: Miyago
tags: [go, bubbletea, tui, mysql, postgres]
priority: medium
---

# dbee 內容頁分頁、排序與篩選

## Background

現況（2026-12-01 讀 master，只讀 code）：

- 左欄資料表 Enter、雙擊走 `openTreeItem()` -> `openTable(t, pageStruct)`，先開結構頁；右鍵「預覽前 100 筆」走 `openTable(t, pageContent)` -> `previewTable(t, id)` -> `startID(["SELECT * FROM <表> LIMIT 100"], id)`。`previewTable` 不經 `execute()`，所以沒有正式庫確認，也沒有唯讀檢查：因為整句是程式自己寫的。
- `startID` 固定以 `rowLimit`（`const rowLimit = 1000`）呼叫 `Exec`；`readRows` 在列數超過 limit 時標記 `Truncated`，MySQL 的 `Exec` 遇到 `Truncated` 會 `recoverConn()`（可能回 `SessionReset`），畫面顯示「只顯示前 N 筆」。`startID` 對每一句都 `history.Append`，所以**目前的預覽會進歷史**（dbee-structure R11「歷史記錄照舊」）。
- `execDoneMsg.previewID` 比對 `tableView.id`：相符就把 `content` 標成 `loadDone`，否則清掉 `a.tv`。`structMsg` 也以 `tv.id` 比對。
- 內容頁的點表頭排序是 `resultView.sortBy`：只排已抓到的列，本地比較（數字欄用 `big.Rat`，NULL 排最後）。
- `Session.Structure` 走連線池另一條連線、不取 `s.mu`、10 秒逾時，MySQL 的範圍來自 `poolRef` 快照的 `curDB`（連線池連線沒有 `USE` 狀態）。
- `sqlparse.IsReadOnly(stmt string) bool`：以 MySQL 與 PostgreSQL 兩種詞法都判成唯讀才算；第一個關鍵字須是 `SHOW`／`SELECT`／`EXPLAIN`／`WITH`／`USE`／`DESC`／`DESCRIBE`；除結尾的一個 `;` 外任何 `;`、括號不平衡、未關閉的註解或字串、`writeWords`（`INSERT UPDATE DELETE MERGE TRUNCATE DROP ALTER CREATE GRANT REVOKE REPLACE CALL DO LOAD HANDLER LOCK SET INTO`）、`FOR SHARE／NO KEY／KEY` 都回 false；`WITH` 開頭的語句最後（頂層）必須是 `SELECT`。`FOR UPDATE` 由 `UPDATE` 記號擋下。

Miyago 的要求：開表直接看內容；內容不再只有前 100 筆而是分頁；內容頁要能用 WHERE 篩選整張表。

成功標準：下面 R1-R44 都能用 TESTS.md 指定的方式驗過；既有行為只有「Enter／雙擊／右鍵開表的預設頁由結構改成內容」、「內容頁由 `LIMIT 100` 改成分頁」、「開表內容頁的點表頭排序改送資料庫」、「開表預覽不再寫進歷史」四處改變，其餘一個都沒變。

## Requirements (EARS)

「開表」沿用 dbee-structure：從左欄對一張資料表開結果區分頁。「頁大小」`pageSize` 等於 `rowLimit`（現為 1000，見 ADR-10）。頁碼從 1 起算。「已套用」指目前結果區對應的狀態；「輸入列文字」是尚未套用的編輯中文字。

### 預設頁與分頁

- **R1**: When 左欄資料表列按 Enter 或雙擊, the system shall 開表並顯示「內容」頁；雙擊的第二下 shall 不再切換展開（沿用 mouse R8）；單擊仍只切換展開（mouse R7）。
- **R2**: The system shall 把資料表右鍵選單的「預覽前 100 筆」改名為「開啟內容」（行為仍是開表並顯示內容頁），「看結構」保留且位置不變；`s`、`d` 與單擊分頁標籤切換照舊。
- **R3**: When 開表且內容頁被載入, the system shall 先取得該表結構（`Session.Structure`，同時快取給結構頁），結構回來（成功或失敗）後才送出第 1 頁的查詢；結構頁第一次被切到時 shall 直接用快取、不重抓。
- **R4**: The system shall 以每頁 `pageSize` 筆讀取內容：第 N 頁的 SQL 帶 `LIMIT pageSize+1 OFFSET (N-1)*pageSize`，呼叫 `Exec` 的 `limit` 也傳 `pageSize+1`；畫面只放前 `pageSize` 筆，多出的那一筆只用來判斷有沒有下一頁。
- **R5**: The system shall 讓一頁的結果不被標成截斷：不顯示「只顯示前 N 筆」，MySQL 不走截斷後的 `recoverConn()`；狀態列顯示「第 N 頁｜M 筆｜耗時」。
- **R6**: While 內容頁顯示, the system shall 在結果框上框右側顯示可點的 `◀ 第 N/總頁 ▶`；總頁數未知時顯示 `第 N/?`。結果框寬度放不下時 shall 先隱藏它，保留分頁標籤（R3 of dbee-structure）；隱藏時 `[`、`]` 仍可用。
- **R7**: The system shall 讓 ▶ 能不能按取決於「這頁有沒有第 `pageSize+1` 筆」，不取決於總數；第 1 頁的 ◀ 與沒有下一頁的 ▶ shall 以暗色顯示且點了不動作。
- **R8**: While 結果區有焦點、內容頁顯示、輸入列沒有焦點, when 按 `[`, the system shall 上一頁；when 按 `]`, the system shall 下一頁；When 單擊 ◀ 或 ▶, the system shall 同樣翻頁並聚焦結果區。無法翻（第 1 頁按 `[`、沒有下一頁按 `]`）時 shall 不動作。

### 總頁數

- **R9**: When 開表或套用／清除篩選且頁查詢成功, the system shall 才換新的 `cid` 並另跑一次 `COUNT(*)`（同一個已套用的 WHERE），讓總數與已套用條件永遠一致；翻頁與改排序 shall 不重跑，沿用已知總數。
- **R10**: The system shall 讓 `COUNT(*)` 走連線池、不取 `s.mu`（查詢執行中也能跑）、逾時 10 秒；MySQL shall 先從池取一條專用的 `db.Conn`、執行 ``USE <curDB>``（識別字依方言跳脫）再跑 `COUNT`，用完以 `Raw` 回傳 `driver.ErrBadConn` 丟掉、不還給池；結果回來前顯示 `N/?`，逾時或失敗就一直是 `?`，不提示錯誤、不重試。
- **R11**: The system shall 以 `cid`（計數編號）丟掉過期的 `COUNT` 結果：開別張表、重新開表、套用或清除篩選都換新 `cid`，舊結果回來時編號不符 shall 被丟棄。
- **R12**: The system shall 以 `ceil(總筆數/pageSize)` 為總頁數，0 筆時為 1；`COUNT` 結果與目前這頁矛盾（頁碼大於總頁數）時 shall 照原樣顯示，不修正頁碼。

### 穩定順序與排序

- **R13**: When 結構成功取得且有主鍵（`Key == "PRI"` 的欄位；欄位集合與結構資料第一個索引相同時依索引順序，否則依欄位定義順序）, the system shall 在內容查詢加 `ORDER BY <主鍵欄…>`。
- **R14**: If 沒有主鍵（含檢視）、取結構失敗或逾時, then the system shall 不加 `ORDER BY`，並在狀態列顯示「沒有主鍵，翻頁順序可能不穩定」（排在「已載入結構」之後，不被蓋掉）；這個提示 shall 附加在每次頁查詢完成後的狀態列（`startID` 開始與 `execDone` 結束都會改寫狀態列，只設一次會被蓋掉）。
- **R15**: When 開表內容頁單擊欄名, the system shall 以 `ORDER BY <欄> ASC／DESC` 送到資料庫、再加主鍵欄（排除與排序欄相同者）當 tiebreak，並回第 1 頁；循環為升冪、降冪、回主鍵順序（第三下）；換欄從升冪開始。表頭顯示沿用 `^`／`v` 記號。
- **R16**: The system shall 讓自由查詢（編輯區、歷史、工具列執行）的結果維持 `resultView.sortBy` 的本地排序，行為不變。
- **R17**: The system shall 讓 NULL 在排序中的位置由資料庫決定（MySQL 升冪時在前、PostgreSQL 升冪時在後），不補 `IS NULL` 前綴（見 ADR-4）。

### 篩選輸入列

- **R18**: While 內容頁顯示, the system shall 在結果框內框最上方多一列 WHERE 輸入列：左側暗色 `WHERE ` 標籤，中間是文字，右端在輸入列有文字或已套用篩選時顯示可點的 `✗`；表格區高度相應少一列。結構頁與自由查詢結果不顯示。
- **R19**: When 結果區有焦點、內容頁顯示, when 按 `/` 或單擊輸入列, the system shall 聚焦輸入列（游標在文字尾端，單擊時依點擊位置）。
- **R20**: While 輸入列有焦點, the system shall 把所有不帶 Ctrl／Alt 的按鍵（含 `d`、`s`、`/`、`[`、`]`、數字）都給輸入列，並支援左右、Home、End、Backspace、Delete、Ctrl+U、貼上；貼上與輸入中的換行 shall 轉成空白。帶 Ctrl／Alt 的全域組合鍵（Ctrl+Q、Alt+數字、Ctrl+R 等）維持全域；焦點離開結果區 shall 視同 Esc。
- **R21**: When 輸入列有焦點按 Esc, the system shall 離開輸入列並把文字還原成目前已套用的條件；While 有查詢執行中, Esc shall 仍先取消查詢（沿用現有順序），再按一次才離開輸入列。
- **R22**: When 輸入列有焦點按 Tab（Shift+Tab 反向）, the system shall 以游標前連續的英數底線字元為前綴，補全本表欄名（大小寫不分、前綴比對；重複按 Tab 循環到下一個符合的欄名；前綴為空則從第一欄開始）；欄名不是單純識別字時 shall 補上依方言引號跳脫的形式；沒有符合時不動作。
- **R23**: When 輸入列有焦點按 Enter, the system shall 套用輸入列文字為篩選並回第 1 頁；文字為空時 shall 取消篩選（等同 R24）；若文字與已套用條件相同且頁碼為 1 也照常重跑。
- **R24**: When 單擊 `✗`, the system shall 清空輸入列、取消已套用的篩選並回第 1 頁；沒有篩選也沒有文字時 `✗` 不顯示。
- **R25**: If 篩選 SQL 執行失敗, then the system shall 在結果區顯示錯誤（沿用 `execDone` 的錯誤顯示）、輸入列保留原文字讓使用者修改，且「已套用條件」、頁碼與 `cid` 維持失敗前的值；頁查詢成功之後才換新的 `cid` 並送 `COUNT`。
- **R26**: While 有查詢執行中, when 套用、清除、翻頁或改排序, the system shall 維持原狀並顯示「查詢執行中，Esc 可取消」，輸入列文字不動（比照現在開表遇到執行中）。

### 右鍵「篩選等於此值」

- **R27**: When 右鍵開表內容頁的資料儲存格, the system shall 在選單加「篩選等於此值」；選了就以 `<欄> = <值>` 組成條件，填進輸入列並立即套用（回第 1 頁）。自由查詢結果與結構頁的選單 shall 不出現此項。
- **R28**: The system shall 以儲存格的原始值（`db.Value`）組條件，不用畫面上的顯示字串；值為 NULL 時 shall 組 `<欄> IS NULL`。
- **R29**: The system shall 依方言跳脫：MySQL 識別字用反引號且內含反引號重複、字面值用單引號且單引號重複並把 `\` 寫成 `\\`；PostgreSQL 識別字用雙引號且內含雙引號重複，字面值不含反斜線時用單引號且單引號重複，含反斜線時改寫成 `E'…'`（`\` 寫成 `\\`、`'` 寫成 `''`），且 `E` 前面 shall 是空白或運算符等非識別字字元（`col = E'a\\b'`）；字面值含 NUL 位元組時 shall 不組條件並顯示「值含無法放進條件的字元」。
- **R30**: When 已有已套用條件, the system shall 把新條件接成 `<舊> AND <新>`；舊條件含 `OR`、`||`、`XOR` 記號（不分大小寫、不分是否在引號內，寧可多加括號）時 shall 寫成 `(<舊>) AND <新>`。If 舊條件含註解記號（`--`、`#`、`/*`）, then the system shall 不合併、不改動篩選，並顯示「既有條件含註解記號，請先清除或自行修改」。
- **R31**: When 內容頁已有已套用篩選, the system shall 在儲存格與表頭的右鍵選單另加「清除篩選」，效果同 R24。

### 安全

- **R32**: The system shall 在送出任何內容頁查詢（頁查詢與 `COUNT`）之前，把輸入列文字組成 `WHERE (\n<條件>\n)`（條件前後各一個換行，外面再包括號），讓行註解（`-- `、MySQL 的 `#`）吃不到後面的 `ORDER BY`／`LIMIT`／結尾括號。
- **R33**: The system shall 在送出前，對「組好的整句」呼叫 `sqlparse.IsReadOnly`；不通過就不送出，在結果區顯示「條件不是唯讀查詢，已拒絕」，不呼叫 `Exec`／`CountRows`、不寫歷史、已套用狀態不變。`COUNT(*)` 那句同樣檢查（在 `db` 內檢查，見 ADR-7）。
- **R34**: The system shall 在組句前把條件中的 `\r\n`、`\r` 一律轉成 `\n`，並在條件含 NUL（`\x00`）時拒絕：PostgreSQL 的行註解在 `\r` 結束（`sqlparse` 的 PostgreSQL 詞法同步修正，見審查紀錄 A2、A7）；MySQL 的行註解只在 `\n` 結束，所以 MySQL 詞法維持只認 `\n`，`\r` 轉換保證兩邊看到的行結構相同。
- **R35**: The system shall 讓組句在 `db` 套件內以單一函式完成（頁查詢與 `COUNT` 共用同一個 `WHERE` 組法），且主鍵欄、排序欄、表名一律走識別字引號跳脫，不接受來自輸入列的識別字。
- **R36**: The system shall 不把內容頁的自動查詢（開表、翻頁、排序、套用篩選的頁查詢與 `COUNT`）寫進歷史；為此 `startID` 在 `previewID != 0` 時略過 `history.Append`。這是刻意改掉現行預覽會寫歷史的行為（審查紀錄 A1）。
- **R37**: The system shall 讓錯誤訊息經 `Sanitize()` 遮蔽（沿用 `startID` 與 `Structure` 的做法），條件文字本身顯示在輸入列、不寫進狀態列以外的檔案。

### 狀態

- **R38**: The system shall 把篩選文字、已套用條件、頁碼、排序欄與方向、總筆數與計數狀態、是否有下一頁、主鍵欄清單都放在 `tableView`，只存記憶體；開別張表或重新開表（含再次 Enter 同一張表）shall 全部重設；schema 重載後表仍在時 shall 保留（沿用 dbee-structure R41）。
- **R39**: The system shall 讓翻頁、改篩選、改排序各取一個新的查詢編號 `qid`，`execDoneMsg.previewID` 與 `qid` 比對，不符的結果丟棄（沿用 dbee-structure ADR-1：清掉 `a.tv`）；結構訊息仍以開表編號 `id` 比對，`COUNT` 訊息以 `cid` 比對。

### 相容性與文件

- **R40**: The system shall 同步：dbee-structure 的 SPEC／TESTS 中「Enter／雙擊先開結構」條目加註被本規格取代、README 的按鍵與開表說明、dbee-v0.2 的搬移註記與「可調上限」註記、`dbee-testdb` seed 新增 1000、1001、2500 列三張表（MySQL 與 PostgreSQL）。
- **R41**: When 結構訊息回來而已有查詢執行中, the system shall 不送頁查詢、不改變 `a.tv` 的其他狀態；該查詢結束時 `execDone` 依 R39 清掉 `a.tv`，使用者重新開表。
- **R42**: When 從「看結構」進入後按 `d`（或單擊內容標籤）, the system shall 依結構狀態處理：結構已快取就直接送頁查詢與 `COUNT`；結構還在載入就等 `structMsg` 回來再送；結構載入失敗就走 R14 的「沒有主鍵」路徑。
- **R43**: While 主鍵尚未知（`pkKnown` 為 false，結構還沒回來）, the system shall 讓套用、翻頁、排序一律不動作並在狀態列顯示「結構載入中」；輸入列仍可打字。
- **R44**: If 輸入列條件含 `/*`, then the system shall 在兩種方言都拒絕（顯示「條件不可含 /* 註解」），不組句、不送出、不改已套用狀態。

## 相容性

| 舊條目 | 變化 | 原因 |
|--------|------|------|
| dbee-structure R4 | Enter／雙擊改開內容頁（不再先開結構） | R1 |
| dbee-structure R5、R6 | 選單「預覽前 100 筆」改名「開啟內容」 | R2 |
| dbee-structure R11、v0.1 R26、mouse R8 | 預覽不再是 `LIMIT 100`，改為分頁；預覽不再寫歷史 | R4、R36 |
| dbee-structure R12 | 結構改在開表時先取並快取；內容頁每次開表重跑 | R3 |
| mouse R14、R16、R18（點表頭排序、NULL 最後） | 開表內容頁改送資料庫排序；自由查詢不變 | R15、R16 |
| README「每次最多顯示 1000 筆」 | 內容頁改為每頁 1000 筆；自由查詢仍最多 1000 筆 | R4 |
| 編輯區「插入 SELECT 範本」的 `LIMIT 100` | 不變（它是編輯區範本，不是預覽） | — |

既有測試允許改動的名單在 TASKS.md T5。

## Non-goals

- 不做結構頁的篩選、排序、分頁。
- 不做自由查詢結果的分頁或資料庫端排序。
- 不做跳頁輸入（直接輸入頁碼）、不做每頁筆數的執行期切換。
- 不做 OFFSET 之外的分頁方式（keyset）；深頁在大表上會慢（見 Risks）。
- 不做沒有主鍵時用唯一索引或 `ctid` 補穩定順序。
- 不持久化篩選、頁碼、排序。
- 不在輸入列做語法檢查或欄名驗證；條件對錯由資料庫判斷。
- 不限制條件只能引用本表（子查詢、`UNION` 仍是唯讀查詢，與使用者在編輯區能做的事相同）。
- 不為有副作用的函式（`nextval`、`pg_sleep`、`GET_LOCK`）加唯讀交易；只靠 `IsReadOnly` 的記號判斷（審查紀錄 A4）。

## Alternatives Considered

- **`COUNT(*)` 放在 `Exec` 同一條固定連線**：要取 `s.mu`，會和頁查詢互相等；而且大表 `COUNT` 慢，會卡住使用者翻頁。已定走連線池（ADR-1）。
- **頁查詢也走連線池**：可以和 `COUNT` 並行，但會繞過 `Exec` 的取消（Esc）、截斷、交易狀態處理；已定頁查詢維持 `Exec`。
- **用 `SELECT COUNT(*) OVER()` 或 `SQL_CALC_FOUND_ROWS` 一次拿總數**：每頁都要算整張表，翻頁變慢；方言不一。
- **輸入列只收欄位與值、自己組條件**：Miyago 要的是直接打 WHERE 條件。
- **只靠 `ORDER BY` 的 tiebreak 不取結構**：不知道主鍵就無從加；取結構是唯一來源（也順便快取結構頁）。
- **以 `\n` 以外的方式防註解（例如拒絕任何 `--`、`#`）**：會誤擋字串內的 `#`。換行加括號保留字串內容，檢查交給 `IsReadOnly`。

## Rabbit Holes

- 儲存格原始值是 `db.Value`（`convert()` 的輸出）：時間只留到秒、浮點用最短表示、非 UTF-8 的位元組是 `0x…` 字串、PostgreSQL 的布林是 `true`／`false`。「篩選等於此值」對這些型別可能比對不到或報錯（二進位欄、含小數秒的時間、`json` 型別在 PostgreSQL 沒有 `=`）。不在這一輪解決，錯誤照 R25 顯示。
- PostgreSQL 的字面值含反斜線時寫成 `E'…'`（R29）：這樣 MySQL 詞法（反斜線是跳脫）與 PostgreSQL 詞法對字串邊界的看法一致，不會因值以 `\` 結尾而被誤拒；`E` 前面必須是非識別字字元，否則 `sqlparse` 不把它當跳脫字串（`lex.go` 的 `E` 判斷）。
- PostgreSQL 的 `Structure` 只認 `relkind IN ('r','p')`，檢視會得到「找不到資料表」：內容頁照 R14 走「取結構失敗」路徑（不加 `ORDER BY`、提示順序不穩定）；MySQL 的檢視欄位 `column_key` 為空，同樣沒有主鍵。PostgreSQL 與 MySQL 的複合主鍵每個欄位都標 `PRI`，R13 依主鍵索引順序排（見 `pkOrder`，審查紀錄 C1）。
- MySQL 的 `NO_BACKSLASH_ESCAPES` 與 PostgreSQL 的 `standard_conforming_strings=off` 會讓 R29 的字面值跳脫與伺服器不一致；不偵測。
- MySQL 連線池連線沒有 `USE` 狀態，`COUNT` 的表名必須帶 `curDB` 限定（ADR-1）。
- PostgreSQL 的 `COUNT` 走連線池，`search_path` 是池連線的預設值；使用者在固定連線 `SET search_path` 後，非限定表名可能指到不同的表。樹上的表名在非 public 時已是 `schema.table`，沿用此限制。

## Architecture

### 資料流

```
Enter／雙擊／選單「開啟內容」
  -> openTable(t, 內容)：tv = {id: ++seq, qid: ++seq, cid: ++seq, table: t, page: 1}
       -> cmd = batch(loadStructure(id), countRows(cid, where=""))
  -> structMsg{id}：id == tv.id 才套用；快取結構、取出主鍵
       -> 若沒有查詢執行中：startPage(tv)  // 帶新的 qid
  -> countMsg{id, cid, n, err}：cid == tv.cid 才套用

翻頁／排序／套用篩選：
  -> tv.qid = ++seq；startPage(tv)（套用篩選另換 tv.cid 並重跑 count）

startPage：
  stmt = db.PageSQL(dialect, table, where, pk, sort, page, pageSize)   // 含 WHERE (\n..\n)
  IsReadOnly(stmt) 否 -> 顯示錯誤、不送
  startID([stmt], qid, limit=pageSize+1, record=false)

execDoneMsg{previewID == qid}：res.Rows 超過 pageSize 筆 -> hasNext=true、截成 pageSize 筆，再 setTable
```

### tableView 新增欄位

`qid`、`cid`、`where`（已套用）、`bar`（輸入列文字與游標）、`barFocus`、`pageNo`（頁碼，1 起算；既有的 `page` 是內容／結構分頁，不能重名）、`sortCol`、`sortDir`、`total`／`totalState`（未知、已知、失敗）、`hasNext`、`pk []string`、`pkKnown`、`req`（送出但尚未成功的 where／page／sort，成功才併回已套用狀態）。`tableView` 仍以複製寫入（`App` 是值型別）。

### 區域與繪圖

`regions()` 在內容頁多：`regResPage`（上框右側 ◀、▶ 兩個點）、`regResBar`（輸入列，idx 0 文字區、1 `✗`）；`regResGrid` 的矩形少一列（輸入列在內框第一列）。幾何函式與 `resTabs()` 一樣由 `panes.go` 提供，`regions()` 與繪圖共用。`resultView.h` 的同步要把輸入列那一列扣掉。

### db 套件新增（`internal/db/filter.go`）

```go
// Session 介面新增
CountRows(ctx context.Context, table, where string) (int64, error)

func QuoteIdent(d sqlparse.Dialect, s string) string
func QuoteTable(d sqlparse.Dialect, t string) string
func QuoteLiteral(d sqlparse.Dialect, s string) string
func WrapWhere(cond string) (string, error)        // CR 正規化、拒 NUL、"WHERE (\n"+cond+"\n)"；空條件回 ""
func PageSQL(d sqlparse.Dialect, table, where string, pk []string, sort *Sort, page, size int) (string, error)
func EqualCond(d sqlparse.Dialect, col string, v Value) (string, error)
func AndCond(old, new string) (string, error)       // R30
```

`PageSQL` 與 `CountRows` 內部都在回傳前呼叫 `sqlparse.IsReadOnly`；`ui` 不自己拼 SQL。既有 `ui` 的 `quoteIdent`／`quoteTable` 不動（編輯區範本仍用它們）。

## ADR

### ADR-1: 總頁數用 `COUNT(*)`，比照 `Structure` 走連線池

`CountRows` 取 `s.ref.Load()` 的 `poolRef` 快照（不取 `s.mu`），外層 `context.WithTimeout(ctx, 10s)`，用 `ref.db.QueryRowContext`；MySQL 的表名以 `` `curDB`.`表` `` 限定（池連線沒有 `USE` 狀態），PostgreSQL 用 `QuoteTable`。同一個 `WHERE`。結果帶 `cid`，編號不符丟棄；沒回來前顯示 `N/?`，逾時或失敗就一直是 `?`，不重試。逾時後 driver 會關掉該池連線，伺服器端的查詢可能繼續跑到結束（見 Risks）。篩選條件沒變時翻頁與排序不重算。

MySQL 的池連線沒有 `USE` 狀態，單靠表名限定擋不住使用者條件裡子查詢的未限定表名，所以 MySQL 版從池取專用 `db.Conn`、先 `USE <curDB>` 再 `COUNT`，用完在 `Raw` 回 `driver.ErrBadConn` 丟掉，避免池裡留下被改過預設資料庫的連線。總數只在頁查詢成功後才換 `cid` 重算（R9、R25）。

### ADR-2: 一頁用 `LIMIT pageSize+1 OFFSET`，`Exec` 的 limit 也傳 `pageSize+1`

`readRows` 只在列數超過 limit 才標 `Truncated`，所以 `LIMIT 1001` 配 `limit=1001` 時整頁永遠不被標截斷：MySQL 不會走 `Exec` 內的 `recoverConn()`（不會誤重置 session），也不顯示「只顯示前 N 筆」。PostgreSQL 的 `runCursor` 會 `FETCH limit+1`，同樣不受影響。第 1001 筆只用來設 `hasNext`，畫面截成前 1000 筆。`startID` 需新增 `limit` 參數（既有呼叫點傳 `rowLimit`）。

### ADR-3: 開表時先取結構，有主鍵才 `ORDER BY`

`OFFSET` 分頁沒有穩定順序就會重複或漏列。開表時先 `Structure`（順便快取給結構頁），回來後才送第 1 頁，因此內容頁首屏比現在多一次往返（池連線，通常毫秒）。有主鍵 -> `ORDER BY <主鍵欄>`；沒有主鍵（含檢視）、取結構失敗、逾時 -> 不加 `ORDER BY` 並在狀態列提示。選這個而不是並行：主鍵是 SQL 的一部分，必須先有。結構回來時若已有查詢執行中（使用者在取結構的空檔按了 Ctrl+R），不送頁查詢，也不另外補救：那個自由查詢結束時 `execDone` 帶 `previewID == 0`，依既有規則清掉 `a.tv`（取消 Esc 也一樣），使用者重新開表即可；`d` 在內容頁不會重載（`tvSwitch` 對同頁直接返回），所以不設計「按 d 重新載入」。

### ADR-4: 排序改送資料庫，主鍵當 tiebreak

資料只有一頁，本地排序只排得到這 1000 列，與「排序」的直覺不符；改送 `ORDER BY <欄> ASC|DESC, <主鍵欄…>`，排序變了回第 1 頁；第三下回到只有主鍵的順序。NULL 位置交給資料庫（MySQL 與 PostgreSQL 預設不同；本地排序是 NULL 永遠最後）：加 `IS NULL` 前綴會讓索引排序失效，大表代價高，所以不補，R17 記為已知差異。自由查詢結果沒有「表」可下推，維持本地排序。

### ADR-5: 鍵位與焦點：輸入列有焦點時吞掉所有無修飾鍵

結果區內容頁：`/` 聚焦輸入列、`[`／`]` 翻頁；滑鼠點輸入列聚焦、點 ◀ ▶ 翻頁、`✗` 清除。輸入列有焦點時所有不帶 Ctrl／Alt 的按鍵都給它（含 `d`、`s`、`/`、`[`、`]`、數字），否則在條件裡打 `d` 會切頁；Ctrl／Alt 組合維持全域，避免鎖死 Ctrl+Q。Esc 離開並還原成已套用條件，但執行中仍先取消查詢（現有 `key()` 的順序）。輸入列是新的單行輸入元件（`internal/ui/input.go`），因為既有輸入只有編輯區（多行）與歷史搜尋（只能尾端追加）。

### ADR-6: 「篩選等於此值」用儲存的原始值，引號跳脫依方言

條件由 `EqualCond(d, 欄, 值)` 產生：NULL -> `` `欄` IS NULL ``；否則 `` `欄` = '值' ``（MySQL：反引號、`'`->`''`、`\`->`\\`；PostgreSQL：雙引號、`'`->`''`）。數字也當字串字面值（兩個方言都會依欄型別轉換）。已有條件時用 `AndCond`：`舊 AND 新`，舊條件含 `OR`／`||`／`XOR` 就加括號；舊條件含註解記號則拒絕（`-- ` 之後的 `AND 新` 會被註解吃掉，等於默默忽略新條件）。

PostgreSQL 值含反斜線時寫成 `E'…'`（`\`->`\\`、`'`->`''`）：標準字串不處理反斜線，但 `IsReadOnly` 同時用 MySQL 詞法掃描，值以 `\` 結尾會被當成未關閉字串而誤拒；`E` 字串兩種詞法都認得，也與 `standard_conforming_strings` 無關（審查紀錄 A3）。

### ADR-7: 安全規則：組句、換行加括號、整句過 `IsReadOnly`

`previewTable` 現在直接呼叫 `start()`，跳過 `execute()` 的正式庫確認；原因是整句是程式寫的，沒有使用者輸入。篩選讓使用者輸入進入這條 SQL，所以：

1. 條件前後加換行並包括號：`WHERE (\n<條件>\n)`，行註解到換行為止，吃不到後面的 `ORDER BY`、`LIMIT`、結尾括號；未關閉的 `/*` 或字串讓括號與引號對不上，`IsReadOnly` 以「未關閉」判不通過。
2. 整句（頁查詢、`COUNT`）送出前過 `sqlparse.IsReadOnly`：單一語句（`;` 擋下）、第一個關鍵字 `SELECT`、`INTO`（`INTO OUTFILE`、`SELECT INTO`）、`FOR UPDATE`（`UPDATE` 記號）、`FOR SHARE`、資料修改 CTE（`DELETE`／`UPDATE`／`INSERT` 記號）都擋下，括號不平衡擋下。`) INTO OUTFILE …` 會讓括號深度變負而失敗。
3. 條件的 `\r` 先轉 `\n`、NUL 拒絕（R34）：`sqlparse` 的詞法只把 `\n` 當行註解結束，PostgreSQL 的 `\r` 也會結束行註解，不處理就是檢查與伺服器看法不一致的洞。
4. 檢查放在 `db.PageSQL`／`db.CountRows` 內，`ui` 沒有繞過的路徑；v0.2 的 `gate()` 上線後，頁查詢仍要走它（唯讀連線、正式庫），本規格的檢查是額外一層，不取代。

保證的是「唯讀」，不是「只讀本表」：`UNION`、子查詢、`pg_sleep()`／`nextval()` 這類有副作用的函式 `IsReadOnly` 不判，與使用者在編輯區執行 `SELECT` 同等級（見 Risks）。誤判方向是安全的：條件含未加引號的 `REPLACE(`、`SET`、`LOAD`、`DO` 等記號會被拒絕，使用者可改以引號包識別字。

審查後補充：（a）`\r` 一律轉 `\n`，同時以獨立 fix commit 讓 PostgreSQL 詞法與伺服器一致（`\r` 結束行註解、`/*!` 與 `/*+` 只是一般註解、區塊註解可巢狀）；MySQL 詞法維持只認 `\n`，否則 `SELECT 1 -- \r' \n INTO OUTFILE '/tmp/x' -- '` 會從檢查中漏掉。（b）條件含 `/*` 兩種方言一律拒絕（R44），不依賴兩個詞法對區塊註解的看法一致。（c）PostgreSQL 的 `Exec` 用 `ExecContext` 且不帶參數時走 simple protocol，`DECLARE` 後面的多語句會真的執行（`exec.go` 的 `DECLARE dbee_cur … CURSOR FOR`），所以必須由 `IsReadOnly` 擋下，不能指望驅動拒絕多語句。

### ADR-8: 三個編號：`id`、`qid`、`cid`

`id`（開表編號）給 `structMsg`，`qid`（查詢編號）給 `execDoneMsg.previewID`，`cid` 給 `COUNT`。三者共用 `App.openSeq` 遞增。若只有一個編號，翻頁就會讓還在路上的 `structMsg` 因編號不符被丟棄（結構頁永遠載入中）；若 `COUNT` 用 `qid`，翻頁會丟掉其實仍有效的總數。`execDone` 的既有規則（相符才標 `loadDone`、不符清掉 `a.tv`）改比對 `qid`。

### ADR-9: 內容頁自動查詢不寫歷史

篩選與翻頁會產生大量帶 `OFFSET` 的語句與使用者貼的條件，寫進歷史會淹沒真正的查詢。注意現行 `previewTable` 其實會寫歷史（`startID` 無條件 `history.Append`），所以「比照現在」不成立；本規格讓 `previewID != 0` 時略過寫入，是行為改變（R36）。

### ADR-10: 頁大小沿用可調上限 `row_limit`

dbee-v0.2 R68 讓畫面列數上限可由 `settings.json` 的 `row_limit` 調整（1-100000，預設 1000）。選「頁大小沿用上限」：只有一個設定、預設值就是 1000、與 `Exec` 的 `limit` 同一來源；代價是上限調到 100000 時一頁會很大，這是使用者自己選的。若改成固定 1000，設定改了內容頁不動，兩處行為不一致。TASKS 與 v0.2 都用 `pageSize` 這個名字，寫 `rowLimit` 的地方（`startID` 預設）由它取代。

### ADR-11: SQL 組裝與唯讀檢查集中在 `db`

`ui` 有 `quoteIdent`／`quoteTable`，`db` 只有 MySQL 版的 `quoteIdent`，且 `COUNT` 需要 `curDB` 快照，只有 `db` 拿得到。為了「所有送出的語句都過同一個檢查」，組句與檢查都放 `db`，`ui` 只傳欄位、頁碼與條件文字。`ui` 既有的引號函式因編輯區範本還在用而保留（重複的是 5 行，抽共用的收益不值得動既有測試）。

## 審查紀錄與處置

2026-12-01 主 session 與 plan-critic 審過本規格；以下以審查結論為準。

| 編號 | 審查意見 | 處置 |
|------|----------|------|
| A1 | 內容頁自動查詢都不寫歷史 | R36、ADR-9；刻意改掉現行預覽會寫歷史的行為 |
| A2 | 只有 PG 詞法把 `\r` 當行註解結束；MySQL 若也在 `\r` 結束，`SELECT 1 -- \r' \n INTO OUTFILE '/tmp/x' -- '` 會漏檢 | R34：`\r` 一律轉 `\n`、NUL 拒絕；MySQL 詞法不改；測試涵蓋該反例 |
| A3 | PG 字面值含反斜線改寫成 `E'…'` | R29、ADR-6、Rabbit Holes、TESTS R29；加 `E` 前為非識別字字元的測試 |
| A4 | 不為副作用函式加唯讀交易 | Non-goals、Risks |
| A5 | pgx 無參數 `ExecContext` 走 simple protocol，多語句會執行 | ADR-7（c）；整合測試斷言 `Exec` 計數為 0 且另一張表 `other` 還在 |
| A6 | 三組序號、`OR`／`\|\|`／`XOR`、註解記號拒絕合併、Esc 先取消查詢、結構回來遇執行中不補救、PG 檢視走「沒有主鍵」 | 照收，見 R30、R21、R41、R14、ADR-8 |
| A7 | 條件含 `/*` 一律拒絕；獨立 fix commit 讓 PG 詞法與伺服器一致 | R44；T0（`fix(sqlparse): PG 註解詞法與伺服器一致`） |
| B1 | `CountRows` 接線、`countMsg`、`cid`、`req`、R9、R11 移到 T4 | TASKS T4；T7 只留頁碼顯示、翻頁、排序；各任務完成列只依賴自己與前置任務 |
| B2 | 「看結構」後按 `d` 的三種結構狀態 | R42、TESTS R42 |
| B3 | `pkKnown` 為 false 時套用、翻頁、排序不動作 | R43、TESTS R43 |
| B4 | 「沒有主鍵」提示會被 `startID`、`execDone` 的狀態蓋掉 | R14 明寫附加在每次頁查詢完成後 |
| B5 | MySQL `COUNT` 用專用連線與 `USE`，用完丟棄 | R10、ADR-1 |
| B6 | 整合測試自建表、不用 seed | TESTS 驗證方式、TASKS T2、T3 |
| B7 | `Truncated == false` 斷言、頁查詢成功後才換 `cid`、`countSess` 記錄 SQL 與 limit 列入 T5、R41 移到 R40 後、TESTS R17 改 (s) | R5、R25、T5、R 編號順序、TESTS R17 |
| C1 | R13 實作時改成依主鍵索引順序（`pkOrder`），讓 ORDER BY 和主鍵索引同序，資料庫可以直接用索引排序。go-mysql-server 的 statistics 不含 PRIMARY，testdb 的 MySQL 會退回欄位順序，翻頁順序仍然穩定 | R13、TESTS R13、TestCompositePrimaryKeyUsesIndexOrder |


## Risks

- **深頁慢**：`OFFSET` 在大表尾端要掃過前面所有列；`ORDER BY` 非索引欄時每頁都要排序。已知取捨，keyset 分頁列為 Non-goals。
- **`COUNT(*)` 逾時後伺服器仍在跑**：10 秒逾時關掉的是池連線，MySQL／PostgreSQL 可能繼續執行到結束。大表上反覆套用篩選會堆積；本規格不補（需要 `MAX_EXECUTION_TIME` 或 `statement_timeout`，會動到檢查過的 SQL 形狀）。
- **`IsReadOnly` 的邊界**：不擋有副作用的函式（`nextval`、`pg_sleep`、MySQL `GET_LOCK`），PostgreSQL 的 `runCursor` 也不設唯讀交易，所以 `nextval()` 放在條件裡會真的遞增序列。已決定不處理（A4，列入 Non-goals）。PostgreSQL 的多語句不會被驅動拒絕（A5），整條安全性靠 `IsReadOnly` 與 R32、R34、R44。
- **`sqlparse` 與伺服器詞法的其他差異**：R34 只補了 `\r`；其他控制字元（`\f`、`\v`、Unicode 換行）若有差異同樣是洞，由 T2 的測試以 `-- ` 加各種控制字元窮舉。
- **對 `Session` 介面加方法**：`countSess` 要補 `CountRows`，`go vet ./...` 會抓到。
- **`execDone` 改比對 `qid`**：dbee-structure 的測試用 `tv.id` 構造 `previewID`，T4 要隨之改（列在 T5 名單）。
