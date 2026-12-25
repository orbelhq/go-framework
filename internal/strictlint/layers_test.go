package strictlint_test

import (
	"strings"
	"testing"
)

const (
	module = "github.com/orbelhq/go-framework/v2"
	store  = module + "/store"
)

// importing is a file of a package that imports these paths from its line 4, then holds the code.
func importing(name, code string, paths ...string) string {
	return "package " + name + "\n\nimport (\n\t\"" + strings.Join(paths, "\"\n\t\"") + "\"\n)\n\n" + code + "\n"
}

// layeredFiles are the files of a domain in layers, by path, each followed by its findings.
var layeredFiles = map[string][]string{
	"internal/orders/module.go": {
		importing("orders", "var all = users.Module", "shop/internal/orders/http", "shop/internal/orders/infrastructure",
			"shop/internal/users"),
		"9:11: users.Module is the entry of another domain: call its service instead (roles)",
	},
	"internal/orders/domain/order.go": {
		importing("domain", "", "crypto/tls", "math/big", "os", "shop/internal/orders/http", "strings"),
		"4:2: crypto/tls is refused in the domain, which only uses itself and what computes (roles)",
		"6:2: os is refused in the domain, which only uses itself and what computes (roles)",
		"7:2: shop/internal/orders/http is refused in the domain, which only uses itself and what computes (roles)",
	},
	"internal/orders/domain/totals.go": {importing("domain", "", "shop/internal/orders/domain/values")},
	"internal/orders/domain/values/money.go": {
		importing("values", "", "database/sql", "math", "net/http", "shop/internal/orders/domain/values/currency",
			"shop/internal/billing/domain/values"),
		"4:2: database/sql is refused in the domain, which only uses itself and what computes (roles)",
		"6:2: net/http is refused in the domain, which only uses itself and what computes (roles)",
		"8:2: shop/internal/billing/domain/values is refused in the domain, which only uses itself and what computes (roles)",
	},
	"internal/orders/application/refund/refund.go": {
		importing("refund", "", module+"/cache", module+"/problem", "net/http/httputil", "net/url", "os", "os/exec",
			"shop/internal/orders/application", "shop/internal/orders/domain/values", "strings"),
		"4:2: " + module + "/cache is refused in a use case (roles)",
		"5:2: " + module + "/problem is refused in a use case (roles)",
		"6:2: net/http/httputil is refused in a use case (roles)", "7:2: net/url is refused in a use case (roles)",
		"8:2: os is refused in a use case (roles)", "9:2: os/exec is refused in a use case (roles)",
	},
	"internal/orders/application/pay.go": {
		importing("application", "", store, "shop/internal/orders/domain", "shop/internal/orders/infrastructure",
			"shop/internal/billing/application", "shop/internal/billing/http", "shop/internal/orders/shared"),
		"4:2: github.com/orbelhq/go-framework/v2/store is refused in a use case (roles)",
		"6:2: shop/internal/orders/infrastructure is refused here: this layer uses domain only (roles)",
		"8:2: shop/internal/billing/http is refused here: call the service or a use case of that domain (roles)",
		"9:2: shop/internal/orders/shared is refused here: this layer uses domain only (roles)",
	},
	"internal/teams/clients/slack.go": {
		importing("clients", "", "net/http", "shop/internal/teams"),
	},
	"internal/orders/infrastructure/orders.go": {
		importing("infrastructure", "", store, "shop/internal/orders/http", module+"/cache", module+"/problem", "net/http"),
		"5:2: shop/internal/orders/http is refused here: this layer uses domain and application only (roles)",
		"7:2: " + module + "/problem is refused in the infrastructure (roles)",
	},
	"internal/orders/http/handler.go": {
		importing("http", "", "database/sql", "shop/internal/orders"),
		"4:2: database/sql is refused in the layer http (roles)",
		"5:2: shop/internal/orders is refused here: this layer uses domain and application only (roles)",
	},
}

func TestEachLayerOfADomainKeepsItsRole(t *testing.T) {
	expectRoles(t, layeredFiles)
}

