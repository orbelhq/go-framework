package database

import (
	"net/url"
	"testing"
)

func TestTheURLGivesTheSourceOfTheDriver(t *testing.T) {
	for databaseURL, want := range map[string]string{
		"sqlite:storage/database.sqlite": "storage/database.sqlite",
		"sqlite:/var/lib/shop.sqlite":    "/var/lib/shop.sqlite",
		"sqlite:///var/lib/shop.sqlite":  "/var/lib/shop.sqlite",
		"postgres://ada@db:5432/shop":    "postgres://ada@db:5432/shop",
		"mysql://ada@db/shop?tls=true":   "ada@tcp(db:3306)/shop?multiStatements=true&parseTime=true&tls=true",
		"mysql://ada@db:3307/shop":       "ada@tcp(db:3307)/shop?multiStatements=true&parseTime=true",
	} {
		address, _ := url.Parse(databaseURL)
		dialect := address.Scheme

		if got := source(address, dialect); got != want {
			t.Errorf("source(%s) = %q, want %q", databaseURL, got, want)
		}
	}
}
