---
id: spec-dbee-structure
title: dbee 表結構分頁與資料庫收合
status: draft
created: 2026-12-01
updated: 2026-12-01
revision: 1
author: Miyago
tags: [go, bubbletea, tui, mysql, postgres]
priority: medium
---

# dbee 表結構分頁與資料庫收合

## Background

現況（2026-12-01 讀 master，只讀 code）：

- 左欄資料表按 Enter 或雙擊，走 `openTreeItem()` -> `previewTable()` -> `start()`，直接跑 `SELECT * FROM <表> LIMIT 100`；右鍵選單「預覽前 100 筆」也是 `previewTable()`。沒有地方看欄位型別、索引、外鍵，左欄展開只列欄位名。
- 左欄「使用中」的資料庫列按 Enter 或單擊沒有作用（`openTreeItem()` 對 `it.db == schema.Current` 直接 return）；樹一展開就沒辦法收起。`treeRows()` 已有「展開欄位列」的顯示列換算（`rowOf`、`totalRows`、`treeFix`）。
- 結果區 `resultView` 只有一種畫面（表格或文字）；上框標題是 `3 結果`。`execDone()` 不分來源，一律 `res.setTable()`。
- `internal/db`：`Session` 綁單一 `*sql.Conn` 並由 `s.mu` 保護；`Schema()` 只回 `table -> columns`。MySQL 的「目前資料庫」是 `s.curDB`（連線上的 `USE`），連線池的其他連線沒有這個狀態；PostgreSQL 的表名在非 public schema 時以 `schema.table` 出現在樹上（`pgSchema`）。
- 錯誤遮蔽：`s.wrap()` -> `Sanitize()`。

Miyago 的要求是：打開的資料庫要能收納，而且開表預設像 Sequel 一樣先看表結構。

成功標準：下面 R1-R41 都能用 TESTS.md 指定的方式驗過；既有鍵盤與滑鼠行為只有「Enter／雙擊資料表改成先開結構頁」與「使用中資料庫列改為切換收合」兩處改變，其餘一個都沒變。

## Requirements (EARS)

「點擊」指左鍵 press。座標以 0 起算。「開表」指從左欄（Enter、雙擊、右鍵選單）針對一張資料表開啟結果區分頁，每次開表有一個遞增的開表編號。

### 結果區分頁

- **R1**: While 結果區的內容來自一次開表, the system shall 在結果區上框顯示 `[ 內容 ] [ 結構 ]` 兩個標籤，目前頁反白，標籤標出按鍵 `[ 內容 d ] [ 結構 s ]`。
- **R2**: When 編輯區執行、歷史執行、工具列執行或任何不屬於目前開表的結果出現（`execDone`）、或連線與切換資料庫成功, the system shall 清除開表狀態，分頁列消失，結果區回到一般畫面與一般標題。
- **R3**: If 結果區寬度放不下含按鍵提示的標籤, then the system shall 拿掉按鍵提示（`[ 內容 ] [ 結構 ]`）；連不去掉提示的標籤都放不下時，shall 優先保留目前頁的標籤。
- **R4**: When 左欄資料表列按 Enter 或雙擊, the system shall 開表並顯示「結構」頁，不跑預覽查詢；雙擊的第二下 shall 不再切換展開（沿用 mouse R8）。 〔已被 `dbee-content-filter` 取代：Enter、雙擊、右鍵開表預設進內容頁〕
- **R5**: When 右鍵選單選「預覽前 100 筆」, the system shall 開表並直接顯示「內容」頁，走既有預覽路徑（R11）。 〔已被 `dbee-content-filter` R2 取代：選單項目改名「開啟內容」，內容頁改為分頁〕
- **R6**: The system shall 在資料表右鍵選單新增「看結構」，位置在「預覽前 100 筆」之後；選了就開表並顯示「結構」頁。
- **R7**: When 單擊資料表列, the system shall 維持現狀：只切換展開或收合欄位，不開表（mouse R7）。
- **R8**: When 單擊分頁列的標籤, the system shall 切到該頁並聚焦結果區；單擊目前頁的標籤不重抓、不重跑。
- **R9**: While 結果區有焦點且分頁列存在, when 按 s, the system shall 切到結構頁；when 按 d, the system shall 切到內容頁。
- **R10**: While 沒有分頁列, when 結果區有焦點按 s 或 d, the system shall 不動作（不吞掉也不改變其他狀態；現有結果區沒有綁這兩個鍵）。
- **R11**: When 內容頁第一次被切到（含 R5）, the system shall 透過 `previewTable()` 執行 `SELECT * FROM <表> LIMIT 100`，正式庫閘門、`rowLimit` 與歷史記錄照舊；While 已有查詢執行中, the system shall 維持原頁並顯示「查詢執行中，Esc 可取消」，不標記為已載入。 〔`LIMIT 100` 已被 `dbee-content-filter` R4 取代：改為每頁 `pageSize`，預覽不再寫歷史〕
- **R12**: When 結構頁第一次被切到（含 R4、R6）, the system shall 抓取結構；同一次開表內切回已載入的頁 shall 用快取、不重抓、不重跑；重新開表（含再次 Enter 同一張表）shall 重抓並重跑。
- **R13**: While 內容頁尚未載入完成, the system shall 在結果區顯示「載入中…」；預覽結果回來時，只在開表編號仍相符才當成內容頁（否則 R2）。

