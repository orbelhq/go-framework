package store_test

import (
	"encoding/json"
	"math"
	"math/big"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"

	"github.com/orbelhq/go-framework/database"
	"github.com/orbelhq/go-framework/store"
)

// Total is a model of every kind of number that a DECIMAL, a NUMERIC or a TEXT column gives as text.
type Total struct {
	ID     int      `json:"id"`
	Amount float64  `json:"amount"`
	Count  int      `json:"count"`
	Small  float32  `json:"small"`
	Large  int64    `json:"large"`
	Size   uint     `json:"size"`
	Tip    *float64 `json:"tip"`
}

// totals is the SQL table of the totals, with a row of each text.
func totals(t *testing.T, rows string) *store.Table[Total] {
	t.Helper()

	db := openSQLite(t, "app.db")
	execute(t, db, "CREATE TABLE totals (id INTEGER PRIMARY KEY AUTOINCREMENT, amount TEXT, count TEXT, "+
		"small TEXT, large TEXT, size TEXT, tip TEXT)")
	execute(t, db, "INSERT INTO totals (amount, count, small, large, size, tip) VALUES "+rows)

	return store.NewTable[Total](store.NewSQLStorage(db, database.SQLite))
}

func TestANumberColumnGivenAsTextFillsANumberField(t *testing.T) {
	table := totals(t, "('12.50', '3', '0.5', '9007199254740993', '7', '1.25'), ('12.50', '3', '0.5', '1', '7', NULL)")
	first, firstErr := table.Find(t.Context(), 1)
	second, secondErr := table.Find(t.Context(), 2)
	tip := 1.25

	got := []any{first, firstErr, second, secondErr}
	if want := []any{Total{1, 12.5, 3, 0.5, 1<<53 + 1, 7, &tip}, nil, Total{2, 12.5, 3, 0.5, 1, 7, nil}, nil}; !reflect.
		DeepEqual(got, want) {
		t.Errorf("Find of the numbers as text = %v, want %v", got, want)
	}
}

func TestATextThatIsNotANumberDoesNotFillANumberField(t *testing.T) {
	table := totals(t, "('twelve', '3', '0', '0', '0', NULL), ('null', '3', '0', '0', '0', NULL), "+
		"('NaN', '3', '0', '0', '0', NULL), ('1', '3.00', '0', '0', '0', NULL)")

	got := []bool{findFails(t, table, 1), findFails(t, table, 2), findFails(t, table, 3), findFails(t, table, 4)}
	if !reflect.DeepEqual(got, []bool{true, true, true, true}) {
		t.Errorf("Find of twelve, null, NaN and of 3.00 into an int failed = %v, want each", got)
	}
}

// findFails tells whether Find of the id fails.
func findFails(t *testing.T, table *store.Table[Total], id int) bool {
	t.Helper()

	_, err := table.Find(t.Context(), id)

	return err != nil
}

// Price is a model whose fields read the text of their value themselves.
type Price struct {
	ID     int             `json:"id"`
	Amount float64         `json:"amount,omitempty,string"`
	Cents  Cents           `json:"cents"`
	Tenths *Cents          `json:"tenths"`
	Grade  Grade           `json:"grade"`
	Extra  json.RawMessage `json:"extra"`
	Range  Span            `json:"range"`
}

// Cents reads a quoted amount, such as "12.50", as a count of cents.
type Cents int

func (c *Cents) UnmarshalJSON(quoted []byte) error {
	var text string
	if err := json.Unmarshal(quoted, &text); err != nil {
		return err
	}

	amount, err := strconv.ParseFloat(text, 64)
	*c = Cents(math.Round(amount * 100))

	return err
}

// Grade reads its text, such as "4", as its own number.
type Grade int

func (g *Grade) UnmarshalText(text []byte) error {
	number, err := strconv.Atoi(string(text))
	*g = Grade(number * 10)

	return err
}

// Span reads its JSON itself, such as {"from": 1, "to": 3}, as the count of its values.
type Span struct {
	Count int
}

