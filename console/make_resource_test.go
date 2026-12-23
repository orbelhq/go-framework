package console_test

import (
	"os"
	"strings"
	"testing"
)

// resourceProject runs orbel make resource OrderItem in a new project of the module shop.
func resourceProject(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	project(t)
	file(t, "go.mod", "module shop\n\ngo 1.26.0\n")

	out, code := run(t, []string{"make", "resource", "OrderItem", "name:string", "price:float", "user_id:int"}, nil)
	if code != 0 || !strings.Contains(out, "Added orderitems.Routes to version 1 in routes/v1.go") {
		t.Fatalf("make resource = %d %s", code, out)
	}
}

func TestMakeResourceWritesADomain(t *testing.T) {
	resourceProject(t)
	hasText(t, map[string][]string{
		"internal/orderitems/domain/order_item.go":    {"\tUserID int     `json:\"user_id\"`"},
		"internal/orderitems/application/params.go":   {"Price  float64 `json:\"price\" validate:\"required\"`"},
		"internal/orderitems/application/service.go":  {"table *store.Table[domain.OrderItem]"},
		"internal/orderitems/infrastructure/table.go": {"store.NewTable[domain.OrderItem](storage)"},
		"tests/feature/orderitems/orderitems_test.go": {`"shop/routes"`},
		"internal/orderitems/interfaces/response.go": {
			"func NewResponse(orderItem domain.OrderItem) Response {\n\treturn Response(orderItem)",
		},
		"internal/orderitems/orderitems.go": {
			"application.NewService(infrastructure.NewTable(storage))", `"shop/internal/orderitems/domain"`,
			"\tCreateParams = application.CreateParams\n", "UpdateParams = application.UpdateParams\n",
			"func Routes(r *orbel.Router, app *orbel.App) {\n",
		},
		"routes/v1.go": {`import "shop/internal/orderitems"`, "\tuserRoutes(r, app)\n\torderitems.Routes(r, app)\n}"},
		"internal/orderitems/interfaces/routes.go": {
			"func (h *Handler) Routes(r *orbel.Router) {\n", `Summary("Show an order item")`,
		},
	})
}

func TestAChangeNeverEmptiesATextThatACreationRequires(t *testing.T) {
	resourceProject(t)
	hasText(t, map[string][]string{"internal/orderitems/application/params.go": {
		"Name   string  `json:\"name\" validate:\"required\"`",
		"Name   *string  `json:\"name,omitempty\" validate:\"min=1\"`",
	}})
}

func TestMakeResourceAnswersInJSON(t *testing.T) {
	resourceProject(t)

	out, _ := run(t, []string{"make", "resource", "-json", "Tag", "name:string"}, nil)
	if !strings.Contains(out, `"tests/feature/tags/tags_test.go"],"routes":"tags.Routes"`) {
		t.Errorf("make resource -json = %s", out)
	}
}

func TestMakeResourceKeepsADomainAlreadyThere(t *testing.T) {
	resourceProject(t)

	expect(t, []string{"make", "resource", "OrderItem", "name:string"}, nil, 1, "internal/orderitems already exists")
}

func TestMakeResourceNeedsAModelAndFields(t *testing.T) {
	t.Chdir(t.TempDir())
	file(t, "go.mod", "module app\n")

	for _, args := range [][]string{
		{"make", "resource"}, {"make", "resource", "order", "name:string"}, {"make", "resource", "Order"},
		{"make", "resource", "Order", "name:text"}, {"make", "resource", "Order", "id:int"},
	} {
		expect(t, args, nil, 2, "Usage: orbel make resource")
	}
}

func TestMakeResourceNamesOnlyTheWrongField(t *testing.T) {
	t.Chdir(t.TempDir())
	file(t, "go.mod", "module app\n")

	// The model name is right: only the field is wrong.
	out, _ := run(t, []string{"make", "resource", "Product", "price:integer"}, nil)
	if strings.Contains(out, "PascalCase") || !strings.Contains(out, `"price:integer" is not a field`) {
		t.Errorf("a wrong field = %s", out)
	}
}

func TestMakeResourceNamesAVariableAfterAKeyword(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)
	expect(t, []string{"make", "resource", "Type", "name:string"}, nil, 0)
	hasText(t, map[string][]string{"internal/types/interfaces/handler.go": {"record, err := h.service.Find(r.Context()"}})
}

func TestAModelStartingWithUTakesA(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)

	if out, code := run(t, []string{"make", "resource", "User", "name:string"}, nil); code != 0 {
		t.Fatalf("make resource = %d %s", code, out)
	}

	routes := read(t, "internal/users/interfaces/routes.go")

	if !strings.Contains(routes, `Summary("Show a user")`) {
		t.Errorf("internal/users/interfaces/routes.go:\n%s", routes)
	}
}

func TestMakeResourceNeedsTheModuleOfTheProject(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)

	for _, goMod := range []string{"", "go 1.26.0\n"} {
		file(t, "go.mod", goMod)
		expect(t, []string{"make", "resource", "Tag", "name:string"}, nil, 1, "go.mod names no module")
	}

	if err := os.Remove("go.mod"); err != nil {
		t.Fatal(err)
	}

	expect(t, []string{"make", "resource", "Tag", "name:string"}, nil, 1, "go.mod: no such file")
}

func TestMakeResourceReadsTheModulePathOfGoMod(t *testing.T) {
	for _, line := range []string{`module "shop"`, "module shop // the API"} {
		t.Run(line, func(t *testing.T) { readsModule(t, line) })
	}
}

// readsModule makes a resource in a project whose go.mod has the module line, and checks that its test imports the
// routes of the module shop.
func readsModule(t *testing.T, line string) {
	t.Helper()
	t.Chdir(t.TempDir())
	project(t)
	file(t, "go.mod", line+"\n")
	expect(t, []string{"make", "resource", "Tag", "name:string"}, nil, 0)
	hasText(t, map[string][]string{"tests/feature/tags/tags_test.go": {`"shop/routes"`}})
}