### 結構頁

- **R14**: The system shall 把結構頁分成三段，依序是欄位、索引、外鍵；每段有標題列（如 `欄位 (7)`）與自己的表頭列；筆數為 0 的段 shall 在標題列後顯示「（無）」且不畫表頭。
- **R15**: The system shall 在欄位段顯示：名稱、型別、NULL（`YES`／`NO`）、鍵（`PRI`／`UNI`／`MUL` 或空）、預設（`Default == nil` 顯示空，其餘照原文，含字串 `NULL`）、Extra、註解。
- **R16**: The system shall 在索引段顯示：名稱、欄位（多欄依序用 `, ` 接）、唯一（`YES`／`NO`）、型別（MySQL 為 `BTREE` 之類，PostgreSQL 為 access method）。
- **R17**: The system shall 在外鍵段顯示：名稱、欄位、參照表、參照欄位（多欄依序用 `, ` 接）、ON UPDATE、ON DELETE。
- **R18**: While 結構頁有焦點, the system shall 支援方向鍵移動游標儲存格、PgUp／PgDn 翻頁、滾輪垂直捲動（每刻度 3 列）、Shift+滾輪或左右滾輪水平捲動；游標只在三段的資料列之間移動（跳過標題列、表頭列與「（無）」列）。
- **R19**: When 按 c, the system shall 複製游標所在儲存格的值。
- **R20**: When 按 C, the system shall 把游標所在的那一段複製成 CSV；When 按 J, the system shall 複製成 JSON（物件陣列，鍵為該段的表頭文字）。
- **R21**: When 按 Enter 或雙擊儲存格, the system shall 開啟儲存格完整內容視窗（沿用既有 `ovCell`）。
- **R22**: When 單擊結構頁的表頭列, the system shall 不排序、不改變選取（只聚焦結果區）；右鍵結構頁 shall 只聚焦、不彈選單。
- **R23**: When 單擊結構頁儲存格, the system shall 聚焦結果區並選中該格。

### 取結構（db）

- **R24**: The system shall 在 `internal/db` 新增 `Session.Structure(ctx, table string) (*TableStructure, error)`；`TableStructure` 含 `Columns []ColumnInfo`、`Indexes []IndexInfo`、`ForeignKeys []ForeignKeyInfo`，欄位見 ADR-3。
- **R25**: The system shall 讓 `Structure` 使用連線池（`*sql.DB`）取得的另一條連線，不使用 session 固定的 `*sql.Conn`，且不取得 `s.mu`；因此查詢執行中也能呼叫。
- **R26**: The system shall 讓 `Structure` 的整體逾時為 10 秒（`context.WithTimeout`，疊在呼叫端 ctx 上）；逾時 shall 回傳明確的錯誤訊息。
- **R27**: The system shall 讓 `Structure` 只執行固定的唯讀查詢；資料表與 schema 名稱 shall 以參數綁定傳入，不以字串拼接進 SQL；PostgreSQL shall 以綁定參數比對 catalog 的 schema 名與表名，不把名稱轉成識別字拼進 SQL。
- **R28**: When `Structure` 失敗, the system shall 回傳經 `Sanitize()` 遮蔽的錯誤，密碼、URL 不得出現。
- **R29**: The system shall 讓 MySQL 版以該 session 目前的資料庫為範圍，PostgreSQL 版以表名所屬的 schema 為範圍（`schema.table` 拆成兩段，沒有點號時為 `public`，與 `pgSchema` 一致）。
- **R30**: If 找不到該資料表, then `Structure` shall 回傳明確錯誤（如「找不到資料表 X」），不回傳空結構。
- **R31**: When 結構非同步回來, the system shall 先確認訊息帶的開表編號等於目前開表編號才套用，否則丟棄；While 抓取中, the system shall 在結構頁顯示「載入中…」；失敗時 shall 在結構頁以紅字顯示錯誤，再次開表可重試。
- **R32**: The system shall 不讓 `Structure` 經過正式庫確認視窗，也不寫進歷史（它不是使用者語句）。

