package store_test

import (
	"errors"
	"io/fs"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/database"
	"github.com/orbelhq/go-framework/store"
)

// Serial is a model with an unsigned integer that an int cannot hold.
type Serial struct {
	ID    int    `json:"id"`
	Value uint64 `json:"value"`
}

// serialFilter filters the serials by value.
type serialFilter struct {
	Value uint64 `json:"value,omitempty"`
}

// beyondInt are 7, then 2^63 + 1, the largest uint64 less one and the largest uint64: a float64 holds none of the
// three last exactly.
var beyondInt = []uint64{7, 1<<63 + 1, math.MaxUint64 - 1, math.MaxUint64}

// serials is the table of the serials of beyondInt, in the storage, created from the largest one down.
func serials(t *testing.T, storage *store.Storage) *store.Table[Serial] {
	t.Helper()

	table := store.NewTable[Serial](storage)

	for _, value := range []uint64{math.MaxUint64, math.MaxUint64 - 1, 1<<63 + 1, 7} {
		createSerial(t, table, value)
	}

	return table
}

// createSerial creates a serial of the value.
func createSerial(t *testing.T, table *store.Table[Serial], value uint64) {
	t.Helper()

	if _, err := table.Create(t.Context(), Serial{Value: value}); err != nil {
		t.Fatal(err)
	}
}

func TestAJSONTableKeepsTheDigitsOfAnIntegerBeyondAnInt(t *testing.T) {
	dir := t.TempDir()
	found, err := serials(t, store.NewStorage(dir)).Find(t.Context(), 1)
	content, readErr := fs.ReadFile(os.DirFS(dir), "serials.json")

	got := []any{found, err, readErr, strings.Contains(string(content), `"value": 18446744073709551615`)}
	if want := []any{Serial{1, math.MaxUint64}, nil, nil, true}; !reflect.DeepEqual(got, want) {
		t.Errorf("Find, error, file holds the digits = %v, want %v", got, want)
	}
}

func TestAJSONTableFiltersSortsAndUpdatesAnIntegerBeyondAnInt(t *testing.T) {
	table := serials(t, store.NewStorage(t.TempDir()))
	match, _, matchErr := table.First(t.Context(), serialFilter{Value: math.MaxUint64 - 1})
	page, pageErr := table.Paginate(t.Context(), first, nil, store.SortBy("value"))
	updated, updateErr := table.Update(t.Context(), 4, Serial{Value: 1<<63 + 2})

	got := []any{match.ID, serialValues(page.Entries), updated.Value, matchErr, pageErr, updateErr}
	if want := []any{2, beyondInt, uint64(1<<63 + 2), nil, nil, nil}; !reflect.DeepEqual(got, want) {
		t.Errorf("First, sorted values, Update = %v, want %v", got, want)
	}
}

// serialValues is the values of the serials, in their order.
func serialValues(serials []Serial) []uint64 {
	values := make([]uint64, 0, len(serials))

	for _, serial := range serials {
		values = append(values, serial.Value)
	}

	return values
}

func TestAJSONTableSortsAnIntegerBeyondAnIntAmongDecimals(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "coins.json"),
		`{"1": {"id": 1, "value": 18446744073709551615}, "2": {"id": 2, "value": 1.5}}`)

	page, err := store.NewTable[Coin](store.NewStorage(dir)).Paginate(t.Context(), first, nil, store.SortBy("value"))
	if want := []Coin{{2, 1.5}, {1, math.MaxUint64}}; err != nil || !reflect.DeepEqual(page.Entries, want) {
		t.Errorf("coins sorted by value = %v %v, want %v", page.Entries, err, want)
	}
}

func TestADecimalOfAWholeValueBeyondAnIntKeepsItsValue(t *testing.T) {
	coins := "CREATE TABLE coins (id INTEGER PRIMARY KEY AUTOINCREMENT, value REAL)"

	for name, storage := range jsonAndSQLite(t, coins) {
		t.Run(name, tableOn{storage}.keepsADecimal)
	}
}

// jsonAndSQLite are a JSON storage and a SQLite one with the table of the statement, by name.
func jsonAndSQLite(t *testing.T, statement string) map[string]*store.Storage {
	t.Helper()

	db := openSQLite(t, "app.db")
	execute(t, db, statement)

	return map[string]*store.Storage{
		"json": store.NewStorage(t.TempDir()), "sqlite": store.NewSQLStorage(db, database.SQLite),
	}
}

