---
spec: dbee-v0.2
batch: 1
revision: 3
created: 2026-12-01
---

# Tests: dbee v0.2 補短版

> Spec: `docs/specs/dbee-v0.2/SPEC.md`

## 驗證方式

- **(a) 單元測試**：`go test ./internal/...`。ui 層直接對 `App.Update` 送 `tea.KeyPressMsg` 與滑鼠訊息，沿用 `ui_test.go` 的 `newApp`、`send`、`settle`；時間用注入的 `now`；外部編輯器用注入的 `runEditor`；db 層用 embedded-postgres（主要證據）與 go-mysql-server（盡力）。閘門相關測試用「記錄呼叫順序的假 Session」斷言送出順序。樣式在 (a) 斷言 model 狀態，不斷言 ANSI。
- **(b) tmux 實測**：沿用 `docs/specs/dbee-mouse/TESTS.md` 的 SGR 序列與 `sgr`、`click`、`dclick`、`rclick`、`wheel` 函式；樣式用 `capture-pane -p -e`。中鍵是按鈕碼 1：`\e[<1;X;YM` 與 `\e[<1;X;Ym`。tmux 鍵名：`C-o`、`C-t`、`C-NPage`、`C-PPage`、`M-.`、`M-,`、`M-w`、`C-s`、`M-e`、`F6`、`M-m`、`S-F10`、`F2`、`DC`（Delete）。
- 標 (b)「—」的項目只能在單元測試驗，原因寫在格內。終端機收不到某個鍵（例如 `S-F10`）時記在狀態欄，改用替代鍵驗。

### tmux 實測環境

```sh
T=$(mktemp -d); mkdir -p "$T/config/dbee" "$T/state"
chmod 700 "$T/config/dbee"
export XDG_CONFIG_HOME=$T/config XDG_STATE_HOME=$T/state
make build
tmux new-session -d -s tdb -x 100 -y 30 \
  "go run ./cmd/dbee-testdb --mysql-port=0 --pg-port=0 >$T/conns.json 2>$T/db.err"
# 等 $T/db.err 出現「就緒」
```

用 jq 從 `$T/conns.json` 產生 `$T/config/dbee/connections.json`（0600），共 9 條：

| 連線 | group | 來源與設定 |
| ------ | ------- | ------------ |
| `testdb-mysql`、`testdb-pg`、`testdb-mysql-prod` | 無 | testdb 印出的原樣 |
| `pg-prod` | `shop` | 複製 `testdb-pg`，`prod: true` |
| `pg-ro` | `shop` | 複製 `testdb-pg`，`read_only: true`；URL 拿掉密碼，密碼寫進 `$T/pw`（0600；密碼用含 `@:/%+ '` 的 `p@:/%+ 'q`，先在 testdb 的 PostgreSQL `ALTER ROLE` 改成它），`password_cmd: "echo x >> $T/count; cat $T/pw"` |
| `pg-prod-ro` | `shop` | 複製 `testdb-pg`，`prod: true`、`read_only: true` |
| `my-ro` | `shop` | 複製 `testdb-mysql`，`read_only: true` |
| `bad` | `archive` | `password_cmd: "echo OUT-MARK; echo ERR-MARK >&2; exit 3"` |
| `slow` | `archive` | `password_cmd: "sleep 30 & wait"` |

外部編輯器腳本 `$T/ed.sh`（0700）：把暫存目錄與檔案的權限寫進 `$T/perm`，再把檔案內容改成 `SELECT 42`。

```sh
S=dbee; tmux new-session -d -s $S -x 100 -y 30 \
  "XDG_CONFIG_HOME=$T/config XDG_STATE_HOME=$T/state EDITOR=$T/ed.sh bin/dbee"
# 每個測試之後 tmux kill-session -t $S；全部結束 kill-session -t tdb
```

等待畫面用輪詢（`until tmux capture-pane -p -t $S | grep -q ...; do sleep 0.2; done`，加逾時）。固定 `-x 100 -y 30`，並用 `-x 80 -y 24`、`-x 50 -y 14` 各跑一輪有標「50x14」的項目。

## 驗收條件 (EARS)

### 全域與核心原則

| R | 摘要 | (a) 單元測試 | (b) tmux 實測 | 狀態 |
| --- | ------ | -------------- | --------------- | ------ |
| R1 | 新功能都有鍵盤路徑、不引入模式 | `TestPrincipleKeyboard`：對核心原則表每一列只用按鍵觸發並斷言效果；另斷言連線窗格的可列印鍵只進過濾、編輯區的可列印鍵只插字，不論之前按過什麼 | 每個里程碑收尾逐列用 `send-keys` 走一次 | [ ] |
| R2 | 新功能都能只用滑鼠完成 | `TestPrincipleMouse`：對核心原則表每一列只用滑鼠事件觸發並斷言效果 | 正常路徑 2、4、6 全程不碰鍵盤 | [ ] |
| R3 | Alt+M／Shift+F10 開焦點目標的選單 | 連線列、資料庫列、儲存格、編輯區四種焦點：兩個鍵開出的 `menu.items` 與右鍵相同，位置在目標旁；沒有目標（空結果、文字結果）時不開 | 結果區 `M-m` 出現「複製值」；資料庫窗格 `S-F10` 出現「預覽前 100 筆」；終端機收不到 `S-F10` 時記錄 | [ ] |
| R4 | 既有行為不變（相容性表除外） | v0.1 與 mouse 的測試只有相容性表列出的改動（左欄縮排、確認視窗 y 的注入時間），其餘不改即過（以 diff 檢查測試檔） | 重跑 mouse TESTS 正常路徑 1 | [ ] |
| R5 | 新全域鍵不進編輯器 | 全域鍵表逐鍵：焦點在編輯區、內容 `abc` 時送出，`ed.Value()` 不變、該鍵的動作發生或無事 | 編輯區打 `abc` 後送 `M-m` `Escape` `C-s` `M-w` `C-PPage` `M-.`，內容仍是 `abc` | [ ] |

