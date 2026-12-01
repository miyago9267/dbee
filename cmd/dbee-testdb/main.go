// Command dbee-testdb 在本機 127.0.0.1 起 MySQL（go-mysql-server）與 PostgreSQL（embedded-postgres），
// 灌入範例資料，並在 stdout 印出可放進 connections.json 的內容。收到 SIGINT、SIGTERM、SIGHUP 時關閉。
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	sqle "github.com/dolthub/go-mysql-server"
	"github.com/dolthub/go-mysql-server/memory"
	"github.com/dolthub/go-mysql-server/server"
	gms "github.com/dolthub/go-mysql-server/sql"
	embeddedpg "github.com/fergusstrange/embedded-postgres"
	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/miyago9267/dbee/internal/config"
)

const (
	mysqlUser = "root"
	mysqlPass = "testpass"
	pgUser    = "tester"
	pgPass    = "testpass"
	dbName    = "testdb"
)

func main() {
	mysqlPort := flag.Int("mysql-port", 33306, "MySQL port（0 為隨機）")
	pgPort := flag.Int("pg-port", 35432, "PostgreSQL port（0 為隨機）")
	flag.Parse()
	if err := run(*mysqlPort, *pgPort); err != nil {
		fmt.Fprintln(os.Stderr, "dbee-testdb:", err)
		os.Exit(1)
	}
}

func run(mysqlPort, pgPort int) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()

	msrv, mport, err := startMySQL(mysqlPort)
	if err != nil {
		return fmt.Errorf("MySQL: %w", err)
	}
	defer msrv.Close()
	if err := seed("mysql", fmt.Sprintf("%s:%s@tcp(127.0.0.1:%d)/%s", mysqlUser, mysqlPass, mport, dbName)); err != nil {
		return fmt.Errorf("MySQL 灌資料: %w", err)
	}

	pgurl, stopPG, err := startPostgres(pgPort)
	if err != nil {
		return fmt.Errorf("PostgreSQL: %w", err)
	}
	defer stopPG()
	if err := seed("pgx", pgurl); err != nil {
		return fmt.Errorf("PostgreSQL 灌資料: %w", err)
	}

	myurl := fmt.Sprintf("%s:%s@tcp(127.0.0.1:%d)/%s", mysqlUser, mysqlPass, mport, dbName)
	out, _ := json.MarshalIndent([]config.Connection{
		{ID: "testdb-mysql", Name: "testdb-mysql", Type: "mysql", URL: myurl},
		{ID: "testdb-pg", Name: "testdb-pg", Type: "postgres", URL: pgurl},
		{ID: "testdb-mysql-prod", Name: "testdb-mysql-prod", Type: "mysql", URL: myurl, Prod: true},
	}, "", "  ")
	fmt.Println(string(out))
	fmt.Fprintf(os.Stderr, "dbee-testdb 就緒：MySQL 127.0.0.1:%d，PostgreSQL 127.0.0.1:%d，Ctrl+C 結束\n", mport, portOf(pgurl))

	<-ctx.Done()
	fmt.Fprintln(os.Stderr, "dbee-testdb 關閉中…")
	return nil
}

func portOf(u string) int {
	pu, _ := url.Parse(u)
	var p int
	fmt.Sscan(pu.Port(), &p)
	return p
}

func startMySQL(port int) (*server.Server, int, error) {
	pro := memory.NewDBProvider(memory.NewDatabase(dbName))
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, 0, fmt.Errorf("port %d 無法使用（可能已被其他程式佔用，可用 --mysql-port 換一個）: %w", port, err)
	}
	srv, err := server.NewServer(server.Config{Protocol: "tcp", Listener: l}, sqle.NewDefault(pro), gms.NewContext, memory.NewSessionBuilder(pro), nil)
	if err != nil {
		return nil, 0, err
	}
	go srv.Start()
	return srv, l.Addr().(*net.TCPAddr).Port, nil
}

func startPostgres(port int) (string, func(), error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", nil, err
	}
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return "", nil, fmt.Errorf("port %d 無法使用（可能已被其他程式佔用，可用 --pg-port 換一個）: %w", port, err)
	}
	port = l.Addr().(*net.TCPAddr).Port
	l.Close()
	tmp, err := os.MkdirTemp("", "dbee-testdb-pg-")
	if err != nil {
		return "", nil, err
	}
	cfg := embeddedpg.DefaultConfig().Version(embeddedpg.V17).Port(uint32(port)).
		Username(pgUser).Password(pgPass).Database(dbName).
		CachePath(filepath.Join(home, ".cache", "dbee-test")).
		RuntimePath(filepath.Join(tmp, "run")).DataPath(filepath.Join(tmp, "data")).
		Locale("C").Logger(nil)
	srv := embeddedpg.NewDatabase(cfg)
	if err := srv.Start(); err != nil {
		os.RemoveAll(tmp)
		return "", nil, err
	}
	u := url.URL{Scheme: "postgres", User: url.UserPassword(pgUser, pgPass), Host: fmt.Sprintf("127.0.0.1:%d", port), Path: "/" + dbName, RawQuery: "sslmode=disable"}
	return u.String(), func() { srv.Stop(); os.RemoveAll(tmp) }, nil
}