func TestTheStartOfTheAPIListsTheRoutesOnly(t *testing.T) {
	expectRoles(t, map[string][]string{"bootstrap/routes.go": {
		importing("bootstrap", "var all = []any{users.Routes, orders.Module, users.NewService}", store,
			"shop/internal/orders", "shop/internal/orders/http", "shop/internal/users"),
		"4:2: github.com/orbelhq/go-framework/v2/store is refused in the start of the API (roles)",
		"6:2: shop/internal/orders/http is refused in the start of the API: list the module of the domain (roles)",
		"10:46: users.NewService is refused in the start of the API: list the routes or the module (roles)",
	}})
}

func TestALaterVersionOfTheAPIFollowsTheSameRoles(t *testing.T) {
	expectRoles(t, map[string][]string{
		"bootstrap/routes.go": {
			importing("bootstrap", "var all = []any{users.RoutesV2, users.RoutesV10, users.ModuleV2}", "shop/internal/users"),
		},
		"bootstrap/app.go": {
			importing("bootstrap", "var all = []any{users.RoutesV0, users.RoutesV2Beta}", "shop/internal/users"),
			"7:17: users.RoutesV0 is refused in the start of the API: list the routes or the module (roles)",
			"7:33: users.RoutesV2Beta is refused in the start of the API: list the routes or the module (roles)",
		},
		"internal/orders/payments.go": {
			importing("orders", "var used = users.ResponseV2", "shop/internal/users"),
			"7:12: users.ResponseV2 is the entry of another domain: call its service instead (roles)",
		},
	})
}

func TestAMiddlewareOfTheProjectUsesNoStorageAndNoDomain(t *testing.T) {
	expectRoles(t, map[string][]string{"bootstrap/middleware/audit.go": {
		importing("middleware", "var all = users.NewHandler", "database/sql", "net/http", "shop/internal/users"),
		"4:2: database/sql is refused in the start of the API (roles)",
		"9:11: users.NewHandler is refused in the start of the API: list the routes or the module (roles)",
	}})
}

func TestASeedCallsTheServiceOfADomain(t *testing.T) {
	expectRoles(t, map[string][]string{"database/seeds/users.go": {
		importing("seeds", "var used = []any{users.NewService, users.NewHandler}", "shop/internal/orders/infrastructure",
			"shop/internal/users"),
		"4:2: shop/internal/orders/infrastructure is refused here: call the service or a use case of that domain (roles)",
		"8:36: users.NewHandler is the entry of another domain: call its service instead (roles)",
	}})
}

// remembering is a service that keeps what a request gave it.
const remembering = `package teams

func (s *Service) Find(id int) int {
	s.last = id
	s.seen[id] = true
	(*s).last++
	*s.count = 1
	list().last = id
	found := s.last

	return found
}

func (*Service) Count() int { return 0 }
`

func TestWhatTheRequestsShareNeverChanges(t *testing.T) {
	expectRoles(t, map[string][]string{"internal/teams/service.go": {
		remembering,
		"4:2: s.last is shared by the requests: never change it (roles)",
		"5:2: s.seen[id] is shared by the requests: never change it (roles)",
		"6:2: (*s).last is shared by the requests: never change it (roles)",
		"7:2: *s.count is shared by the requests: never change it (roles)",
	}, "internal/teams/client.go": {strings.Replace(remembering, "Service", "Client", 2)}})
}

func TestAnImportHidesNoDomainAndNoLibraryOfADatabase(t *testing.T) {
	expectRoles(t, map[string][]string{
		"internal/users/handler.go": {
			"package users\n\nimport (\n\t. \"shop/internal/orders\"\n\t\"gorm.io/gorm\"\n\t_ \"modernc.org/sqlite\"\n)\n",
			"4:2: shop/internal/orders is refused under the name .: its names must say their domain (roles)",
			"5:2: gorm.io/gorm is refused in the handler (roles)",
		},
		"internal/users/module.go": {
			importing("users", "", "github.com/jackc/pgx/v5"), "4:2: github.com/jackc/pgx/v5 is refused in the module (roles)",
		},
		"internal/users/jobs.go": {
			importing("users", "var all = Response{}", "net/http"), "4:2: net/http is refused in the jobs (roles)",
			"7:11: Response is refused in the jobs (roles)",
		},
	})
}
