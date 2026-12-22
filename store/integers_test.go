package store_test

import (
	"errors"
	"math"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/orbelhq/go-framework/store"
)

// Stamp is a model with an integer that a float64 cannot hold exactly.
type Stamp struct {
	ID    int `json:"id"`
	Value int `json:"value"`
}

// stampFilter filters the stamps by value.
type stampFilter struct {
	Value int `json:"value,omitempty"`
}

// largeIntegers are 2^53, 2^53 + 1 and the largest int: a float64 holds the first one only.
var largeIntegers = []int{1 << 53, 1<<53 + 1, math.MaxInt64}

// stamps is a JSON table of the large integers, created in a descending order.
func stamps(t *testing.T) *store.Table[Stamp] {
	t.Helper()

	table := store.NewTable[Stamp](store.NewStorage(t.TempDir()))

	for _, value := range []int{math.MaxInt64, 1<<53 + 1, 1 << 53} {
		createStamp(t, table, value)
	}

	return table
}

// createStamp creates a stamp of the value.
func createStamp(t *testing.T, table *store.Table[Stamp], value int) {
	t.Helper()

	if _, err := table.Create(t.Context(), Stamp{Value: value}); err != nil {
		t.Fatal(err)
	}
}

func TestAJSONTableFindsAnIntegerBeyond2Pow53(t *testing.T) {
	found, err := stamps(t).Find(t.Context(), 2)
	if err != nil || found.Value != 1<<53+1 {
		t.Errorf("Find(2) = %v %v, want the value 2^53 + 1", found, err)
	}
}

func TestAJSONTableFiltersAnIntegerBeyond2Pow53(t *testing.T) {
	match, _, err := stamps(t).First(t.Context(), stampFilter{Value: 1<<53 + 1})
	if err != nil || match.ID != 2 {
		t.Errorf("First(value = 2^53 + 1) = %v %v, want the stamp 2", match, err)
	}
}

func TestAJSONTableSortsTheLargeIntegersExactly(t *testing.T) {
	page, err := stamps(t).Paginate(t.Context(), first, nil, store.SortBy("value"))
	if err != nil {
		t.Fatal(err)
	}

	if values := valuesOf(page.Entries); !reflect.DeepEqual(values, largeIntegers) {
		t.Errorf("values sorted = %v, want %v", values, largeIntegers)
	}
}

// valuesOf is the values of the stamps, in their order.
func valuesOf(stamps []Stamp) []int {
	values := make([]int, 0, len(stamps))

	for _, stamp := range stamps {
		values = append(values, stamp.Value)
	}

	return values
}

// Coin is a model with a decimal field.
type Coin struct {
	ID    int     `json:"id"`
	Value float64 `json:"value"`
}

// coinFilter filters the coins by value.
type coinFilter struct {
	Value float64 `json:"value,omitempty"`
}

// coins is a JSON table of a coin of 3, a whole decimal, then one of 2.5.
func coins(t *testing.T) *store.Table[Coin] {
	t.Helper()

	table := store.NewTable[Coin](store.NewStorage(t.TempDir()))
	_, errThree := table.Create(t.Context(), Coin{Value: 3})
	_, errHalf := table.Create(t.Context(), Coin{Value: 2.5})

	if err := errors.Join(errThree, errHalf); err != nil {
		t.Fatal(err)
	}

	return table
}

func TestAJSONTableFiltersAWholeDecimal(t *testing.T) {
	match, _, err := coins(t).First(t.Context(), coinFilter{Value: 3.0})
	if err != nil || match.ID != 1 {
		t.Errorf("First(value = 3.0) = %v %v, want the coin 1, the one of 3", match, err)
	}
}

func TestAJSONTableSortsAWholeDecimalAmongDecimals(t *testing.T) {
	page, err := coins(t).Paginate(t.Context(), first, nil, store.SortBy("value"))
	want := []Coin{{ID: 2, Value: 2.5}, {ID: 1, Value: 3}}

	if err != nil || !reflect.DeepEqual(page.Entries, want) {
		t.Errorf("coins sorted by value = %v %v, want %v", page.Entries, err, want)
	}
}

func TestTheUniqueRuleComparesNumbersExactly(t *testing.T) {
	storage := store.NewStorage(t.TempDir())
	createStamp(t, store.NewTable[Stamp](storage), 1<<53)

	taken, errTaken := storage.Unique(t.Context(), "stamps", "value", float64(1<<53), 0)
	free, errFree := storage.Unique(t.Context(), "stamps", "value", 1<<53+1, 0)

	got := []any{taken, free, errors.Join(errTaken, errFree)}

	if want := []any{false, true, nil}; !reflect.DeepEqual(got, want) {
		t.Errorf("unique 2^53 as a decimal, 2^53 + 1, error = %v, want %v", got, want)
	}
}

func TestAFilterFindsAWholeNumberThatTheFileSpellsAsADecimal(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "stamps.json"), `{"1": {"id": 1, "value": 3.0}, "2": {"id": 2, "value": 1e3}}`)

	match, _, err := store.NewTable[Stamp](store.NewStorage(dir)).First(t.Context(), stampFilter{Value: 1000})
	if err != nil || match.ID != 2 {
		t.Errorf("First(value = 1000) = %v %v, want the stamp 2, written 1e3", match, err)
	}
}

func TestUpdateKeepsAnIntegerBeyond2Pow53(t *testing.T) {
	table := stamps(t)

	updated, err := table.Update(t.Context(), 3, Stamp{Value: 1<<53 + 1})
	if err != nil || updated.Value != 1<<53+1 {
		t.Errorf("Update = %v %v, want the value 2^53 + 1", updated, err)
	}
}

func TestASeederKeepsAnIntegerBeyond2Pow53(t *testing.T) {
	storage := store.NewStorage(t.TempDir())
	err := store.NewSeeder(storage).Table(t.Context(), "stamps", 1, func(*store.Fake, int) any {
		return Stamp{Value: 1<<53 + 1}
	})

	found, findErr := store.NewTable[Stamp](storage).Find(t.Context(), 1)
	if err := errors.Join(err, findErr); err != nil || found.Value != 1<<53+1 {
		t.Errorf("seeded = %v %v, want the value 2^53 + 1", found, err)
	}
}
