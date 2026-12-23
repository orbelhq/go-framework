package store_test

import (
	"database/sql"
	"encoding/json"
	"errors"
	"math/big"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/orbelhq/go-framework/v3/nullable"
	"github.com/orbelhq/go-framework/v3/store"
)

// Color writes itself as a text, unless it is black.
type Color struct{ name string }

var errBlack = errors.New("black is not a color")

func (c Color) MarshalText() ([]byte, error) {
	if c.name == "black" {
		return nil, errBlack
	}

	return []byte("#" + c.name), nil
}

func (c *Color) UnmarshalText(text []byte) error {
	name, ok := strings.CutPrefix(string(text), "#")
	c.name = name

	if !ok {
		return errBlack
	}

	return nil
}

// Size is a pair that a table keeps as JSON.
type Size struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Labels are the fields that other models share.
type Labels struct {
	Words map[string]int `json:"words"`
}

// Product has a field of each kind that a column may hold.
type Product struct {
	Labels

	ID     int             `json:"id"`
	Online bool            `json:"online"`
	Price  float64         `json:"price"`
	Serial uint64          `json:"serial"`
	Stock  *int            `json:"stock"`
	Photo  []byte          `json:"photo"`
	Color  Color           `json:"color"`
	Other  *Color          `json:"other"`
	Size   Size            `json:"size"`
	Raw    json.RawMessage `json:"raw"`
	Weight *big.Int        `json:"weight"`
	SoldAt time.Time       `json:"sold_at"`
	EndsAt *time.Time      `json:"ends_at"`

	Seller sql.NullString `json:"seller"`

	secret string
}

const createProducts = `CREATE TABLE products (id INTEGER PRIMARY KEY, online BOOLEAN NOT NULL DEFAULT 0,
	price REAL DEFAULT 0, serial TEXT NOT NULL DEFAULT 0, stock INTEGER, photo BLOB, color TEXT, other TEXT, size TEXT,
	raw TEXT, weight TEXT, sold_at DATETIME DEFAULT CURRENT_TIMESTAMP, ends_at DATETIME, words TEXT, seller TEXT);`

func TestEveryKindOfFieldIsReadAsItWasWritten(t *testing.T) {
	table := store.NewTable[Product](migrated(t, createProducts))
	sold := time.Date(2026, 3, 14, 15, 9, 26, 535000000, time.FixedZone("CET", 3600))
	full := Product{
		Labels: Labels{Words: map[string]int{"a": 1}}, Online: true, Price: 12.5, Serial: 1<<64 - 1, Stock: new(3),
		Photo: []byte{0, 255}, Color: Color{"red"}, Other: &Color{"blue"}, Size: Size{2, 3},
		Raw: json.RawMessage(`[1]`), Weight: big.NewInt(1 << 60), SoldAt: sold, EndsAt: &sold, secret: "",
		Seller: sql.NullString{String: "Ada", Valid: true},
	}
	stored, err := table.Create(t.Context(), full)

	if err != nil || !stored.SoldAt.Equal(sold) || !stored.EndsAt.Equal(sold) {
		t.Fatalf("Create = %+v, %v, want the dates of the product", stored, err)
	}

	full.ID, full.SoldAt, full.EndsAt = 1, stored.SoldAt, stored.EndsAt
	if !reflect.DeepEqual(stored, full) {
		t.Errorf("Create = %+v, want %+v", stored, full)
	}
}

func TestAnEmptyFieldIsStoredAsNull(t *testing.T) {
	storage := migrated(t, createProducts)
	table := store.NewTable[Product](storage)

	if _, err := table.Create(t.Context(), Product{}); err != nil {
		t.Fatal(err)
	}

	var empty int

	err := storage.Connection(t.Context()).QueryRowContext(t.Context(), "SELECT COUNT(*) FROM products "+
		"WHERE stock IS NULL AND "+
		"photo IS NULL AND other IS NULL AND raw IS NULL AND weight IS NULL AND ends_at IS NULL AND words IS NULL").
		Scan(&empty)

	expect(t, "1 <nil>", empty, err)
}

