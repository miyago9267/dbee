package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/miyago9267/dbee/internal/sqlparse"
)

// TableStructure 是一張資料表的欄位、索引與外鍵。
type TableStructure struct {
	Columns     []ColumnInfo
	Indexes     []IndexInfo
	ForeignKeys []ForeignKeyInfo
}

// ColumnInfo 是一個欄位；Default 為 nil 表示無預設或預設為 NULL，字串 "NULL" 則照原文保留。
type ColumnInfo struct {
	Name, Type     string
	Nullable       bool
	Key            string // PRI / UNI / MUL 或空
	Default        *string
	Extra, Comment string
}

// IndexInfo 是一個索引，Columns 依索引內順序。
type IndexInfo struct {
	Name    string
	Columns []string
	Unique  bool
	Type    string // MySQL: BTREE 等；PostgreSQL: access method
}

// ForeignKeyInfo 是一個外鍵；PostgreSQL 的 RefTable 在非 public schema 時為 schema.table。
type ForeignKeyInfo struct {
	Name                string
	Columns, RefColumns []string
	RefTable            string
	OnUpdate, OnDelete  string
}

const defaultStructureTimeout = 10 * time.Second

// structureTimeout 是 Structure 的整體逾時，測試會縮短它。
var structureTimeout = defaultStructureTimeout

// poolRef 是連線池與 MySQL 目前資料庫的不可變快照，讓 Structure 不必取 s.mu。
type poolRef struct {
	db    *sql.DB
	curDB string
}

// publish 把目前的 s.db 與 s.curDB 發布成新快照；呼叫端須持有 s.mu 或尚未共享 session。
func (s *session) publish() { s.ref.Store(&poolRef{db: s.db, curDB: s.curDB}) }

func (s *session) Structure(ctx context.Context, table string) (*TableStructure, error) {
	ref := s.ref.Load()
	if ref == nil || ref.db == nil {
		return nil, errNoConn
	}
	scope, name := ref.curDB, table
	if s.d == sqlparse.MySQL {
		if scope == "" {
			return nil, errors.New("尚未選擇資料庫")
		}
	} else if i := strings.IndexByte(table, '.'); i >= 0 {
		scope, name = table[:i], table[i+1:]
	} else {
		scope = "public"
	}
	qctx, cancel := context.WithTimeout(ctx, structureTimeout)
	defer cancel()
	st, err := s.loadStructure(qctx, ref.db, scope, name)
	if err == nil && len(st.Columns) == 0 {
		return nil, fmt.Errorf("找不到資料表 %s", table)
	}
	if err != nil {
		switch {
		case qctx.Err() != nil && ctx.Err() == nil:
			return nil, fmt.Errorf("取得結構逾時（%s）", structureTimeout)
		case strings.Contains(err.Error(), "database is closed"):
			return nil, errors.New("連線已切換，請重新開表")
		}
		return nil, s.wrap(err)
	}
	return st, nil
}

func (s *session) loadStructure(ctx context.Context, db *sql.DB, scope, name string) (*TableStructure, error) {
	st := &TableStructure{}
	q := mysqlStructure
	if s.d == sqlparse.Postgres {
		q = pgStructure
	}
	if err := queryEach(ctx, db, q.columns, scope, name, func(r *sql.Rows) error {
		var c ColumnInfo
		var null, def sql.NullString
		if err := r.Scan(&c.Name, &c.Type, &null, &c.Key, &def, &c.Extra, &c.Comment); err != nil {
			return err
		}
		c.Nullable = null.String == "YES"
		// PostgreSQL 的 DEFAULT NULL 會存成 NULL::type，等同無預設；帶引號的 'NULL' 字串不受影響
		if def.Valid && !(s.d == sqlparse.Postgres && (def.String == "NULL" || strings.HasPrefix(def.String, "NULL::"))) {
			c.Default = &def.String
		}
		st.Columns = append(st.Columns, c)
		return nil
	}); err != nil || len(st.Columns) == 0 {
		return st, err
	}
	byName := map[string]int{}
	if err := queryEach(ctx, db, q.indexes, scope, name, func(r *sql.Rows) error {
		var n, typ, col string
		var unique bool
		if err := r.Scan(&n, &unique, &typ, &col); err != nil {
			return err
		}
		i, ok := byName[n]
		if !ok {
			i = len(st.Indexes)
			byName[n] = i
			st.Indexes = append(st.Indexes, IndexInfo{Name: n, Unique: unique, Type: typ})
		}
		st.Indexes[i].Columns = append(st.Indexes[i].Columns, col)
		return nil
	}); err != nil {
		return nil, err
	}
	sort.SliceStable(st.Indexes, func(i, j int) bool {
		return st.Indexes[i].Name == "PRIMARY" && st.Indexes[j].Name != "PRIMARY"
	})
	byName = map[string]int{}
	if err := queryEach(ctx, db, q.fks, scope, name, func(r *sql.Rows) error {
		var n, col, refCol, refSchema, refTable, upd, del string
		if err := r.Scan(&n, &col, &refCol, &refSchema, &refTable, &upd, &del); err != nil {
			return err
		}
		i, ok := byName[n]
		if !ok {
			i = len(st.ForeignKeys)
			byName[n] = i
			if refSchema != "" && refSchema != scope && refSchema != "public" {
				refTable = refSchema + "." + refTable
			}
			st.ForeignKeys = append(st.ForeignKeys, ForeignKeyInfo{Name: n, RefTable: refTable, OnUpdate: fkAction(upd), OnDelete: fkAction(del)})
		}
		st.ForeignKeys[i].Columns = append(st.ForeignKeys[i].Columns, col)
		st.ForeignKeys[i].RefColumns = append(st.ForeignKeys[i].RefColumns, refCol)
		return nil
	}); err != nil {
		return nil, err
	}
	return st, nil
}

