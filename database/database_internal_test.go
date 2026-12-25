package database

import (
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

// The pragmas that a SQLite source has unless its URL sets them.
const (
	busy     = "_pragma=busy_timeout(5000)"
	journal  = "&_pragma=journal_mode(WAL)&_txlock=immediate&_time_format=sqlite"
	defaults = busy + "&_pragma=foreign_keys(1)" + journal
)

// sources are URLs and the source that the driver gets from each.
var sources = [][2]string{
	{"sqlite:storage/database.sqlite", "storage/database.sqlite?" + defaults},
	{"sqlite:/var/lib/shop.sqlite", "/var/lib/shop.sqlite?" + defaults},
	{"sqlite:///var/lib/shop.sqlite", "/var/lib/shop.sqlite?" + defaults},
	{"sqlite:shop.sqlite?_pragma=foreign_keys(0)", "shop.sqlite?_pragma=foreign_keys(0)&" + busy + journal},
	{"sqlite:shop.sqlite?_pragma=FOREIGN_KEYS%20=%200", "shop.sqlite?_pragma=FOREIGN_KEYS%20=%200&" + busy + journal},
	{"sqlite:shop.sqlite?_pragma=foreign_keys", "shop.sqlite?_pragma=foreign_keys&" + defaults},
	{"sqlite:shop.sqlite?_pragma=main.foreign_keys(0)", "shop.sqlite?_pragma=main.foreign_keys(0)&" + busy + journal},
	{"sqlite:shop.sqlite?_pragma=busy_timeout(100)",
		"shop.sqlite?_pragma=busy_timeout(100)&_pragma=foreign_keys(1)" + journal},
	{"sqlite:shop.sqlite?mode=ro", "shop.sqlite?mode=ro&" + defaults},
	{"postgres://ada@db:5432/shop", "postgres://ada@db:5432/shop"},
	{"mysql://ada@db/shop?tls=true", "ada@tcp(db:3306)/shop?multiStatements=false&parseTime=true&tls=true"},
	{"mysql://ada@db:3307/shop?multiStatements=true", "ada@tcp(db:3307)/shop?multiStatements=false&parseTime=true"},
}

func TestTheURLGivesTheSourceOfTheDriver(t *testing.T) {
	got, want := make([]string, len(sources)), make([]string, len(sources))

	for i, test := range sources {
		address, _ := url.Parse(test[0])
		got[i], want[i] = source(address, schemes[address.Scheme], false), test[1]
	}

	if !slices.Equal(got, want) {
		t.Errorf("sources = %q, want %q", got, want)
	}
}

func TestOnlyTheMigrationsRunSeveralStatementsOnMySQL(t *testing.T) {
	address, _ := url.Parse("mysql://ada@db/shop")

	want := "ada@tcp(db:3306)/shop?multiStatements=true&parseTime=true"
	if got := source(address, MySQL, true); got != want {
		t.Errorf("source for the migrations = %q, want %q", got, want)
	}
}

func TestTheMySQLSourceKeepsThePassword(t *testing.T) {
	address := &url.URL{Scheme: "mysql", User: url.UserPassword("ada", "pa55"), Host: "db", Path: "/shop"}

	if got := source(address, MySQL, false); !strings.HasPrefix(got, "ada:pa55@tcp(db:3306)/shop?") {
		t.Errorf("source = %q, want the password after the user", got)
	}
}

func TestTheConnectionLimitIsTheStatementOfEachDialect(t *testing.T) {
	limits(t, "postgres://db/shop", "SELECT set_config('statement_timeout', '1500', false) "+
		"WHERE current_setting('statement_timeout') = '0'")
	limits(t, "postgres://db/shop?statement_timeout=0", "")
	limits(t, "mysql://db/shop",
		"SET SESSION innodb_lock_wait_timeout = 2 /*!50708 , SESSION max_execution_time = 1500 */ "+
			"/*M!100100 , SESSION max_statement_time = 1.5 */")
	limits(t, "mysql://db/shop?max_statement_time=3", "SET SESSION innodb_lock_wait_timeout = 2 "+
		"/*!50708 , SESSION max_execution_time = 1500 */ "+
		"/*M!100100 , SESSION max_statement_time = @@SESSION.max_statement_time */")
	limits(t, "sqlite:shop.sqlite", "")
}

// limits fails the test unless a statement timeout of 1.5 seconds is this statement on the database of the URL, and
// none is no statement.
func limits(t *testing.T, databaseURL, want string) {
	t.Helper()

	address, dialect, err := parseURL("DATABASE_URL", databaseURL)
	if err != nil {
		t.Fatal(err)
	}

	given := address.Query()
	if got := connectionLimit(dialect, given, 1500*time.Millisecond); got != want {
		t.Errorf("the limit on %s = %q, want %q", databaseURL, got, want)
	}

	if got := connectionLimit(dialect, given, 0); got != "" {
		t.Errorf("no limit on %s = %q, want no statement", databaseURL, got)
	}
}
