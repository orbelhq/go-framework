package database

import (
	"net/url"
	"testing"
)

func TestTheURLGivesTheSourceOfTheDriver(t *testing.T) {
	for databaseURL, want := range map[string]string{
		"sqlite:storage/database.sqlite":                "storage/database.sqlite",
		"sqlite:/var/lib/shop.sqlite":                   "/var/lib/shop.sqlite",
		"sqlite:///var/lib/shop.sqlite":                 "/var/lib/shop.sqlite",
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
