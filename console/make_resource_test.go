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
	if code != 0 || !strings.Contains(out, "Added orderItemRoutes(r, app) to V1") {
		t.Fatalf("make resource = %d %s", code, out)
	}
}

func TestMakeResourceWritesADomain(t *testing.T) {
	resourceProject(t)
	hasText(t, map[string][]string{
		"internal/orderitems/order_item.go":      {"\tUserID int     `json:\"user_id\"`"},
		"internal/orderitems/params.go":          {"Price  float64 `json:\"price\" validate:\"required\"`"},
		"internal/orderitems/response.go":        {"return Response(orderItem)"},
		"internal/orderitems/handler.go":         {"orderitems *store.Table[OrderItem]"},
		"internal/orderitems/orderitems_test.go": {`"shop/routes"`},
		"routes/order_items.go":                  {`Summary("Show an order item")`},
		"routes/v1.go":                           {"\tuserRoutes(r, app)\n\torderItemRoutes(r, app)\n}"},
	})
}

func TestMakeResourceAnswersInJSON(t *testing.T) {
	resourceProject(t)

	out, _ := run(t, []string{"make", "resource", "-json", "Tag", "name:string"}, nil)
	if !strings.Contains(out, `"routes":"tagRoutes(r, app)"`) {
		t.Errorf("make resource -json = %s", out)
	}
}

func TestMakeResourceKeepsADomainAlreadyThere(t *testing.T) {
	resourceProject(t)

	if _, code := run(t, []string{"make", "resource", "OrderItem", "name:string"}, nil); code != 1 {
		t.Errorf("a second make resource = %d", code)
	}
}

func TestMakeResourceNeedsAModelAndFields(t *testing.T) {
	t.Chdir(t.TempDir())
	file(t, "go.mod", "module app\n")

	for _, args := range [][]string{
		{"make", "resource"}, {"make", "resource", "order", "name:string"}, {"make", "resource", "Order"},
		{"make", "resource", "Order", "name:text"}, {"make", "resource", "Order", "id:int"},
	} {
		if out, code := run(t, args, nil); code != 2 || !strings.Contains(out, "Usage: orbel make resource") {
			t.Errorf("%v = %d %s", args, code, out)
		}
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
	file(t, "go.mod", "module app\n")

	out, code := run(t, []string{"make", "resource", "-json", "Type", "name:string"}, nil)
	if code != 1 || !strings.Contains(out, "routes/types.go: no such file") {
		t.Errorf("without routes/ = %d %s", code, out)
	}

	hasText(t, map[string][]string{"internal/types/handler.go": {"record, err := h.types.Find(r.Context()"}})
}

func TestAModelStartingWithUTakesA(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)

	if out, code := run(t, []string{"make", "resource", "User", "name:string"}, nil); code != 0 {
		t.Fatalf("make resource = %d %s", code, out)
	}

	routes := read(t, "routes/users.go")

	if !strings.Contains(routes, `Summary("Show a user")`) {
		t.Errorf("routes/users.go:\n%s", routes)
	}
}

func TestMakeResourceNeedsTheModuleOfTheProject(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)

	for _, goMod := range []string{"", "go 1.26.0\n"} {
		file(t, "go.mod", goMod)

		out, code := run(t, []string{"make", "resource", "Tag", "name:string"}, nil)
		if code != 1 || !strings.Contains(out, "go.mod names no module") {
			t.Errorf("go.mod %q: make resource = %d %s", goMod, code, out)
		}
	}

	if err := os.Remove("go.mod"); err != nil {
		t.Fatal(err)
	}

	if out, code := run(t, []string{"make", "resource", "Tag", "name:string"}, nil); code != 1 ||
		!strings.Contains(out, "go.mod: no such file") {
		t.Errorf("without go.mod: make resource = %d %s", code, out)
	}
}

func TestMakeResourceReadsTheModulePathOfGoMod(t *testing.T) {
	for _, line := range []string{`module "shop"`, "module shop // the API"} {
		t.Run(line, func(t *testing.T) {
			t.Chdir(t.TempDir())
			project(t)
			file(t, "go.mod", line+"\n")

			if out, code := run(t, []string{"make", "resource", "Tag", "name:string"}, nil); code != 0 {
				t.Fatalf("make resource = %d %s", code, out)
			}

			hasText(t, map[string][]string{"internal/tags/tags_test.go": {`"shop/routes"`}})
		})
	}
}