### 唯讀連線

| R | 摘要 | (a) 單元測試 | (b) tmux 實測 | 狀態 |
| --- | ------ | -------------- | --------------- | ------ |
| R6 | 建連線時設唯讀並讀回 | PostgreSQL：`current_setting` 為 on；用內部 `s.conn` 直接 INSERT 得到 read-only transaction 錯誤；`pg_terminate_backend` 後自動重連仍 on；`UseDatabase`、`Clone` 後仍 on；注入讀回為 off 時連線被關、訊息正確；讀回用 `SHOW`（改 search_path 後仍讀得到正確的值）。GMS：連上與 `KILL` 觸發重連後 `@@SESSION.transaction_read_only` 為 1（只證明有設，不證明 server 會擋） | 連 `pg-ro` 跑 `SELECT nextval('dbee_seq')`，server 回唯讀錯誤，證明旗標已設（直接查旗標的語句含 `transaction_read_only`，會被 R8 擋下，這是預期） | [ ] |
| R7 | 每句後讀回，被關就關連線 | 內部路徑先 `set_config` 關掉旗標，下一次 `Exec` 後連線被關、訊息「已中止連線」，沒有送 SET 重設；注入每次讀回都是關：連線被關，SET 只在建立連線時送過一次；失敗的語句（server 回錯）之後也讀回；`SELECT set_config('default_transaction_read_only','off',false), nextval('dbee_seq')` 同一句仍被 server 擋；注入讀回失敗時連線被關；`Stream` 跑完也讀回 | —：使用者語句被 R8 先擋，碰不到這條路徑 | [ ] |
| R8 | `ReadOnlyOK` | 應為 true：`SELECT 1`、`USE shop`、`WITH x AS (SELECT 1) SELECT * FROM x`、`ROLLBACK`。應為 false：`SET search_path TO a`、`BEGIN`、`BEGIN READ ONLY`、`SELECT set_config('default_transaction_read_only','off',false)`、`SELECT "set_config"('a','b',false)`、`SELECT pg_catalog.set_config('a','b',false)`、`SELECT 1 /* tx_read_only */`、`SELECT * FROM t FOR UPDATE`、`WITH d AS (DELETE FROM t RETURNING *) SELECT * FROM d`、`SELECT dblink_exec('x')`、`SELECT 1; DELETE FROM t` | — | [ ] |
| R9 | db 層 `ErrReadOnly` | 唯讀 session 的 `Exec("DELETE …")`、`Stream`、`Begin`、`ApplyTx` 都回 `ErrReadOnly`，表內筆數不變；`ReadOnly()` 正確 | —：UI 先擋，tmux 送不到 db 層 | [ ] |
| R10 | 唯讀 cursor 路徑 | `SELECT nextval('dbee_seq')` 失敗後 `txStatus` 為 `'I'`，下一句 SELECT 正常；2500 列的 SELECT 仍截在 `row_limit`；`runCursor` 的 `BEGIN` 字串不變（鎖定測試） | 在 `pg-ro` 跑 `SELECT nextval('dbee_seq')`，結果區顯示 server 的唯讀錯誤；再跑 `SELECT 1` 正常 | [ ] |
| R11 | 唯讀標記與工具列門檻 | 左欄、搜尋視窗、工具列的「唯讀」與「正式 唯讀」；寬 63／64 時短版／完整版切換；左欄窄時只截名稱 | 100x30 與 50x14 capture：左欄與工具列有「唯讀」，50 欄時工具列是 `[ 連線 唯讀 ]`、標記沒被截 | [ ] |

### 連線分組與過濾

| R | 摘要 | (a) 單元測試 | (b) tmux 實測 | 狀態 |
| --- | ------ | -------------- | --------------- | ------ |
| R12 | 分組顯示 | 沒有 group 時 `connLines` 與 v0.1 黃金輸出相同；群組依首次出現排序；收合為 `+`；收合含使用中連線時尾端 `*` | capture 有 `- shop (4)`、`- archive (2)`，前三條沒有群組列 | [ ] |
| R13 | 收合與存檔 | 單擊、Enter 都切換；`ui.json` 的 `collapsed_groups` 存讀往返、丟掉不存在的群組；n=2、3 忽略；右鍵只聚焦 | 單擊 `archive` 群組列後為 `+ archive (2)`；Ctrl+Q 重開仍收合；`jq .collapsed_groups` 有 `archive` | [ ] |
| R14 | 打字過濾 | 可列印鍵進過濾、Ctrl／Alt 組合不算；Backspace；排序取名稱與「群組/名稱」較好的分數；暗色 `群組/` 前綴；沒有符合時顯示訊息 | 啟動後打 `pgro`，只剩 `pg-ro`、`pg-prod-ro`；打 `zz` 出現「沒有符合的連線」 | [ ] |
| R15 | 框標題 | 有字串、空字串聚焦、寬度不夠三種標題；截斷從左邊、`[x]` 一定在 | 50x14 打 20 個字元，標題的 `[x]` 仍在 | [ ] |
| R16 | 清除過濾 | 單擊 `[x]`、Esc（排在鏈的最後）、從過濾清單選連線都清除，游標停在對的連線；焦點離開保留 | 單擊 `[x]` 清除；過濾後 Enter 連上並清除 | [ ] |
| R17 | Ctrl+O 搜尋視窗 | 開啟、打字過濾、`[x]`、↑↓ Enter Esc、點外面關、單擊使用中連線只關窗；啟動提示文字 | `C-o` 打 `prod`，單擊 `pg-prod` 連上 | [ ] |
| R18 | 匯入白名單 | 來源帶 `group`、`read_only`、`password_cmd`、`preview_writes` 時，寫出與 v0.1 位元相同 | — | [ ] |
| R19 | 切分頁時游標跟著走 | 切分頁後 `connList` 指向新分頁的連線；在收合群組時停在群組列；過濾中且不在清單時不動；`*` 跟著目前分頁 | 分頁 1 連 `testdb-mysql`、分頁 2 連 `pg-prod`，`C-NPage` 後 `*` 移動 | [ ] |