func (s *Span) UnmarshalJSON(object []byte) error {
	var ends struct{ From, To int }
	err := json.Unmarshal(object, &ends)
	s.Count = ends.To - ends.From + 1

	return err
}

func TestAFieldThatReadsItsTextGetsTheTextOfTheColumn(t *testing.T) {
	db := openSQLite(t, "app.db")
	execute(t, db, "CREATE TABLE prices (id INTEGER PRIMARY KEY AUTOINCREMENT, amount TEXT, cents TEXT, "+
		"tenths TEXT, grade TEXT, extra TEXT, range TEXT)")
	execute(t, db, `INSERT INTO prices (amount, cents, tenths, grade, extra, range) VALUES `+
		`('12.50', '12.50', '0.10', '4', '{"a":1}', '{"from": 1, "to": 3}')`)

	found, err := store.NewTable[Price](store.NewSQLStorage(db, database.SQLite)).Find(t.Context(), 1)
	ten := Cents(10)

	want := Price{1, 12.5, 1250, &ten, 40, json.RawMessage(`{"a":1}`), Span{3}}
	if got := []any{found, err}; !reflect.DeepEqual(got, []any{want, nil}) {
		t.Errorf("Find of fields that read their text = %v, want %v", got, want)
	}
}

func TestAJSONTableReadsTheTextOfANumberIntoANumberField(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "totals.json"), `{"1": {"id": 1, "amount": "12.50", "count": 3}}`)

	found, err := store.NewTable[Total](store.NewStorage(dir)).Find(t.Context(), 1)
	if err != nil || found.Amount != 12.5 {
		t.Errorf("Find of a JSON row with \"12.50\" = %v %v, want 12.5", found, err)
	}
}

// Width is a model of each width of integer, that a NUMERIC column gives as text.
type Width struct {
	ID  int    `json:"id"`
	I8  int8   `json:"i8"`
	I16 int16  `json:"i16"`
	I32 int32  `json:"i32"`
	U8  uint8  `json:"u8"`
	U16 uint16 `json:"u16"`
	U32 uint32 `json:"u32"`
	U64 uint64 `json:"u64"`
}

func TestEachWidthOfIntegerReadsTheTextOfItsNumber(t *testing.T) {
	db := openSQLite(t, "app.db")
	execute(t, db, "CREATE TABLE widths (id INTEGER PRIMARY KEY AUTOINCREMENT, i8 TEXT, i16 TEXT, i32 TEXT, "+
		"u8 TEXT, u16 TEXT, u32 TEXT, u64 TEXT)")
	execute(t, db, "INSERT INTO widths (i8, i16, i32, u8, u16, u32, u64) VALUES ('1', '2', '3', '4', '5', '6', '7')")

	found, err := store.NewTable[Width](store.NewSQLStorage(db, database.SQLite)).Find(t.Context(), 1)
	if want := (Width{1, 1, 2, 3, 4, 5, 6, 7}); err != nil || found != want {
		t.Errorf("Find of each width = %v %v, want %v", found, err, want)
	}
}

// Measure is a model of an exact number, read from its text by UnmarshalText only.
type Measure struct {
	ID    int        `json:"id"`
	Exact *big.Float `json:"exact"`
}

func TestATypeThatReadsItsTextOnlyGetsTheTextOfTheColumn(t *testing.T) {
	db := openSQLite(t, "app.db")
	execute(t, db, "CREATE TABLE measures (id INTEGER PRIMARY KEY AUTOINCREMENT, exact TEXT)")
	execute(t, db, "INSERT INTO measures (exact) VALUES ('1.5')")

	found, err := store.NewTable[Measure](store.NewSQLStorage(db, database.SQLite)).Find(t.Context(), 1)
	if err != nil || found.Exact.Cmp(big.NewFloat(1.5)) != 0 {
		t.Errorf("Find of a *big.Float = %v %v, want 1.5", found, err)
	}
}