// fkAction 把 PostgreSQL 的單字元代碼轉成文字；MySQL 本來就是文字，原樣回傳。
func fkAction(v string) string {
	switch v {
	case "a":
		return "NO ACTION"
	case "r":
		return "RESTRICT"
	case "c":
		return "CASCADE"
	case "n":
		return "SET NULL"
	case "d":
		return "SET DEFAULT"
	}
	return v
}

func queryEach(ctx context.Context, db *sql.DB, q, scope, name string, each func(*sql.Rows) error) error {
	rows, err := db.QueryContext(ctx, q, scope, name)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := each(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// 三組固定的唯讀查詢；scope 與表名一律以綁定參數傳入。欄位順序與 loadStructure 的 Scan 對應。
var mysqlStructure = struct{ columns, indexes, fks string }{
	columns: `SELECT column_name, column_type, is_nullable, column_key, column_default, extra, column_comment
		FROM information_schema.columns WHERE table_schema = ? AND table_name = ? ORDER BY ordinal_position`,
	indexes: `SELECT index_name, non_unique = 0, index_type, column_name
		FROM information_schema.statistics WHERE table_schema = ? AND table_name = ? ORDER BY index_name, seq_in_index`,
	fks: `SELECT k.constraint_name, k.column_name, k.referenced_column_name, k.referenced_table_schema, k.referenced_table_name, r.update_rule, r.delete_rule
		FROM information_schema.key_column_usage k
		JOIN information_schema.referential_constraints r
		  ON r.constraint_schema = k.constraint_schema AND r.constraint_name = k.constraint_name AND r.table_name = k.table_name
		WHERE k.table_schema = ? AND k.table_name = ? AND k.referenced_table_name IS NOT NULL
		ORDER BY k.constraint_name, k.ordinal_position`,
}

var pgStructure = struct{ columns, indexes, fks string }{
	columns: `SELECT a.attname::text, format_type(a.atttypid, a.atttypmod),
		CASE WHEN a.attnotnull THEN 'NO' ELSE 'YES' END,
		CASE
		  WHEN EXISTS (SELECT 1 FROM pg_index i WHERE i.indrelid = a.attrelid AND i.indisprimary AND a.attnum = ANY (i.indkey)) THEN 'PRI'
		  WHEN EXISTS (SELECT 1 FROM pg_index i WHERE i.indrelid = a.attrelid AND i.indisunique AND i.indnatts = 1 AND i.indkey[0] = a.attnum) THEN 'UNI'
		  WHEN EXISTS (SELECT 1 FROM pg_index i WHERE i.indrelid = a.attrelid AND i.indkey[0] = a.attnum) THEN 'MUL'
		  ELSE '' END,
		pg_get_expr(d.adbin, d.adrelid),
		CASE WHEN a.attidentity <> '' THEN 'identity' WHEN a.attgenerated <> '' THEN 'generated' ELSE '' END,
		COALESCE(col_description(c.oid, a.attnum), '')
		FROM pg_attribute a
		JOIN pg_class c ON c.oid = a.attrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
		WHERE n.nspname = $1 AND c.relname = $2 AND c.relkind IN ('r', 'p') AND a.attnum > 0 AND NOT a.attisdropped
		ORDER BY a.attnum`,
	indexes: `SELECT ic.relname::text, i.indisunique, am.amname::text, pg_get_indexdef(i.indexrelid, k.ord::int, true)
		FROM pg_index i
		JOIN pg_class ic ON ic.oid = i.indexrelid
		JOIN pg_class c ON c.oid = i.indrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_am am ON am.oid = ic.relam
		CROSS JOIN LATERAL generate_series(1, i.indnkeyatts::int) AS k(ord)
		WHERE n.nspname = $1 AND c.relname = $2
		ORDER BY i.indisprimary DESC, ic.relname, k.ord`,
	fks: `SELECT con.conname::text, a.attname::text, ra.attname::text, rn.nspname::text, rc.relname::text, con.confupdtype::text, con.confdeltype::text
		FROM pg_constraint con
		JOIN pg_class c ON c.oid = con.conrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_class rc ON rc.oid = con.confrelid
		JOIN pg_namespace rn ON rn.oid = rc.relnamespace
		CROSS JOIN LATERAL unnest(con.conkey, con.confkey) WITH ORDINALITY AS k(att, ratt, ord)
		JOIN pg_attribute a ON a.attrelid = con.conrelid AND a.attnum = k.att
		JOIN pg_attribute ra ON ra.attrelid = con.confrelid AND ra.attnum = k.ratt
		WHERE con.contype = 'f' AND n.nspname = $1 AND c.relname = $2
		ORDER BY con.conname, k.ord`,
}
