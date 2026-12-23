package database

import (
	"net/url"
	"slices"
	"strings"
	"testing"
)

// The pragmas and the lock of the transactions that a SQLite source has unless its URL sets them.
const (
	immediate = "&_txlock=immediate"
	busy      = "_pragma=busy_timeout(5000)"
	defaults  = busy + "&_pragma=foreign_keys(1)" + immediate
)

// sources are URLs and the source that the driver gets from each.
var sources = [][2]string{
	{"sqlite:storage/database.sqlite", "storage/database.sqlite?" + defaults},
	{"sqlite:/var/lib/shop.sqlite", "/var/lib/shop.sqlite?" + defaults},
	{"sqlite:///var/lib/shop.sqlite", "/var/lib/shop.sqlite?" + defaults},
	{"sqlite:shop.sqlite?_pragma=foreign_keys(0)", "shop.sqlite?_pragma=foreign_keys(0)&" + busy + immediate},
	{"sqlite:shop.sqlite?_pragma=FOREIGN_KEYS%20=%200", "shop.sqlite?_pragma=FOREIGN_KEYS%20=%200&" + busy + immediate},
	{"sqlite:shop.sqlite?_pragma=foreign_keys", "shop.sqlite?_pragma=foreign_keys&" + defaults},
	{"sqlite:shop.sqlite?_pragma=main.foreign_keys(0)", "shop.sqlite?_pragma=main.foreign_keys(0)&" + busy + immediate},
	{"sqlite:shop.sqlite?_pragma=busy_timeout(100)", "shop.sqlite?_pragma=busy_timeout(100)&_pragma=foreign_keys(1)" +
		immediate},
	{"sqlite:shop.sqlite?_txlock=deferred", "shop.sqlite?_txlock=deferred&" + busy + "&_pragma=foreign_keys(1)"},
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