### 資料庫收合

- **R33**: When 左欄「使用中」的資料庫列單擊或按 Enter, the system shall 切換收合或展開它底下的資料表（含已展開的欄位列），不重載 schema；收合時 shall 不顯示資料庫之下任何資料表列與欄位列。
- **R34**: When 收合時游標在被藏起來的資料表列上（或 schema 重載使游標落在被藏起的列）, the system shall 把游標移到資料庫列；鍵盤 Up／Down 在收合時 shall 跳過被藏起的列。
- **R35**: When 左欄非使用中的資料庫列單擊或按 Enter, the system shall 維持切換資料庫，且切換完成後該庫為展開狀態。
- **R36**: The system shall 用既有樹的符號表示收合狀態：使用中且展開為 `- <庫>`，使用中且收合為 `+ <庫>`（非使用中維持 `+ <庫>`）。
- **R37**: The system shall 只把收合狀態放在記憶體，不寫入 `ui.json` 或任何檔案；連線、切換資料庫、重載 schema 後的預設為展開（重載 schema 但資料庫不變時 shall 保留收合）。
- **R38**: When 使用中資料庫列被多擊（同一目標第二下以後）, the system shall 只算第一下（沿用 mouse R11、R52 的多擊規格），第二下不再切換。

### 相容性

- **R39**: The system shall 讓本規格以外的鍵盤與滑鼠行為都不變（見「相容性」表）。
- **R40**: The system shall 在 README 的鍵表與滑鼠表同步：左欄 Enter（資料表）、資料庫列、結果區 s／d／c／C／J、分頁列單擊、右鍵選單新增項目。
- **R41**: The system shall 讓開表狀態在 schema 重載後保留，但表已不在新 schema 時 shall 清除（等同 R2）。

## 相容性

| 舊條目 | 變化 | 原因 |
|--------|------|------|
| mouse R8、v0.1 左欄 Enter（資料表） | Enter／雙擊先開結構頁，不再直接預覽；預覽改走右鍵選單或結構頁切到內容頁 | R4、R5、R12（已被 `dbee-content-filter` 取代：Enter、雙擊改進內容頁） |
| mouse R6、v0.1 Enter（資料庫） | 只有「使用中」的庫改為切換收合；非使用中不變 | R33、R35 |
| mouse R27 | 資料表選單多「看結構」，「預覽前 100 筆」改開內容頁 | R5、R6 |
| mouse R11 | 使用中資料庫列的多擊第二下仍忽略（原因由「不重複切換庫」變成「不重複切換收合」） | R38 |
| mouse R7、R9 | 單擊資料表展開、欄位列只聚焦：不變 | R7 |
| mouse R12-R22 結果區 | 內容頁完全沿用；結構頁是新畫面，不排序 | R14-R23 |
| v0.1 R12、R14 | 預覽仍走 `start()`：1000 筆上限、正式庫閘門、歷史照舊 | R11 |
| 結果框標題 | 開表時上框改為分頁列，其餘時候 `3 結果` | R1、R2 |

既有測試只允許改四處：`TestTableDoubleClickPreviewsWithoutTouchingEditor`（第二下改成開結構頁，不是預覽）、Enter 開表相關的測試，以及 `internal/ui/menu_test.go` 的 `TestMenuTargets`、`TestMenuTableActions`（選單多了「看結構」，項目索引往後移一格，原因見相容性表 mouse R27）；`TestDBRowClickSwitchesOnce` 中「點目前資料庫不該送 loadSchema」仍成立（切換收合不送 cmd）。

## Non-goals

- 不做結構的編輯（改欄位、建索引）、不顯示 DDL、不顯示觸發器、約束 CHECK、分割區。
- 不做檢視、具體化檢視的結構（v0.2 R83 之後比照資料表）。
- 不持久化收合狀態與目前分頁。
- 結構頁不排序、不過濾。
- 資料庫收合只針對使用中資料庫；不做資料表的整批收合。

