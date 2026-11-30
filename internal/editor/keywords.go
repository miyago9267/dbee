package editor

import (
	"strings"

	"github.com/miyago9267/dbee/internal/sqlparse"
)

var commonKeywords = strings.Fields(`SELECT FROM WHERE AND OR NOT IN IS NULL LIKE BETWEEN EXISTS
	AS DISTINCT ALL ANY SOME UNION INTERSECT EXCEPT
	JOIN INNER LEFT RIGHT FULL OUTER CROSS NATURAL ON USING
	GROUP BY HAVING ORDER ASC DESC LIMIT OFFSET
	INSERT INTO VALUES UPDATE SET DELETE REPLACE TRUNCATE
	CREATE ALTER DROP TABLE VIEW INDEX UNIQUE DATABASE SCHEMA COLUMN ADD RENAME TO
	PRIMARY KEY FOREIGN REFERENCES CONSTRAINT CHECK DEFAULT AUTO_INCREMENT
	CASE WHEN THEN ELSE END WITH RECURSIVE OVER PARTITION WINDOW
	COUNT SUM AVG MIN MAX COALESCE IFNULL NULLIF CAST CONCAT
	EXPLAIN ANALYZE DESCRIBE SHOW USE BEGIN COMMIT ROLLBACK TRANSACTION
	TRUE FALSE INTERVAL TIMESTAMP DATE TIME`)

var dialectKeywords = map[sqlparse.Dialect][]string{
	sqlparse.MySQL:    strings.Fields(`DATABASES TABLES COLUMNS STATUS VARIABLES PROCESSLIST ENGINE CHARSET COLLATE UNSIGNED STRAIGHT_JOIN FORCE IGNORE DUPLICATE`),
	sqlparse.Postgres: strings.Fields(`RETURNING ILIKE SIMILAR LATERAL SERIAL BIGSERIAL JSONB MATERIALIZED CONCURRENTLY VACUUM TABLESPACE EXTENSION`),
}

// KeywordCandidates 回傳以 prefix 開頭（不分大小寫）的 SQL 關鍵字；與 prefix 完全相同的不列出。
func KeywordCandidates(prefix string, d sqlparse.Dialect) []Candidate {
	up := strings.ToUpper(prefix)
	var out []Candidate
	for _, list := range [][]string{commonKeywords, dialectKeywords[d]} {
		for _, k := range list {
			if strings.HasPrefix(k, up) && k != up {
				out = append(out, Candidate{k, "keyword"})
			}
		}
	}
	return out
}
