---
spec: dbee-v0.2
created: 2026-12-01
---

# Progress: dbee v0.2 補短版

> Spec: `docs/specs/dbee-v0.2/SPEC.md`
> 狀態：草稿（revision 3），待 Miyago 確認；安全審查已完成，P0-P2 全部採納

## M1：連線與安全（不寫資料）

> Status: pending

- 目標：分頁結構抽出（單分頁）、`fuzzy.go`、唯讀四層、執行閘門骨架、連線分組與過濾、Ctrl+O 搜尋、`password_cmd`、連線取消、開選單鍵、`row_limit`。
- 對應 TASKS：T1-T12（R106、R107 在 T7）。
- 起跑條件：Miyago 核准 SPEC.md 並回覆未決問題；security-reviewer 審查完成，沒有未處置的 P0-P2（已完成，見下方「安全審查」）。

## M2：日常（多分頁、匯出、外部編輯器、物件樹、補全）

> Status: pending

- 目標：多分頁行為與 `tabs.json`、串流匯出、`$EDITOR`、物件樹分節與定義視窗、模糊補全與別名。
- 對應 TASKS：T13-T23（T13、T15、T24 可提前在 M1 期間平行做）。

## M3：寫入（預覽、就地編輯）

> Status: pending

- 目標：交易 API、寫入預覽（正式庫先確認再預覽）、就地編輯（改值、刪列）。
- 對應 TASKS：T24-T29（T29 是 README 說明，可隨時做）。屬 risk trigger：開工前審查計畫，完成後由獨立驗收者驗一次。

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

## 規格修訂 2（2026-12-01，依審查意見）

第一輪審查因規格檔不在 repo（原本寫在工作暫存區，`docs/specs/dbee-v0.2/` 不存在）而沒有審內容；四份檔案已放進這個目錄。第二輪審查（plan-critic）的三項意見處理如下。

- 審查的驗收條件要求 SPEC 有滑鼠區域表：Architecture 新增「區域表」，列出新 kind、`idx` 意義、幾何來源與優先順序，寫明分頁列和 `regPane`、`regDivV` 的關係、選單與視窗開著時沒有分頁區域（R54 的滑鼠側）、中鍵怎麼分派。`regConnRow.idx` 改成顯示列、幾何函式 `tabBar(w)` 是這次新定的；TASKS T8、T18、備註同步。
- R104 補上中鍵在分頁列比照左鍵計數與 guard；TESTS R104、TASKS T18 同步。
- Blocker 2（預覽交易中途 session 重置）：R30、R33、R45、程式介面、ADR-12 補上「`Begin` 之後任一句回報重置（含成功結果的 `Result.SessionReset`）就停，不送後續語句、不 COMMIT」；db 層在 `Begin`／`ApplyTx` 開的交易中斷後拒絕 `Exec`、`Stream`、`Commit`，`Rollback` 清掉標記。T25、T26、TESTS R33、R45 與錯誤處理 3 補對應測試。另外追加 `ErrCommitUnknown`：COMMIT 送出後才斷線時不說「沒有寫入」（規格作者追加，不是審查要求）。
- Major 3（T14 依賴）：T14 依賴加上 T16，平行規則、T16、備註的依賴總覽同步；T14 與 TESTS R100 補 `Objects` 的 Kind 斷言。
- Blocker 1（安全審查）：修訂 2 當時未完成，已於 2026-12-01 完成，見「審查回應」與「安全審查」。
- SPEC、TASKS、TESTS 的 revision 都改為 2。

### 審查回應

- Blocker 1：同意要審。修訂 2 當時規格作者派不出 security-reviewer，也不能自己寫一份當成它的結論，所以只把審查排進流程。已處理：2026-12-01 由 security-reviewer 做靜態審查，結果填在下表，修訂 3 依此修改。

### 安全審查

> 狀態：已完成（2026-12-01，security-reviewer，靜態審查）

