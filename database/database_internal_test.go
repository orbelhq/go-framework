package database

import (
	"net/url"
	"strings"
	"testing"
)

func TestTheURLGivesTheSourceOfTheDriver(t *testing.T) {
	const busy = "_pragma=busy_timeout(5000)"

	for _, test := range []struct{ url, want string }{
		{url: "sqlite:storage/database.sqlite", want: "storage/database.sqlite?" + busy},
		{url: "sqlite:/var/lib/shop.sqlite", want: "/var/lib/shop.sqlite?" + busy},
		{url: "sqlite:///var/lib/shop.sqlite", want: "/var/lib/shop.sqlite?" + busy},
		{url: "sqlite:shop.sqlite?_pragma=foreign_keys(1)", want: "shop.sqlite?_pragma=foreign_keys(1)"},
		{url: "sqlite:shop.sqlite?mode=ro", want: "shop.sqlite?mode=ro&" + busy},
		{url: "postgres://ada@db:5432/shop", want: "postgres://ada@db:5432/shop"},
		{url: "mysql://ada@db/shop?tls=true", want: "ada@tcp(db:3306)/shop?multiStatements=false&parseTime=true&tls=true"},
		{
			url:  "mysql://ada@db:3307/shop?multiStatements=true",
			want: "ada@tcp(db:3307)/shop?multiStatements=false&parseTime=true",
		},
	} {
		address, _ := url.Parse(test.url)

		if got := source(address, schemes[address.Scheme], false); got != test.want {
			t.Errorf("source(%s) = %q, want %q", test.url, got, test.want)
		}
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