### password_cmd

| R | 摘要 | (a) 單元測試 | (b) tmux 實測 | 狀態 |
| --- | ------ | -------------- | --------------- | ------ |
| R20 | 執行方式與注入 | `printf 'pw\r\nmeta\n'` 得到 `pw`；`cat` 立刻得到「沒有輸出」（stdin 是 /dev/null）；`echo x > /dev/tty` 失敗而不是卡住；在別的目錄啟動，指令印出的 `pwd` 仍是家目錄；URL 帶錯密碼、指令給對密碼時能連上 | 連 `pg-ro`（URL 沒密碼）顯示「已連線」；指令印出 `pwd` 是家目錄 | [ ] |
| R21 | 失敗處理不外洩 | `echo OUT-MARK; echo ERR-MARK >&2; exit 3` 的錯誤只含名稱與 exit 3，不含 marker 與指令；exit 127 補「找不到指令？」；注入 200ms 逾時；4096 位元組通過、4097 失敗；空輸出；`sleep 30 & wait` 在逾時後 `pgrep` 找不到 sleep | 連 `bad`：狀態列只有名稱與 exit 3，`capture-pane` 與 `grep -r 'OUT-MARK\|ERR-MARK' $T` 都找不到；連 `slow` 等 10 秒出現逾時，之後 `pgrep -f 'sleep 30'` 為空 | [ ] |
| R22 | 密碼生命週期 | 用計數指令（每跑一次寫一行）：自動重連、取消 `pg_sleep(30)`、`UseDatabase`、`Definition`、Ctrl+T 的 `Clone`、另一分頁連同一連線，計數都維持 1；在使用中連線按 Enter 變 2；全部 session 關閉後再連變 3；另一分頁連同一連線時開在預設資料庫；捐贈 session 的密碼失效（先開好 session，再改 server 密碼與指令輸出）時 `Clone` 改跑一次指令，且只在 1045／28P01、最多一次、新舊密碼相同不再連、ctx 取消時中止、新舊密碼都被遮；密碼過期時假 connector 回 1045／28P01，取消 `pg_sleep` 期間 `kill()` 的連線嘗試次數為 1，`Definition` 不重試 | 連 `pg-ro` 後切資料庫、Ctrl+T、取消一個 `pg_sleep`，`wc -l $T/count` 仍是 1；Enter 後是 2 | [ ] |
| R23 | 設定檔可被他人改寫時停用 | 檔案 0620、目錄 0777、symlink 指向 0666 檔案：`CmdAllowed` 為 false、連線回報停用訊息；0644 只有 warning、指令照跑；檢查對已開啟的同一個 fd（開檔後換路徑不影響判定）；`CmdAllowed` 零值（沒經過 `Load`）時 `Open`、`Clone`、重跑三處都不執行指令 | `chmod 666` connections.json 後重開：狀態列警告，連 `pg-ro` 回報已停用 | [ ] |
| R24 | 連線中狀態與取消 | 狀態列文字；Esc 在取消查詢之後生效；工具列取消可用；同分頁新連線取消前一個、別的分頁不受影響；關分頁、Ctrl+Q 都會取消；注入時間驗 25 秒總逾時 | 連 `slow` 後按 Esc，馬上「已取消連線」，`pgrep -f 'sleep 30'` 為空；改點工具列 `[ 取消 ]` 同樣 | [ ] |

### 執行閘門

| R | 摘要 | (a) 單元測試 | (b) tmux 實測 | 狀態 |
| --- | ------ | -------------- | --------------- | ------ |
| R25 | 所有入口經過 `gate()` | 掃描原始碼：`start(` 只在 `gate` 內被呼叫；每個入口（Ctrl+R、F5、Ctrl+Enter、工具列、選單、資料表與檢視預覽、確認後、帶回後 Ctrl+R、套用）都經過 `gate` 的監看點 | 見 R26 | [ ] |
| R26 | 閘門八關的順序 | 每一關各一組案例，加上入口 × 連線（一般、正式、唯讀、正式加唯讀、正式加預覽、非正式加預覽）全組合；唯讀被擋時不寫歷史、不開確認；第 1 關加一格：切換資料庫或載入 schema 未完成時 Ctrl+R 不開確認、不送語句 | 在 `pg-ro` 跑 `DELETE FROM orders WHERE id = 1`：紅字、結果區不變、Ctrl+P 沒有這句；在 `pg-prod-ro` 跑 UPDATE 不出確認；在 `pg-prod` 跑 UPDATE 出確認 | [ ] |
| R27 | 正式庫按 y 前不送任何非唯讀語句 | 記錄順序的假 Session：每個入口在正式庫上，`Begin` 與任何非唯讀 `Exec` 都在確認 y 之後；套用視窗同樣；按否時一句都沒送；確認視窗的鍵盤 y 在開啟 400ms 內無效、被忽略的 y 讓 400ms 重新起算 | 在 `pg-prod`（預覽預設開）Ctrl+R 一句 UPDATE 後停在確認視窗；另開第二個 dbee（另一個 tmux session、另一個 `XDG_STATE_HOME`）連 `testdb-pg` 查 `SELECT count(*) FROM pg_stat_activity WHERE state = 'idle in transaction'`：確認視窗停著時是 0，按 y 進入預覽等待後是 1 | [ ] |
| R28 | `preview_writes` 預設 | 沒設時等於 `prod`；正式庫設 `false` 時不預覽；非正式庫設 `true` 時預覽 | — | [ ] |

### 寫入預覽

