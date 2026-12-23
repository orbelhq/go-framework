package servers_test

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/v3/store"
)

// seated is a filter on the seat, null when it is nil, and on the name when there is one.
type seated struct {
	Seat *string `json:"seat"`
	Name string  `json:"name,omitempty"`
}

// seats are three products: the second one has a seat, the others none.
func seats(t *testing.T) *store.Table[Product] {
	t.Helper()

	products := productTable(t)
	createAll(t, products, newProduct{Name: "a"}, newProduct{Name: "b", Seat: new("B2")}, newProduct{Name: "c"})

	return products
}

// selection is a filter and a sort.
type selection struct {
	filter any
	sort   string
}

// idsOf are the ids of the products that the selection finds.
func idsOf(t *testing.T, products *store.Table[Product], chosen selection) []int {
	t.Helper()

	page, err := products.Paginate(t.Context(), store.PageRequest{Number: 1, Size: 10}, chosen.filter,
		store.SortBy(chosen.sort))
	if err != nil {
		t.Fatal(err)
	}

	ids := make([]int, 0, page.Total)
	for _, product := range page.Entries {
		ids = append(ids, product.ID)
	}

	return ids
}

func TestANilFilterFindsTheRowsWithoutAValue(t *testing.T) {
	products := seats(t)
	got := [][]int{
		idsOf(t, products, selection{seated{}, "id"}),
		idsOf(t, products, selection{seated{Name: "c"}, "id"}),
		idsOf(t, products, selection{seated{Name: "b", Seat: new("B2")}, "id"}),
	}

	if want := [][]int{{1, 3}, {3}, {2}}; !reflect.DeepEqual(got, want) {
		t.Errorf("ids without a seat, without one named c, in B2 named b = %v, want %v", got, want)
	}
}

func TestTheRowsWithoutAValueComeWhereTheirDatabasePutsThem(t *testing.T) {
	products := seats(t)
	got := [][]int{idsOf(t, products, selection{nil, "seat"}), idsOf(t, products, selection{nil, "-seat"})}
	want := [][]int{{1, 3, 2}, {2, 1, 3}}

	if strings.HasPrefix(os.Getenv("DATABASE_URL"), "postgres") {
		want = [][]int{{2, 1, 3}, {1, 3, 2}}
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("ids by seat, by -seat = %v, want %v", got, want)
	}
}
