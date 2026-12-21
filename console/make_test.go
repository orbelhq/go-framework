package console_test

import (
	"os"
	"strings"
	"testing"
)

func TestMakeResourceWritesADomain(t *testing.T) {
	t.Chdir(t.TempDir())

	if err := os.WriteFile("go.mod", []byte("module shop\n\ngo 1.26.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	project(t)

	out, code := run(t, []string{"make", "resource", "OrderItem", "name:string", "price:float", "user_id:int"}, nil)

	if code != 0 || !strings.Contains(out, "Added orderItemRoutes(r, app) to V1") {
		t.Fatalf("make:resource = %d %s", code, out)
	}

	files := map[string]string{
		"internal/orderitems/order_item.go":      "\tUserID int     `json:\"user_id\"`",
		"internal/orderitems/params.go":          "Price  float64 `json:\"price\" validate:\"required\"`",
		"internal/orderitems/response.go":        "return Response(orderItem)",
		"internal/orderitems/handler.go":         "orderitems *data.Store[OrderItem]",
		"internal/orderitems/orderitems_test.go": `"shop/routes"`,
		"routes/order_items.go":                  `Summary("Show an order item")`,
		"routes/v1.go":                           "\tuserRoutes(r, app)\n\torderItemRoutes(r, app)\n}",
	}

	root, _ := os.OpenRoot(".")

	for file, want := range files {
		if content, err := root.ReadFile(file); err != nil || !strings.Contains(string(content), want) {
			t.Errorf("%s has no %s:\n%s", file, want, content)
		}
	}

	if out, _ := run(t, []string{"make", "resource", "-json", "Tag", "name:string"}, nil); !strings.Contains(out, `"routes":"tagRoutes(r, app)"`) {
		t.Errorf("make:resource --json = %s", out)
	}

	if _, code := run(t, []string{"make", "resource", "OrderItem", "name:string"}, nil); code != 1 {
		t.Errorf("a second make:resource = %d", code)
	}
}

func TestMakeResourceNeedsAModelAndFields(t *testing.T) {
	t.Chdir(t.TempDir())

	for _, args := range [][]string{
		{"make", "resource"}, {"make", "resource", "order", "name:string"}, {"make", "resource", "Order"},
		{"make", "resource", "Order", "name:text"}, {"make", "resource", "Order", "id:int"},
	} {
		if out, code := run(t, args, nil); code != 2 || !strings.Contains(out, "Usage: orbel make resource") {
			t.Errorf("%v = %d %s", args, code, out)
		}
	}

	// A wrong field says only what is wrong: the model name is right.
	if out, _ := run(t, []string{"make", "resource", "Product", "price:integer"}, nil); strings.Contains(out, "PascalCase") ||
		!strings.Contains(out, `"price:integer" is not a field`) {
		t.Errorf("a wrong field = %s", out)
	}

	out, code := run(t, []string{"make", "resource", "-json", "Type", "name:string"}, nil)

	if code != 1 || !strings.Contains(out, "open routes/types.go") {
		t.Errorf("without routes/ = %d %s", code, out)
	}

	if content, _ := os.ReadFile("internal/types/handler.go"); !strings.Contains(string(content), "item, err := h.types.Get(r.Context()") {
		t.Errorf("a keyword is not a variable:\n%s", content)
	}
}

func TestAModelStartingWithUTakesA(t *testing.T) {
	t.Chdir(t.TempDir())
	project(t)

	if out, code := run(t, []string{"make", "resource", "User", "name:string"}, nil); code != 0 {
		t.Fatalf("make:resource = %d %s", code, out)
	}

	root, _ := os.OpenRoot(".")
	routes, _ := root.ReadFile("routes/users.go")

	if !strings.Contains(string(routes), `Summary("Show a user")`) {
		t.Errorf("routes/users.go:\n%s", routes)
	}
}