| R | 摘要 | (a) 單元測試 | (b) tmux 實測 | 狀態 |
| --- | ------ | -------------- | --------------- | ------ |
| R29 | 可預覽條件 | 退回先確認：MySQL 批次含 ALTER、批次含 BEGIN、PostgreSQL 已在交易中、沒有 WHERE 的 UPDATE、MySQL 有 MyISAM 表（假 Schema）、語句含 `a.b` 名稱；確認標題寫出原因 | 在 `pg-prod` 跑 `ALTER TABLE hotel ADD COLUMN x INT`，只出現一次確認、標題有原因 | [ ] |
| R30 | 預覽視窗與流程 | 視窗立刻以「執行中」開啟並有 `[ 取消 ]`；BEGIN 後依序執行；完成後每句筆數 | `pg-prod` 跑 `UPDATE hotel SET stars = 5 WHERE id = 1`，按 y 後視窗顯示「影響 1 筆」 | [ ] |
| R31 | 決定鍵與保護 | Enter、Esc、n、點外面都是 ROLLBACK；進入等待 400ms 內的 y 無效；雙擊 COMMIT 的第二下無效；預覽執行中按 y 無效（不 ROLLBACK、不排隊），按住 y（連續送 y）直到執行完，等待決定後 400ms 內沒有新的 y 才算數；確認視窗、套用視窗的鍵盤 y 同樣有 400ms 保護 | 按 n 後 `SELECT stars FROM hotel WHERE id = 1` 沒變；重來按 y 後變成 5 | [ ] |
| R32 | 倒數與逾時 | 注入時間：倒數文字遞減；到期自動 ROLLBACK | `settings.json` 設 `preview_timeout_sec: 5`，等 5 秒出現「已 ROLLBACK」 | [ ] |
| R33 | 失敗、取消、重置 | 某句失敗、執行中取消都 ROLLBACK 且沒有 COMMIT 鈕；記錄順序的假 Session：第 2 句回成功且 `SessionReset=true`、或回 `ErrSessionReset` 錯誤時，第 3 句與 `Commit` 呼叫次數為 0、呼叫一次 `Rollback`、沒有 COMMIT 鈕、訊息「交易已由 server 回滾，沒有寫入」，之後一般查詢照常；`Commit` 回 `ErrCommitUnknown` 時訊息「無法確認是否已提交」；db 整合：`Begin` 後殺連線，第一次 `Exec` 回 `ErrSessionReset`，之後 `Exec`、`Commit` 不送出，`Rollback` 後恢復；用掛鉤讓重連先失敗一次再成功（MySQL 截斷後重連失敗卻回成功的路徑），下一次 `Exec` 回 `ErrSessionReset`、新連線沒收到語句、目標列不變；PostgreSQL `UseDatabase` 在交易期間換連線同樣標記；`s.conn == nil` 時觸發重連的那一句也不送 | 預覽等待時，從第二個 dbee（同 R27 的做法；預覽視窗開著不能切分頁）對該連線 `pg_terminate_backend`，顯示「交易已由 server 回滾，沒有寫入」 | [ ] |
| R34 | 完成訊息、不重載 | ROLLBACK 與 COMMIT 的文字；COMMIT 後沒有 `loadSchema` | capture 兩種訊息 | [ ] |
| R35 | 歷史 | 歷史有預覽的每一句與 `COMMIT`／`ROLLBACK`；就地編輯套用記參數化 SQL，鍵值 `\' OR 1=1 --` 不出現在歷史（T27） | Ctrl+P 打 `COMMIT` 找得到 | [ ] |
| R36 | Ctrl+Q 先 ROLLBACK | 等待決定時 Ctrl+Q：先呼叫 `Rollback`（注入 5 秒逾時），再 `tea.Quit` | 等待決定時 `C-q`，重開後查值沒變 | [ ] |

### 就地編輯

| R | 摘要 | (a) 單元測試 | (b) tmux 實測 | 狀態 |
| --- | ------ | -------------- | --------------- | ------ |
| R37 | 可編輯條件 | `SimpleSelect` 接受與拒絕清單；鍵型別限制；欄名重複、資料庫已切換、唯讀連線、session 在使用者自己的交易中都不可編輯 | 見 R38 | [ ] |
| R38 | 不可編輯時說明原因 | 每種原因各一個案例，狀態列文字正確 | 對 `SELECT name AS city FROM hotel` 按 e，狀態列「有 AS 改名」 | [ ] |
| R39 | 編輯視窗 | e、F2、選單、`[ 編輯 ]` 都能開；Enter、Alt+Enter、Ctrl+N、Esc；目前分頁執行中不開 | 雙擊資料表 hotel 預覽，在 name 格按 e、改字、Enter，該格黃字（`capture -e`） | [ ] |
| R40 | 不能編輯的欄 | 鍵欄、產生欄、二進位欄拒絕；NOT NULL 欄的「設為 NULL」暗色且點了無效 | — | [ ] |
| R41 | 空字串與 NULL | 留空送出 `''`；NULL 只能經按鈕；`Stmt` 的 `Cell.Val` 都是字串參數，`Param` 的 SQL 只含佔位符 | — | [ ] |
| R42 | 標記刪除 | Delete 與選單都能切換 | 在某列按 `DC`，該列紅字 | [ ] |
| R43 | 暫存與復原 | 和原值相同不暫存；排序後暫存仍對到原列；c、C、J 輸出原值；「復原此格」只撤該格；Ctrl+Z 依序撤 | — | [ ] |
| R44 | 套用視窗 | `[ 套用 N 處 ]` 區域一致；字面值依方言跳脫（`'`，MySQL 另跳脫 `\`），鍵值 `\' OR 1=1 --` 在該方言的視窗字串是單一字面值，歷史不含值；y、d、其他鍵；正式庫紅字標題、400ms 與多擊保護、R56 guard；鍵盤 y 在開啟 400ms 內無效、被忽略的 y 讓 400ms 重新起算；沒有暫存時 Ctrl+S 只提示 | `C-s` 開視窗，列出 1 句 UPDATE、1 句 DELETE；按 y 後結果重跑、值已更新 | [ ] |
| R45 | 套用交易 | 鎖檢查回 0 或 2 列時整批回滾、暫存保留、指出第幾列；PostgreSQL 恰好 1 筆、MySQL 不超過 1 筆；成功後重跑來源、沒有 `loadSchema`；第 2 步之前殺連線時剩下的語句沒送、表不變、回 `ErrSessionReset`、暫存保留，之後查詢照常；`BEGIN`、UPDATE 之後 `ApplyTx` 回 `ErrInTx`、語句沒送、另一條連線看不到那筆 UPDATE、原交易仍可 ROLLBACK；欄名 `order`、`"UserId"`、含 `"` 與反引號的表各套用成功；套用前改 search_path 後仍改到原表或被拒絕 | 兩個分頁都連 `testdb-pg`：分頁 1 暫存修改，切到分頁 2 刪掉那一列，回分頁 1 套用：顯示第 N 列不符，沒有寫入 | [ ] |
| R46 | 暫存守門 | 有暫存時 Ctrl+R、換連線、切資料庫、關目前分頁都改開套用視窗、原動作沒做；關背景分頁只出狀態列訊息 | 有暫存時按 `C-r`，出現套用視窗與「先套用或捨棄」 | [ ] |
| R47 | 唯讀連線不可編輯 | 選單暗色；e、F2、Delete、Ctrl+S 只提示；`ApplyTx` 回 `ErrReadOnly` | 在 `pg-ro` 預覽 hotel 後按 e，狀態列提示唯讀 | [ ] |
| R48 | Ctrl+Q 要按兩次 | 第一次提示含分頁編號，第二次離開；只有背景分頁有暫存時也成立 | — | [ ] |