var (
	cities = []string{"台北", "高雄", "花蓮", "台南", "宜蘭", "墾丁"}
	names  = []string{"王小明", "陳雅婷", "林志豪", "張美玲", "李建國", "黃淑芬", "吳俊傑", "劉怡君"}
	stats  = []string{"pending", "paid", "cancelled", "refunded"}
)

func seed(driver, dsn string) error {
	d, err := sql.Open(driver, dsn)
	if err != nil {
		return err
	}
	defer d.Close()
	stmts := []string{
		`CREATE TABLE hotel (id INT PRIMARY KEY, name VARCHAR(100), city VARCHAR(50), stars INT, intro TEXT, tags JSON)`,
		`CREATE TABLE hotel_room (id INT PRIMARY KEY, hotel_id INT, name VARCHAR(100), price DECIMAL(10,2), capacity INT, note VARCHAR(200))`,
		`CREATE TABLE orders (id INT PRIMARY KEY, hotel_id INT, room_id INT, guest VARCHAR(50), status VARCHAR(20), amount DECIMAL(10,2), note TEXT, meta JSON, created_at TIMESTAMP)`,
	}
	long := strings.Repeat("這是一段很長的介紹文字，用來測試欄寬截斷與完整內容檢視。", 6)
	var hotels, rooms []string
	for i := 1; i <= 12; i++ {
		intro := "NULL"
		if i%3 != 0 {
			intro = "'" + long + "'"
		}
		hotels = append(hotels, fmt.Sprintf(`(%d, '%s大飯店 %d', '%s', %d, %s, '{"wifi": true, "tags": ["親子", "景觀"], "floor": %d}')`,
			i, cities[i%len(cities)], i, cities[i%len(cities)], 3+i%3, intro, i))
		for r := 1; r <= 3; r++ {
			note := "NULL"
			if r == 2 {
				note = "'含早餐，可加床'"
			}
			rooms = append(rooms, fmt.Sprintf(`(%d, %d, '%s房 %d', %d.50, %d, %s)`, i*10+r, i, []string{"標準", "豪華", "套"}[r-1], r, 2000+r*1500, r+1, note))
		}
	}
	stmts = append(stmts,
		"INSERT INTO hotel VALUES "+strings.Join(hotels, ","),
		"INSERT INTO hotel_room VALUES "+strings.Join(rooms, ","))
	const total, batch = 2500, 250
	for start := 1; start <= total; start += batch {
		var vals []string
		for i := start; i < start+batch; i++ {
			note := "NULL"
			if i%4 == 0 {
				note = "'客人希望晚到，" + long[:90] + "'"
			}
			vals = append(vals, fmt.Sprintf(`(%d, %d, %d, '%s', '%s', %d.25, %s, '{"source": "%s", "nights": %d}', '2026-11-%02d 12:%02d:00')`,
				i, i%12+1, (i%12+1)*10+i%3+1, names[i%len(names)], stats[i%len(stats)], 1000+i%500*10, note,
				[]string{"web", "app", "phone"}[i%3], 1+i%5, 1+i%28, i%60))
		}
		stmts = append(stmts, "INSERT INTO orders VALUES "+strings.Join(vals, ","))
	}
	// 分頁邊界表：剛好一頁、多一筆、多頁
	for _, n := range []int{1000, 1001, 2500} {
		stmts = append(stmts, fmt.Sprintf(`CREATE TABLE rows_%d (id INT PRIMARY KEY, label VARCHAR(50))`, n))
		for start := 1; start <= n; start += batch {
			var vals []string
			for i := start; i < start+batch && i <= n; i++ {
				vals = append(vals, fmt.Sprintf(`(%d, 'row %d')`, i, i))
			}
			stmts = append(stmts, fmt.Sprintf("INSERT INTO rows_%d VALUES %s", n, strings.Join(vals, ",")))
		}
	}
	// 索引與外鍵放在灌資料之後，手動驗收表結構的三段內容用（複合索引、唯一索引、外鍵含 ON DELETE）
	if driver == "mysql" {
		// go-mysql-server 不把主鍵當成外鍵可用的索引，要另建
		stmts = append(stmts, `CREATE INDEX idx_hotel_id ON hotel (id)`, `CREATE INDEX idx_room_id ON hotel_room (id)`)
	}
	stmts = append(stmts,
		`CREATE UNIQUE INDEX uq_hotel_name_city ON hotel (name, city)`,
		`CREATE INDEX idx_hotel_city_stars ON hotel (city, stars)`,
		`CREATE UNIQUE INDEX uq_room_hotel_name ON hotel_room (hotel_id, name)`,
		`ALTER TABLE hotel_room ADD CONSTRAINT fk_room_hotel FOREIGN KEY (hotel_id) REFERENCES hotel (id) ON DELETE CASCADE`,
		`CREATE INDEX idx_orders_hotel_status ON orders (hotel_id, status)`,
		`ALTER TABLE orders ADD CONSTRAINT fk_orders_hotel FOREIGN KEY (hotel_id) REFERENCES hotel (id) ON DELETE CASCADE ON UPDATE RESTRICT`,
		`ALTER TABLE orders ADD CONSTRAINT fk_orders_room FOREIGN KEY (room_id) REFERENCES hotel_room (id) ON DELETE RESTRICT`)
	for _, s := range stmts {
		if _, err := d.Exec(s); err != nil {
			return fmt.Errorf("%.60s…: %w", s, err)
		}
	}
	return nil
}