- 範圍：R6-R11、R20-R28、R30、R33、R44-R45、R101，ADR-4 至 ADR-8；M3 開工前另審 R25-R48、ADR-4、ADR-12、ADR-13（照舊保留，要標出修訂 3 的改動）。
- 審查者：security-reviewer。全部是靜態閱讀，沒有 P0；標「引擎行為」或「外部行為」的結論沒在本機驗證，由對應任務的測試驗。報告原文在主 session 的暫存區，不進 repo；結論都在下表。
- 規則：每條發現標等級（P0-P3）與處置（採納、拒絕附理由、延後）；採納的寫明改了 SPEC 哪一條。P0-P2 全部處置完才開 M1，結果：P1 兩條（M3）、P2 七條全部採納。
- 規格作者原本留給審查者判斷的點（預覽與套用的 SQL 沒寫要加引號）：已由 S4 處理。

| # | 等級 | 發現 | 處置 | 改動位置 |
| --- | ------ | ------ | ------ | ---------- |
| S1 | P1（M3） | 就地編輯套用會把使用者自己開的交易一起提交（PG 交易中再 BEGIN 只給 warning，MySQL 隱式提交） | 採納 | R37（不在交易中）、R45（`ApplyTx` 回 `ErrInTx`）、程式介面 `ErrInTx`、ADR-13；T25、T27、TESTS R37、R45 |
| S2 | P1（M3） | 重連路徑仍可能在新連線 autocommit 寫入：`s.conn == nil` 的重連、MySQL 截斷後重連失敗回成功、PG `UseDatabase` 換連線 | 採納 | R33（所有 `s.conn` 換新處都標記、檢查在重連之前、觸發重連的那句也不送）、ADR-12、`Begin` 介面註解；T25、TESTS R33 |
| S3 | P2（M1） | R26 第 1 關不含切換資料庫與載入 schema，切庫失敗還原舊連線時確認的批次跑在錯的庫 | 採納 | R26 第 1 關、tab 欄位 `switching`、閘門圖；T7、TESTS R26 |
| S4 | P2（M3，`Definition` 在 M2） | 識別字沒規定加引號；PG 用 `.` 切名稱且沒鎖 search_path，名稱含引號時二次注入 | 採納 | R45（db 依方言加引號、PG 由 `TableMeta` 解析 schema）、R88、介面 `Ref`／`Cell`／`Stmt`、ADR-13；T16、T25、TESTS R45、R88 |
| S5 | P2（M3） | 字面值 SQL 只跳脫 `'` 且寫進歷史，MySQL 的 `\` 讓視窗與歷史語意不同，從歷史重跑會變整表刪除 | 採納 | R35、R44（歷史記參數化 SQL、視窗字面值依方言跳脫）、設定與檔案變更的 `history.jsonl`、ADR-13；T27、TESTS R35、R44 |
| S6 | P2（M1） | 語句本身帶的密碼會落地（歷史、`buffer.sql`、`tabs.json`），R101 守不住 | 採納 | R101（範圍寫成連線密碼）、新 R106（歷史遇 `IDENTIFIED`／`PASSWORD` 只留標記）；T7、T29（README）、TESTS R106 |
| S7 | P2（M1，可用性） | 過期密碼讓 `kill()` 每秒重試，副連線沿用舊密碼，可能鎖帳號 | 採納 | R22（`kill()`、`Definition` 遇 1045／28P01 停止重試）、ADR-7；T6、TESTS R22 |
| S8 | P2（M1，可用性） | PgBouncer transaction pooling 下，唯讀 SET 與「立刻設回去」會污染共用後端連線 | 採納 | R7（被關就關連線、不重設）、ADR-5、Risks；T6、T29（README）、TESTS R7 |
| S9 | P2（M2） | 匯出暫存檔沒要求隨機檔名與 `O_EXCL` | 採納 | R64（`os.CreateTemp`）；T22、TESTS R64 |
| S10 | P3 | R101 清單漏 `UseDatabase`；`app.go` 三處 `Sanitize` 拿不到 `password_cmd` 密碼；測試密碼沒有特殊字元 | 採納 | R101、ADR-8（落地時拿掉三處 `Sanitize`）；T6、T7、TESTS R101 與 tmux 環境（密碼改含 `@:/%+ '`） |
| S11 | P3 | 讀檔後才 `Stat`；`CmdBlocked` 零值是可執行；`password_cmd` 沒指定工作目錄 | 採納 | R20（家目錄）、R23（同一個 fd、`CmdAllowed` 預設拒絕、`Open`／`Clone`／重跑三處判斷）、設定與檔案變更、ADR-6；T3、T4、T6、TESTS R20、R23 |
| S12 | P3 | MariaDB `/*M! */` 被當註解；`NO_BACKSLASH_ESCAPES`、`standard_conforming_strings=off` 下字串邊界不同；失敗語句後沒讀回、讀回受 search_path 影響 | 部分採納：失敗語句之後也讀回、讀回改用 `SHOW`。其餘延後：要刻意構造才碰得到，唯讀只防手誤（S13），server 旗標加讀回是第二道防線 | R6、R7、ADR-5；非目標「已知限制」、Risks；T6、TESTS R6、R7 |
| S13 | P3 | 「server 端強制」容易被讀成權限邊界；state 目錄已存在時 `MkdirAll` 不收緊權限 | 採納 | R11（直寫只防手誤）、ADR-5、範圍表與非目標、新 R107（0700）、設定與檔案變更；T7、T29（README）、TESTS R107 |
| A | 待決評估 | 正式庫預覽按兩次 y；鍵盤 y 在確認視窗沒有 400ms 保護，執行中的 y 沒規定 | 維持兩次 y（規格現況）；補強採納 | R27、R31（執行中的 y 忽略、400ms 從最後一次被忽略的 y 重算、確認與套用視窗鍵盤 y）、R44、ADR-4、相容性表；T7、T26、T27、TESTS R27、R31、R44 |
| B | 待決評估 | 唯讀放行 SET search_path、time_zone 的條件 | 預設照現況全擋；選放行時照報告全部條件 | SPEC「未決問題」4 下方 |
| C | 待決評估 | 認證失敗自動重跑 `password_cmd` 的五個條件 | 預設照現況手動按 Enter；選自動時照五個條件；R22 的 `Clone` 重跑現在就套用條件 1、2、4、5 | SPEC「未決問題」5 下方、R22、ADR-7；T6、TESTS R22 |