### 多分頁

| R | 摘要 | (a) 單元測試 | (b) tmux 實測 | 狀態 |
| --- | ------ | -------------- | --------------- | ------ |
| R49 | 最多 9 個、各自獨立 | 第 10 個提示；兩個分頁的 `sess`、`cat`、`ed`、`res`、`status`、節收合互不影響 | 開 9 個後再 `C-t` 出現「最多 9 個分頁」 | [ ] |
| R50 | 新分頁 | Ctrl+T、`[+]`、選單三種入口；已連線時走 `Clone`、同一資料庫、SET 不沿用；未連線時新分頁也未連線 | `testdb-pg` 切到別的資料庫後 `C-t`，新分頁的左欄是同一個庫 | [ ] |
| R51 | 切換分頁 | Ctrl+PgDn／PgUp、Alt+.／Alt+,、單擊；單擊聚焦編輯區、用鍵不動焦點 | 單擊標籤、`C-NPage`、`M-.` 各切一次 | [ ] |
| R52 | 關閉分頁 | Alt+W、`x`、中鍵、選單；執行中、匯出中、連線中拒絕；只剩一個時沒有 `x` | 用 `x` 與中鍵各關一個 | [ ] |
| R53 | 背景分頁繼續 | 背景 `execDoneMsg` 只改自己的分頁、`unseen` 為 true、沒有開視窗 | 分頁 1 跑 `SELECT SLEEP(3)` 後切到分頁 2，3 秒後分頁 1 標籤粗體（`capture -e`），切回有結果 | [ ] |
| R54 | 視窗開著時不動分頁 | 每種視窗與選單開著時，Ctrl+T、Ctrl+PgDn、Alt+W、點標籤都無效 | — | [ ] |
| R55 | 換連線只作用在目前分頁 | 點連線後只有目前分頁的 `active` 改變 | 見 R53 的準備步驟 | [ ] |
| R56 | 分頁標籤 | 反白、紅字、`~`、`!`；寬度不夠時縮成編號、再縮成 `<` `>`；區域一致性 | 50x14 開 5 個分頁，上框出現 `<` `>`，點 `>` 切下一個 | [ ] |
| R57 | 分頁右鍵選單 | 兩個項目；只剩一個分頁時「關閉分頁」暗色 | 右鍵標籤出現「新分頁（同連線）」 | [ ] |
| R58 | `tabs.json` 與 `buffer.sql` | 存讀往返、0600、不含 URL 與密碼；`buffer.sql` 寫入目前分頁；`tabs.json` 不存在時遷移；不自動連線；連線 id 不存在時當未連線 | 開 3 個分頁 `C-q` 重開：3 個分頁都在、沒有「已連線」；`stat -c %a`（macOS 用 `stat -f %Lp`）為 600 | [ ] |
| R59 | 訊息路由 | 已關分頁的訊息被丟掉、回來的 session 被 Close | — | [ ] |
| R60 | 離開時全部取消 | 兩個分頁都在跑時 `quit()` 取消兩者並關閉所有 session | 兩個分頁各跑 `SELECT SLEEP(30)` 後 `C-q`，程式馬上結束 | [ ] |

### 匯出與上限

| R | 摘要 | (a) 單元測試 | (b) tmux 實測 | 狀態 |
| --- | ------ | -------------- | --------------- | ------ |
| R61 | 匯出視窗 | E 與兩種選單入口；預設檔名與目錄；Tab 換格式與副檔名；Enter、Esc | 結果區按 E，視窗有預設路徑 | [ ] |
| R62 | 只重跑唯讀語句 | 寫入語句、文字結果、資料庫已切換都拒絕；唯讀連線用 `ReadOnlyOK` | 跑完 UPDATE 後按 E，狀態列說明原因 | [ ] |
| R63 | 串流、不受上限 | 假的 `Stream` 送 20 萬列，寫檔過程不累積成切片（以回呼計數與檔案大小驗）；匯出期間 `running` 為 true | `SELECT * FROM orders`（2500 列）匯出到 `$T/o.csv`，`wc -l` 為 2501 | [ ] |
| R64 | 暫存檔與改名 | 寫入中暫存檔存在、完成後消失；權限 0600；取消刪檔；目標已存在時紅字提示；預先放同名檔與 symlink，匯出不寫進去（`os.CreateTemp`） | 匯出 `SELECT generate_series(1, 5000000)` 途中按 Esc，目錄裡沒有暫存檔 | [ ] |
| R65 | 進度與取消 | 進度來自原子計數器、250ms tick 更新；`runEditor` 阻塞期間計數仍前進；Esc、工具列、下框 `[ 取消 ]` 都會中止並在 server 端取消 | 上一步匯出時下框列數持續增加，分頁標籤有進度 | [ ] |
| R66 | 路徑規則 | `~/` 展開；相對路徑以啟動目錄為準；目錄不存在時報錯 | — | [ ] |
| R67 | 格式與複製相同 | 小資料的 CSV／JSON 與 `csv()`／`json()` 逐位元相同；NULL 處理 | — | [ ] |
| R68 | `row_limit` | 預設 1000；1 與 100000 合法；0、100001、非數字用預設並提示；FETCH 筆數跟著 | `settings.json` 設 `row_limit: 100`，查 orders 出現「只顯示前 100 筆」 | [ ] |

