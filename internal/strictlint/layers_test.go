package strictlint_test

import (
	"strings"
	"testing"
)

const store = "github.com/orbelhq/go-framework/v2/store"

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
	"internal/orders/application/pay.go": {
		importing("application", "", store, "shop/internal/orders/domain", "shop/internal/orders/infrastructure",
			"shop/internal/billing/application", "shop/internal/billing/http"),
		"4:2: github.com/orbelhq/go-framework/v2/store is refused in a use case (roles)",
		"6:2: shop/internal/orders/infrastructure is refused here: this layer uses domain only (roles)",
		"8:2: shop/internal/billing/http is refused here: call the service or a use case of that domain (roles)",
	},
	"internal/orders/infrastructure/orders.go": {
		importing("infrastructure", "", store, "shop/internal/orders/http"),
		"5:2: shop/internal/orders/http is refused here: this layer uses domain and application only (roles)",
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