## 規格修訂 3（2026-12-01，依安全審查）

安全審查（security-reviewer，靜態）無 P0；P1 兩條（S1、S2）都在 M3，P2 七條（S3-S9）、P3 四條（S10-S13）與待決三題的補強照處置表改進規格。

- 新增 R106（歷史不記含密碼記號的語句）、R107（state 目錄 0700）；其餘改在既有的 R6、R7、R11、R20、R22、R23、R26、R27、R31、R33、R35、R37、R44、R45、R64、R88、R101 與 ADR-4 至 ADR-8、ADR-12、ADR-13；介面新增 `ErrInTx`、`Ref`、`Cell`、`Stmt`，`CmdBlocked` 改成預設拒絕的 `CmdAllowed`。
- 新增 T29（README 安全說明）；T3、T4、T6、T7、T16、T22、T25-T27 補測試與完成範圍；TESTS 補對應列與案例。
- 延後：S12 的 MariaDB `/*M! */`、`NO_BACKSLASH_ESCAPES`、`standard_conforming_strings=off`，寫進 SPEC 非目標與 Risks。B、C 只寫進「未決問題」的條件，預設不變。
- M3 開工前的再審照舊保留；再審範圍要標出 S1、S2、S4、S5、A 對 R25-R48 的改動。
- plan-critic 第三輪 REVISE 的三條（`tokens()` 歸屬 T2、`Definition` 測試從 T6 移到 T16、R4 允許的測試改動限於相容性表）已修正；revision 維持 3。

## Completed Phases

<!-- Phase 完成後用 spec-archive.sh phase <slug> 將 phase block 搬到 archive/ -->
<!-- 這裡只留已封存 phase 的簡要記錄 -->