### 外部編輯器

| R | 摘要 | (a) 單元測試 | (b) tmux 實測 | 狀態 |
| --- | ------ | -------------- | --------------- | ------ |
| R69 | 範圍 | 有選取、游標語句、整個 buffer 三種 | 打 `SELECT 1;` 後 `M-e`，編輯區變 `SELECT 42`，`$T/state/dbee/edit-*` 不存在 | [ ] |
| R70 | 選單入口 | 選單項目等同 Alt+E，範圍用右鍵前的選取 | 從編輯區右鍵選單點「用外部編輯器開啟」，結果同上 | [ ] |
| R71 | 執行中拒絕、背景不擋 | 目前分頁執行中或連線中拒絕並顯示訊息；只有背景分頁在跑時照開 | 跑 `SELECT SLEEP(5)` 時 `M-e` 出現「先按 Esc 取消」 | [ ] |
| R72 | 編輯器選擇 | `$VISUAL` > `$EDITOR` > `vi`；`LookPath` 找不到時不建暫存檔 | `EDITOR=nosuch` 重開後 `M-e`，出現「找不到編輯器」 | [ ] |
| R73 | 暫存檔 | 0700／0600、`O_EXCL`；結束後整個目錄不在 | `$T/perm` 是 700／600 | [ ] |
| R74 | 換行處理與替換 | 補換行與拿掉規則；CRLF 轉 LF；範圍結尾原本就有換行時原樣存回算沒變；替換後選取新內容、一次 Ctrl+Z 還原 | `M-e` 後 `C-z` 回到 `SELECT 1;` | [ ] |
| R75 | 不套用的三種情況 | 非 0、全空白、沒變動都不改、不留 undo、訊息正確 | `EDITOR=false` 後 `M-e`，狀態列「編輯器以錯誤結束，未套用」 | [ ] |
| R76 | 帶回不執行 | 帶回後沒有任何 `Exec`；之後 Ctrl+R 經過 `gate()` | 在 `pg-prod` 帶回 `DELETE FROM orders` 後 `C-r` 跳確認；在 `pg-ro` 被擋 | [ ] |
| R77 | 全文變了改插入 | 模擬全文變化時改用 `insertHistory` 並提示 | —：事件迴圈阻塞時無法在 tmux 造出 | [ ] |
| R78 | 子行程環境 | 子行程環境與 dbee 啟動環境相同，參數只有暫存檔路徑 | `$T/ed.sh` 另把 `env` 與 `$@` 寫進 `$T/env`，比對沒有連線字樣 | [ ] |
| R79 | 回來後恢復終端機 | —：需要真的終端機 | `EDITOR=vi`，開 vi 後 `resize-window`、`:wq`，畫面完整重畫、點工具列與 hover 有反應 | [ ] |

### 物件樹

| R | 摘要 | (a) 單元測試 | (b) tmux 實測 | 狀態 |
| --- | ------ | -------------- | --------------- | ------ |
| R80 | 分節 | 五種節、計數、空節不顯示、只有資料表也有節標題 | 連 `testdb-pg`，左欄有資料表、檢視、具體化檢視、函式、預存程序五節 | [ ] |
| R81 | 預設收合與保留 | 函式與程序預設收合；schema 重載後收合狀態保留；各分頁獨立 | 同上，函式與程序是 `+` | [ ] |
| R82 | 切換與游標 | 單擊、Enter 切換；n=2 不再切換；收合節的物件不在 `a.tree` | 單擊「函式」節展開 | [ ] |
| R83 | 檢視比照資料表 | 單擊展開欄位、雙擊與 Enter 預覽 | 雙擊 `v_hotel_city` 有結果 | [ ] |
| R84 | 函式顯示與定義 | 多載顯示成兩列、MySQL 只有名稱；單擊只選取；雙擊開定義 | 雙擊 `order_total(integer)` 出現該多載的 `CREATE OR REPLACE FUNCTION` | [ ] |
| R85 | `d`、`c` 只在資料庫窗格 | 各種列上的 `d`、`c`；在資料表列 `d` 無事；連線窗格同樣的鍵進過濾 | 鍵盤移到 `mv_order_stats` 按 `d` 開定義、Enter 關閉 | [ ] |
| R86 | 定義視窗 | 先「載入中…」再填入；捲動、Enter、點外面；按鈕與 `c`、`i`；插入不執行 | 右鍵 `v_hotel_city`「看定義」，點 `[ 插入編輯區 i ]`，編輯區多出定義、沒有執行 | [ ] |
| R87 | 失敗與沒權限 | 錯誤已遮蔽；定義欄 NULL 時顯示「沒有權限看定義」；使用者交易不受影響 | — | [ ] |
| R88 | 用 pool 連線、過期丟棄 | 查詢執行中可取定義；10 秒逾時；名稱含引號與保留字的物件取定義正確；視窗關了、換物件、換 session 時丟掉回應 | 跑 `SELECT pg_sleep(5)` 時雙擊函式，定義照常出現 | [ ] |
| R89 | 物件選單 | 各種類的選單項目；節標題右鍵只聚焦 | 右鍵函式有「看定義」「複製名稱」「重新載入 schema」 | [ ] |
| R90 | PostgreSQL 改用 pg_catalog | 子分割區、extension 函式、系統 schema 都不列；具體化檢視欄位可展開與補全；版本小於 11 時不列函式 | — | [ ] |
| R91 | 純 DML 不重載 | INSERT、UPDATE、BEGIN、SET 後沒有 `loadSchema`；CREATE VIEW、使用者打的 COMMIT、CALL 後有；預覽 COMMIT 與套用後沒有 | 執行 `CREATE VIEW v_tmp AS SELECT 1 AS x`，檢視節出現 `v_tmp` | [ ] |
| R92 | 只畫可見列 | 展開 1000 個函式時 `treeLines` 只產生可見列數 | — | [ ] |