## Alternatives Considered

- **用 `Schema()` 一次抓全部結構**：太重，大庫會拖慢每次重載；結構只在開表時才需要。
- **在 session 的固定連線上跑結構查詢**：要拿 `s.mu`，查詢執行時會被擋，違反「執行中也能看」；而且會污染交易狀態。
- **結構頁用 `Exec` 跑 `SHOW COLUMNS`／`information_schema`**：會走使用者語句路徑（歷史、正式庫確認、1000 筆上限）；結構查詢需固定、唯讀、不入歷史。
- **左欄單擊也開結構**：單擊要保持展開欄位（Miyago 已定）。

## Rabbit Holes

- PostgreSQL 表名含點號時 `schema.table` 拆法有歧義：沿用既有 `quoteTable` 的限制（以第一個點分），不在這一輪解決。
- MySQL 的連線池連線沒有 `USE` 狀態，必須帶 `curDB` 當範圍（ADR-4），而 `curDB` 與 `s.db`（PostgreSQL 切庫會換掉整個 pool）都在 `s.mu` 底下變動。
- 結構頁的游標、捲動是否共用 `resultView`：ADR-2。

## Architecture

### 資料流

```
Enter／雙擊／選單「看結構」
  -> openTable(t, page)：tv = &tableView{id: ++a.openSeq, table: t, page: page}
  -> page==結構：cmd = loadStructure(sess, tv.id, t)  -> structMsg{id, st, err}
  -> page==內容：previewTable(t) -> start(..., previewID: tv.id)

execDoneMsg{previewID}:
  previewID == tv.id  -> 內容頁載入完成（沿用 res.setTable）
  否則                -> tv = nil（R2）

structMsg{id}: id == tv.id 才套用 -> tv.st / tv.err
```

### 結果區畫面

`App.tv *tableView`（nil 表示一般畫面）。`tableView`：`id`、`table`、`page`（內容／結構）、`contentLoaded`、`st *db.TableStructure`、`stLoading`、`stErr`、`sv structView`。`View()` 在 `tv != nil` 時：框標題換成分頁列；內容頁畫 `a.res`（未載入畫「載入中…」），結構頁畫 `tv.sv`。

### 區域表

`regions()` 在 `tv != nil` 時於結果框上邊框那一列加入 `regResTab`（idx 0 內容、1 結構）；結構頁的 `regResGrid` 用 `structView.at()` 命中；`targetKey`（多擊）把結構頁表頭當成 `row=-1`。

### 資料庫收合

`App.treeCollapsed bool`。`treeRows()`、`rowOf()`、`totalRows()` 在收合時略過「使用中資料庫列之下」的所有資料表與欄位（這些項目仍在 `a.tree`，只是隱藏）；鍵盤 Up／Down、`regions()`、`treeFix()` 全部走同一組換算（沿用 mouse ADR-5）。

## ADR

### ADR-1: 開表狀態用 `tableView` 與開表編號，不用「來源旗標」

`execDone` 無從得知結果是否來自開表，所以 `execDoneMsg` 加 `previewID`（0 表示一般執行）；`structMsg` 帶開表編號。所有非同步回來的訊息只比對編號，與 v0.2 ADR-9 的 `tabID` 同一種做法。決定：`previewID != tv.id` 一律清掉 `tv`（含「A 表預覽中、使用者又開了 B 表結構」：A 的結果當一般結果套用並清掉 B 的分頁列，寧可少顯示，不顯示錯的）。

### ADR-2: 結構頁用獨立的 `structView`，不併入 `resultView`

`resultView` 綁定單一 `cols/rows` 與排序，結構頁有三段、各自表頭與欄寬。新增 `structView`（`internal/ui/structure.go`），重用 `resultView` 的欄寬、`oneLine`、`csv`/`json` 輔助函式；游標、捲動語意沿用 mouse R19-R21。這樣內容頁 100% 沿用原 `resultView`，相容性風險最低。

### ADR-3: db 方法與回傳型別

