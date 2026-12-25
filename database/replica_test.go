package database_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/v3/database"
)

func TestAReplicaIsAServerOfTheSameDatabase(t *testing.T) {
	const other = "orbel: DATABASE_READ_URL must name a server of the same database as DATABASE_URL, PostgreSQL or MySQL"

	for _, wrong := range []struct {
		dialect  database.Dialect
		url, why string
	}{
		{database.Postgres, "mysql://db/shop", other},
		{database.SQLite, "postgres://db/shop", other},
		{database.SQLite, "sqlite:replica.sqlite", other},
		{database.Postgres, "oracle://db/shop", "orbel: DATABASE_READ_URL starts with sqlite:"},
		{database.Postgres, "postgres://ada:pa%ss@db/shop", "orbel: DATABASE_READ_URL is not a URL"},
		{database.Postgres, "postgresql://db/shop", "orbel: cannot open the replica of DATABASE_READ_URL: "},
	} {
		_, err := database.OpenReplica(wrong.dialect, wrong.url)
		if text := fmt.Sprint(err); !strings.Contains(text, wrong.why) || strings.Contains(text, "ss@") {
			t.Errorf("OpenReplica(%s, %s) = %s, want the error %q", wrong.dialect.Name(), wrong.url, text, wrong.why)
		}
	}
}