### 模糊補全

| R | 摘要 | (a) 單元測試 | (b) tmux 實測 | 狀態 |
| --- | ------ | -------------- | --------------- | ------ |
| R93 | 兩級比對 | 前綴先於子序列；字首規則；關鍵字只比前綴；一個字元不做子序列 | 在 `FROM orders` 的語句裡打 `hid`，`hotel_id` 出現 | [ ] |
| R94 | 排序與上限 | 群組順序；`TestCompletionSource` 不改即過；子序列級依分數、長度、字母；上限 200 | — | [ ] |
| R95 | `.` 觸發 | `o.` 開、`1.` 不開、不認得的名稱不開；Backspace 刪回 `o.` 視窗留著 | 打 `SELECT 1.` 不跳視窗 | [ ] |
| R96 | 限定詞解析順序 | 別名 > CTE > 無別名表 > 目前資料庫的表 > PostgreSQL schema；巢狀同名取內層 | 打 `SELECT o. FROM orders o`（游標在 `o.` 後）列出 orders 的欄位 | [ ] |
| R97 | CTE 欄位 | 明確欄位清單、SELECT 清單推導、`*` 展開、運算式略過、沒有 schema 時也能補 | 打 `WITH t AS (SELECT id, name FROM hotel) SELECT t.`，只有 `id`、`name` | [ ] |
| R98 | 不完整語句 | 打字中、字串沒關、FROM 在游標後面都不 panic、有結果 | — | [ ] |
| R99 | 效能 | `BenchmarkComplete`（2,000 表 × 50 欄、5,000 行 buffer）單次平均小於 5ms，數字記進 PROGRESS | — | [ ] |
| R100 | 視窗操作不變 | 既有補全視窗測試不改即過；新 Kind 的顯示；用含 `Objects` 的 Schema 斷言 `v_hotel_city`、`mv_order_stats` 的候選 Kind 是 `view`、`mview` | 單擊候選接受（既有） | [ ] |

### 秘密、取消與共用保護

| R | 摘要 | (a) 單元測試 | (b) tmux 實測 | 狀態 |
| --- | ------ | -------------- | --------------- | ------ |
| R101 | 遮蔽與不落地 | URL 含密碼、用 `password_cmd` 兩種連線，讓每個 db 方法（含 `UseDatabase`）失敗：錯誤不含密碼原文、QueryEscape、PathEscape、userinfo 編碼，測試密碼含 `@:/%+ '`；UI 不再呼叫 `db.Sanitize`（掃描）；狀態列、視窗、`history.jsonl` 也不含 | 全部 tmux 項目跑完後 `grep -rF` 密碼原文 `p@:/%+ 'q` 與它的 URL 編碼 `p%40%3A%2F%25%2B%20%27q`（查 `$T/state`、`$T/config/dbee/settings.json`）與每次 `capture-pane` 的輸出都找不到（測試密碼含 `@:/%+ '`，URL 編碼才和原文不同；`ui.json`、`tabs.json`、`buffer.sql`、歷史都在 `$T/state/dbee`） | [ ] |
| R102 | Esc 順序 | 構造六格同時成立的各種組合，連按 Esc 依序處理；第 5 格在預覽等待時是 ROLLBACK | 連 `slow` 時開 Ctrl+P：第一次 Esc 取消連線、第二次關歷史 | [ ] |
| R103 | 工具列取消 | 查詢、預覽、套用、匯出、連線中可用；其他時候暗色、點了無效 | 連 `slow` 時點工具列 `[ 取消 ]` | [ ] |
| R104 | 有害目標與圖層改變 | 群組列、節標題、`[+]`、`x`、COMMIT、套用、匯出連點兩下只生效一次；中鍵連點分頁標籤只關一個；每種圖層改變都立 guard | 雙擊 `[+]` 只多一個分頁；中鍵連點標籤只關一個 | [ ] |
| R105 | 50x14 | 六種新視窗在 50x14 的 `View()` 都有完整按鈕列，`hit()` 在按鈕中心回傳對應 region | 50x14 逐一開六種視窗，capture 看到按鈕並點得到 | [ ] |
| R106 | 含密碼記號的語句不進歷史 | `CREATE USER u IDENTIFIED BY 'x-mark'`、`ALTER ROLE u PASSWORD 'x-mark'`、錯誤訊息裡有該字串：`history.jsonl` grep 不到 `x-mark`，只有標記；字串內與註解內的 `password` 不觸發；`SELECT 1` 照常記；預覽與套用的語句同樣處理；檔案 0600 | 在 `testdb-pg` 跑 `CREATE ROLE tmp_u PASSWORD 'x-mark'` 後 `grep -r x-mark $T/state` 只剩 `buffer.sql`、`tabs.json`（原樣保存，README 已說明），歷史沒有 | [ ] |
| R107 | state 目錄 0700 | 目錄預先建成 0755 後啟動：`StateDir()` 是 0700；新建時是 0700；`history.go`、`app.go`、`uistate.go` 三處都走同一個建立函式；擁有者不是自己時只警告 | `mkdir -m 755 $T/state/dbee` 後啟動，`stat -c %a` 為 700 | [ ] |