```go
// Session 介面新增
Structure(ctx context.Context, table string) (*TableStructure, error)

type TableStructure struct {
    Columns     []ColumnInfo
    Indexes     []IndexInfo
    ForeignKeys []ForeignKeyInfo
}
type ColumnInfo struct {
    Name, Type string
    Nullable   bool
    Key        string  // PRI / UNI / MUL 或空
    Default    *string // nil 表示無預設或預設為 NULL；呼叫端顯示 NULL 或空
    Extra, Comment string
}
type IndexInfo struct {
    Name    string
    Columns []string // 依序
    Unique  bool
    Type    string   // MySQL: BTREE 等；PostgreSQL: pg_am.amname
}
type ForeignKeyInfo struct {
    Name                 string
    Columns, RefColumns  []string
    RefTable             string // PostgreSQL 非 public 時為 schema.table
    OnUpdate, OnDelete   string // CASCADE / RESTRICT / SET NULL / NO ACTION / SET DEFAULT
}
```

介面加方法會讓測試用的假 Session 必須補實作；T1 一併處理。`Default == nil` 顯示為空；預設值本身是字串 `NULL` 時照原文顯示。R15 的「NULL 預設顯示 `NULL`」指後者。

### ADR-4: 連線池與目前資料庫的取得，不取 `s.mu`

`s.db` 與 `s.curDB` 會被 `UseDatabase`、重連換掉，讀取需要同步又不能用 `s.mu`。決定：新增 `atomic.Pointer[poolRef]`，`poolRef{db *sql.DB; curDB string}` 是不可變快照；`connect()`、`UseDatabase()`、重連處在持有 `s.mu` 時 `Store` 新快照；`Structure` 只 `Load`。PostgreSQL 切庫會關掉舊 pool，`Structure` 若剛好撞上，會得到 `sql: database is closed`，轉成「連線已切換，請重新開表」即可，不重試。

### ADR-5: 查詢內容（固定、唯讀、參數綁定）

MySQL（`information_schema`，`table_schema = ?`、`table_name = ?`，值為快照的 `curDB` 與表名）：

- 欄位：`columns`（`column_name, column_type, is_nullable, column_key, column_default, extra, column_comment`，`ORDER BY ordinal_position`）。
- 索引：`statistics`（`index_name, seq_in_index, column_name, non_unique, index_type`，`ORDER BY index_name, seq_in_index`），在 Go 端依索引名聚合。
- 外鍵：`key_column_usage` 內連 `referential_constraints`（`constraint_name, column_name, referenced_table_name, referenced_column_name, update_rule, delete_rule`，`referenced_table_name IS NOT NULL`，`ORDER BY constraint_name, ordinal_position`）。

PostgreSQL（`pg_catalog`，以綁定參數比對：`n.nspname = $1 AND c.relname = $2`）：

- 欄位：`pg_attribute` 取 `format_type(atttypid, atttypmod)`、`attnotnull`、`pg_get_expr(adbin, adrelid)`（預設）、`attidentity`／`attgenerated`（Extra：`identity`／`generated`）、`col_description`（註解）；鍵由 `pg_index` 的 `indisprimary`／`indisunique` 推 `PRI`／`UNI`，否則空。
- 索引：`pg_index` 內連 `pg_class`、`pg_am`；欄位用 `unnest(indkey) WITH ORDINALITY` 加 `pg_get_indexdef(indexrelid, k, true)`，表達式索引的欄位顯示表達式。
- 外鍵：`pg_constraint`（`contype = 'f'`），欄位用 `unnest(conkey, confkey)`；`confupdtype`／`confdeltype` 的代碼（`a r c n d`）在 Go 端對應成文字。

MySQL 的 `curDB` 為空（沒有選資料庫）時回傳錯誤「尚未選擇資料庫」。

### ADR-6: 資料庫收合只收「使用中」，狀態是 `App` 的一個 bool

只有使用中的資料庫底下有資料表項目，所以不需要 per-db 的 map；`treeCollapsed` 在連線、切庫成功時設為 false，schema 重載且 `schema.Current` 不變時保留。

### ADR-7: 結構頁與內容頁的切換不碰 `a.res`

結構頁自己有 `structView`；切到結構頁時 `a.res` 原樣保留（內容頁已載入的結果還在），切回內容頁立即可見，所以快取就是「兩個 view 都還在」，不另存一份。

## Risks

- `Session` 介面加方法：假 Session 要同步補；`go vet ./...` 能抓到。
- 結構頁寬度大的欄位（註解）靠水平捲動；表頭欄寬各段獨立，不對齊其他段。
- 兩個標籤擠在上框，可能與 mouse 規格的 `regPane` 命中重疊；`regions()` 的 z-order 要把 `regResTab` 放在 `regPane` 之前。