// tableOn is a storage that the tables of a test are on.
type tableOn struct {
	storage *store.Storage
}

// keepsADecimal fails the test unless the coins keep a decimal of 2^63.
func (on tableOn) keepsADecimal(t *testing.T) {
	created, err := store.NewTable[Coin](on.storage).Create(t.Context(), Coin{Value: 1 << 63})
	if err != nil || created.Value != 1<<63 {
		t.Errorf("Create of 2^63 as a decimal = %v %v, want it kept", created, err)
	}
}

// Account is a model with a whole number beyond any integer type.
type Account struct {
	ID      int      `json:"id"`
	Balance *big.Int `json:"balance"`
}

func TestABigIntegerKeepsItsDigitsInAJSONTableAndInAText(t *testing.T) {
	accounts := "CREATE TABLE accounts (id INTEGER PRIMARY KEY AUTOINCREMENT, balance TEXT)"

	for name, storage := range jsonAndSQLite(t, accounts) {
		t.Run(name, tableOn{storage}.keepsABigInteger)
	}
}

// keepsABigInteger fails the test unless the accounts keep a balance of 30 digits.
func (on tableOn) keepsABigInteger(t *testing.T) {
	balance, _ := new(big.Int).SetString("123456789012345678901234567890", 10)

	created, err := store.NewTable[Account](on.storage).Create(t.Context(), Account{Balance: balance})
	if err != nil || created.Balance.Cmp(balance) != 0 {
		t.Errorf("Create of a 30-digit balance = %v %v, want its digits", created, err)
	}
}

func TestASQLiteTextColumnKeepsAnIntegerBeyondAnInt(t *testing.T) {
	db := openSQLite(t, "app.db")
	execute(t, db, "CREATE TABLE serials (id INTEGER PRIMARY KEY AUTOINCREMENT, value TEXT)")
	table := serials(t, store.NewSQLStorage(db, database.SQLite))

	found, err := table.Find(t.Context(), 1)
	match, _, matchErr := table.First(t.Context(), serialFilter{Value: math.MaxUint64 - 1})

	got := []any{found, err, match.ID, matchErr}
	if !reflect.DeepEqual(got, []any{Serial{1, math.MaxUint64}, nil, 2, nil}) {
		t.Errorf("Find, First of the largest uint64 less one = %v, want the serials 1 and 2", got)
	}
}

func TestASQLiteIntegerColumnRoundsAnIntegerBeyondAnInt(t *testing.T) {
	db := openSQLite(t, "app.db")
	execute(t, db, "CREATE TABLE serials (id INTEGER PRIMARY KEY AUTOINCREMENT, value INTEGER)")

	// SQLite keeps no integer beyond int64: the column turns the digits into a REAL, read back as another integer.
	created, err := store.NewTable[Serial](store.NewSQLStorage(db, database.SQLite)).Create(t.Context(),
		Serial{Value: 1<<63 + 1})
	if err != nil || created.Value != 9223372036854776000 {
		t.Errorf("Create of 2^63 + 1 in an INTEGER column = %v %v, want it rounded", created, err)
	}
}

func TestAJSONTableKeepsAWholeNumberBelowTheSmallestInt(t *testing.T) {
	debt, _ := new(big.Int).SetString("-9223372036854775809", 10)
	table := store.NewTable[Account](store.NewStorage(t.TempDir()))
	_, createErr := table.Create(t.Context(), Account{Balance: debt})
	found, findErr := table.Find(t.Context(), 1)

	if err := errors.Join(createErr, findErr); err != nil || found.Balance.Cmp(debt) != 0 {
		t.Errorf("Find of a balance below the smallest int = %v %v, want its digits", found, err)
	}
}

func TestAJSONTableOrdersAnIntAgainstTheDigitsOfTheNextNumber(t *testing.T) {
	table := store.NewTable[Serial](store.NewStorage(t.TempDir()))
	createSerial(t, table, 1<<63)
	createSerial(t, table, math.MaxInt64)

	page, pageErr := table.Paginate(t.Context(), first, nil, store.SortBy("value"))
	matches, matchErr := table.Paginate(t.Context(), first, serialFilter{Value: math.MaxInt64})

	got := []any{serialValues(page.Entries), matches.Total, pageErr, matchErr}
	if want := []any{[]uint64{math.MaxInt64, 1 << 63}, 1, nil, nil}; !reflect.DeepEqual(got, want) {
		t.Errorf("sorted values, matches of the largest int = %v, want %v", got, want)
	}
}