## 測試案例

### 正常路徑（tmux 端到端）

| # | 測試 | 預期結果 | 狀態 |
| --- | ------ | ---------- | ------ |
| 1 | M1 鍵盤：啟動後打 `pgro` -> Enter 連 `pg-ro` -> 跑 `SELECT count(*) FROM orders` -> 跑 `DELETE FROM orders WHERE id = 1` -> `C-o` 打 `prod` Enter 連 `pg-prod` -> 跑 UPDATE -> 按 n | `password_cmd` 跑一次；DELETE 被擋、紅字；正式庫跳確認，按 n 後「已取消執行」 | [ ] |
| 2 | M1 滑鼠：單擊 `archive` 群組收合 -> 點工具列連線 -> 點 `pg-prod` -> 右鍵資料表預覽 -> 右鍵儲存格複製值 | 全程不碰鍵盤完成 | [ ] |
| 3 | M2 鍵盤：`C-t` 開分頁 -> 資料庫窗格移到函式按 `d` -> `i` 插入 -> `M-e` 改成 `SELECT o. FROM orders o` 補全欄位 -> `C-r` -> `E` 匯出 Enter | 新分頁沒有重跑 `password_cmd`；定義插入不執行；匯出檔行數正確 | [ ] |
| 4 | M2 滑鼠：點 `[+]` -> 右鍵函式「看定義」-> 點 `[ 插入編輯區 i ]` -> 右鍵編輯區「用外部編輯器開啟」-> 工具列執行 -> 右鍵表頭「匯出到檔案…」-> 點 `[ 匯出 ]` | 全程不碰鍵盤完成 | [ ] |
| 5 | M3 鍵盤：`pg-prod` 跑 `UPDATE hotel SET stars = 4 WHERE id = 2` -> y（確認）-> 看「影響 1 筆」-> y（COMMIT）-> 預覽 hotel -> e 改 name -> `C-s` -> y | 兩段 y 各一次；COMMIT 與套用後值都更新；歷史有 COMMIT | [ ] |
| 6 | M3 滑鼠：雙擊儲存格 -> `[ 編輯 ]` -> 改值 -> `[ 確定 ]` -> 下框 `[ 套用 1 處 ]` -> `[ 套用 (y) ]`（等 0.5 秒再點） | 只用滑鼠完成，值更新 | [ ] |

### 邊界案例

| # | 測試 | 預期結果 | 狀態 |
| --- | ------ | ---------- | ------ |
| 1 | 50x14：連線搜尋、預覽、套用（5 句以上）、編輯、匯出、定義視窗 | 都在畫面內、按鈕可點（R105） | [ ] |
| 2 | 沒有任何連線；全部群組收合；過濾沒有符合 | 不 panic，提示正確 | [ ] |
| 3 | 9 個分頁、連線名稱含中文且很長、寬 50 | 標籤正確退化、不錯位 | [ ] |
| 4 | 預覽一句影響 0 筆的 UPDATE | 顯示「影響 0 筆」，仍可 COMMIT 或 ROLLBACK | [ ] |
| 5 | 結果排序後編輯第 1 列，再取消排序 | 暫存仍對到原本那一列 | [ ] |
| 6 | `password_cmd` 輸出剛好 4096 位元組與 4097 位元組 | 前者成功、後者「輸出過長」 | [ ] |
| 7 | `$EDITOR` 帶回 CRLF 與沒有結尾換行的內容 | 轉成 LF、只拿掉補的換行 | [ ] |
| 8 | 背景分頁匯出時開外部編輯器 30 秒 | 回來後匯出照常完成，檔案完整 | [ ] |
| 9 | `row_limit` 為 1 與 100000 | 畫面列數與截斷訊息正確 | [ ] |
| 10 | CTE 與外層用同一個別名、子查詢裡又用同名 | 取包住游標的最內層 | [ ] |
| 11 | 唯讀連線上註解提到 `set_config` 的 SELECT | 被擋（已知誤擋，方向安全） | [ ] |

### 錯誤處理

| # | 測試 | 預期結果 | 狀態 |
| --- | ------ | ---------- | ------ |
| 1 | `password_cmd` 指令不存在 | 「exit 127，找不到指令？」，不含指令內容 | [ ] |
| 2 | 唯讀讀回失敗（注入） | 連線被關，「無法把 <名稱> 設成唯讀，已中止連線」 | [ ] |
| 3 | 預覽中連線被 server 終止，或批次裡的 SELECT 觸發重連 | 「交易已由 server 回滾，沒有寫入」，沒有 COMMIT 鈕，重置之後一句都沒送出 | [ ] |
| 4 | 套用時目標列已被別人刪掉 | 整批回滾、暫存保留、指出第幾列 | [ ] |
| 5 | 匯出目錄不存在、目錄沒有寫入權限 | 報錯、不建目錄、不留暫存檔 | [ ] |
| 6 | `settings.json` 壞檔、`tabs.json` 壞檔或 `version: 2` | 用預設並提示；`tabs.json` 壞時改讀 `buffer.sql` | [ ] |
| 7 | 取定義沒有權限或逾時 | 視窗顯示「沒有權限看定義」或逾時訊息，使用者 session 不受影響 | [ ] |
| 8 | 外部編輯器被 SIGKILL | 視為非 0 結束，不套用，暫存目錄已刪 | [ ] |
| 9 | 全套 `go test ./...`、`go vet ./...` | 全綠 | [ ] |

## 備註

- MySQL 的 server 端唯讀、非交易引擎退回、函式定義在 GMS 上證明不了；這三項在真的 MySQL 8 上手動驗，結果記進 PROGRESS，驗之前 README 不宣稱已驗證。
- OSC52 實際寫入系統剪貼簿屬終端機行為，tmux 內不驗；以攔截 `tea.SetClipboard` 的單元測試為準。
- Batch 完成後隨 TASKS.md 一起封存。
