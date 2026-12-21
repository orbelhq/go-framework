package database

import (
	"net/url"
	"slices"
	"strings"
	"testing"
)

// busy is the busy timeout of every SQLite source.
const busy = "_pragma=busy_timeout(5000)"

func TestTheURLGivesTheSourceOfTheDriver(t *testing.T) {
	tests := [][2]string{
		{"sqlite:storage/database.sqlite", "storage/database.sqlite?" + busy},
		{"sqlite:/var/lib/shop.sqlite", "/var/lib/shop.sqlite?" + busy},
		{"sqlite:///var/lib/shop.sqlite", "/var/lib/shop.sqlite?" + busy},
		{"sqlite:shop.sqlite?_pragma=foreign_keys(1)", "shop.sqlite?_pragma=foreign_keys(1)"},
		{"sqlite:shop.sqlite?mode=ro", "shop.sqlite?mode=ro&" + busy},
		{"postgres://ada@db:5432/shop", "postgres://ada@db:5432/shop"},
		{"mysql://ada@db/shop?tls=true", "ada@tcp(db:3306)/shop?multiStatements=false&parseTime=true&tls=true"},
		{"mysql://ada@db:3307/shop?multiStatements=true", "ada@tcp(db:3307)/shop?multiStatements=false&parseTime=true"},
	}
	got, want := make([]string, len(tests)), make([]string, len(tests))

	for i, test := range tests {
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
