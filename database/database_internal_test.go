package database

import (
	"net/url"
	"strings"
	"testing"
)

func TestTheURLGivesTheSourceOfTheDriver(t *testing.T) {
	for databaseURL, want := range map[string]string{
		"sqlite:storage/database.sqlite":                "storage/database.sqlite?_pragma=busy_timeout(5000)",
		"sqlite:/var/lib/shop.sqlite":                   "/var/lib/shop.sqlite?_pragma=busy_timeout(5000)",
		"sqlite:///var/lib/shop.sqlite":                 "/var/lib/shop.sqlite?_pragma=busy_timeout(5000)",
		"sqlite:shop.sqlite?_pragma=foreign_keys(1)":    "shop.sqlite?_pragma=foreign_keys(1)",
		"sqlite:shop.sqlite?mode=ro":                    "shop.sqlite?mode=ro&_pragma=busy_timeout(5000)",
		"postgres://ada@db:5432/shop":                   "postgres://ada@db:5432/shop",
		"mysql://ada@db/shop?tls=true":                  "ada@tcp(db:3306)/shop?multiStatements=false&parseTime=true&tls=true",
		"mysql://ada@db:3307/shop?multiStatements=true": "ada@tcp(db:3307)/shop?multiStatements=false&parseTime=true",
	} {
		address, _ := url.Parse(databaseURL)
		dialect := address.Scheme

		if got := source(address, dialect, false); got != want {
			t.Errorf("source(%s) = %q, want %q", databaseURL, got, want)
		}
	}
}

func TestOnlyTheMigrationsRunSeveralStatementsOnMySQL(t *testing.T) {
	address, _ := url.Parse("mysql://ada@db/shop")

	if got, want := source(address, "mysql", true), "ada@tcp(db:3306)/shop?multiStatements=true&parseTime=true"; got != want {
		t.Errorf("source for the migrations = %q, want %q", got, want)
	}
}

func TestTheMySQLSourceKeepsThePassword(t *testing.T) {
	address := &url.URL{Scheme: "mysql", User: url.UserPassword("ada", "pa55"), Host: "db", Path: "/shop"}

	if got := source(address, "mysql", false); !strings.HasPrefix(got, "ada:pa55@tcp(db:3306)/shop?") {
		t.Errorf("source = %q, want the password after the user", got)
	}
}