func TestANullableFieldIsSetClearedOrLeft(t *testing.T) {
	table := store.NewTable[Product](migrated(t, createProducts))

	type changes struct {
		Stock nullable.Value[int] `json:"stock,omitzero"`
	}

	_, createErr := table.Create(t.Context(), changes{nullable.Value[int]{Value: new(3), Set: true}})
	left, leftErr := table.Update(t.Context(), 1, changes{})
	cleared, clearErr := table.Update(t.Context(), 1, changes{nullable.Value[int]{Set: true}})

	expect(t, "<nil> 3 <nil> <nil> <nil>", createErr, *left.Stock, leftErr, cleared.Stock, clearErr)
}

func TestAnEmptyValueTaggedOmitemptyIsLeftOut(t *testing.T) {
	table := store.NewTable[Product](migrated(t, createProducts))
	created, err := table.Create(t.Context(), struct {
		Price  float64 `json:"price,omitempty"`
		Online bool    `json:"online,omitempty"`
	}{Online: true})

	expect(t, "0 true <nil>", created.Price, created.Online, err)
}

func TestAModelWhoseRowCannotBeWrittenBackIsNotChanged(t *testing.T) {
	storage := migrated(t, createProducts+"INSERT INTO products (color) VALUES ('#black');")
	_, err := store.NewTable[Product](storage).Change(t.Context(), 1, func(*Product) error { return nil })

	expect(t, "store: the field color: black is not a color", err)
}

func TestAJSONReadAsBytesFillsItsField(t *testing.T) {
	storage := migrated(t, createProducts+`INSERT INTO products (size, stock) VALUES (CAST('{"width":2}' AS BLOB), 1);`)
	found, err := store.NewTable[Product](storage).Find(t.Context(), 1)

	expect(t, "{2 0} <nil>", found.Size, err)
}

func TestAValueThatCannotBeWrittenIsAnError(t *testing.T) {
	table := store.NewTable[Product](migrated(t, createProducts))
	_, createErr := table.Create(t.Context(), Product{Color: Color{"black"}})
	_, _ = table.Create(t.Context(), Product{})
	paint := func(product *Product) error {
		product.Color.name = "black"

		return nil
	}
	_, ruleErr := table.Change(t.Context(), 1, paint)

	expect(t, "store: the field color: black is not a color store: the field color: black is not a color", createErr,
		ruleErr)
}

func TestARowThatDoesNotFitItsModelIsAnError(t *testing.T) {
	storage := migrated(t, createProducts+"INSERT INTO products (price) VALUES (NULL); "+
		"INSERT INTO products (color) VALUES ('red');")
	table := store.NewTable[Product](storage)
	_, nullErr := table.Find(t.Context(), 1)
	_, textErr := table.Find(t.Context(), 2)

	for _, err := range []error{nullErr, textErr} {
		if err == nil || !strings.HasPrefix(err.Error(), "store: a row of products does not fit Product: ") {
			t.Errorf("Find = %v, want the model that the row does not fit", err)
		}
	}
}

// withoutID, withoutTag and inMixedCaps are structs that are not models.
type (
	withoutID struct {
		Name string `json:"name"`
	}
	withoutTag struct {
		ID   int `json:"id"`
		Name string
	}
	inMixedCaps struct {
		ID        int    `json:"id"`
		FirstName string `json:"firstName"`
	}
)

func TestAModelIsCheckedAtTheStart(t *testing.T) {
	storage := migrated(t, "")

	expect(t, "store: store_test.withoutID needs its id: ID int `json:\"id\"`",
		panicOf(func() { store.NewTable[withoutID](storage) }))
	expect(t, "store: store_test.withoutTag.Name needs a json tag, such as `json:\"name\"`, or `json:\"-\"`",
		panicOf(func() { store.NewTable[withoutTag](storage) }))
	expect(t, `store: "firstName" of store_test.inMixedCaps is not in snake_case`,
		panicOf(func() { store.NewTable[inMixedCaps](storage) }))
}

// panicOf is the value that the function panics with.
func panicOf(run func()) (recovered any) {
	defer func() { recovered = recover() }()

	run()

	return nil
}

func TestTheValuesOfAWriteNeedTags(t *testing.T) {
	table, _ := users(t)
	_, err := table.Create(t.Context(), struct{ Name string }{"Ada"})

	expect(t, "store: struct { Name string }.Name needs a json tag, such as `json:\"name\"`, or `json:\"-\"`", err)
}
