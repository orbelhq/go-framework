package store_test

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/orbelhq/go-framework/database"
	"github.com/orbelhq/go-framework/nullable"
	"github.com/orbelhq/go-framework/store"
)

type Event struct {
	ID      int               `json:"id"`
	Title   string            `json:"title"`
	Online  bool              `json:"online"`
	Tags    []string          `json:"tags"`
	Labels  map[string]string `json:"labels"`
	Seat    *string           `json:"seat"`
	Visible *bool             `json:"visible"`
	Rank    int
}

type newEvent struct {
	Title   string            `json:"title"`
	Online  bool              `json:"online"`
	Tags    []string          `json:"tags"`
	Labels  map[string]string `json:"labels"`
	Seat    *string           `json:"seat"`
	Visible *bool             `json:"visible"`
}

type changeEvent struct {
	Seat nullable.Value[string] `json:"seat,omitzero"`
}

// events opens a new SQLite database holding the table events, with a UNIQUE title.
func events(t *testing.T, dialect store.Dialect) *store.Table[Event] {
	t.Helper()

	db := openSQLite(t, "app.db")
	execute(t, db, "CREATE TABLE events (id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT UNIQUE, online BOOLEAN, "+
		"tags TEXT, labels TEXT, seat TEXT, visible BOOLEAN, Rank INTEGER)")

	return store.NewTable[Event](store.NewSQLStorage(db, dialect))
}

// onlineFilter filters the events online.
type onlineFilter struct {
	Online bool `json:"online"`
}

func TestASQLTableKeepsListsObjectsAndBooleans(t *testing.T) {
	events := events(t, database.SQLite)
	seat, yes := "A1", true

	created, err := events.Create(t.Context(),
		newEvent{"Jazz", true, []string{"live", "night"}, map[string]string{"city": "Dakar"}, &seat, &yes})
	event := Event{1, "Jazz", true, []string{"live", "night"}, map[string]string{"city": "Dakar"}, &seat, &yes, 0}
	page, pageErr := events.Paginate(t.Context(), first, onlineFilter{true})

	got, want := []any{created, err, page.Total, page.Entries, pageErr}, []any{event, nil, 1, []Event{event}, nil}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("created, error, online total, online events, error = %+v, want %+v", got, want)
	}
}

func TestANullableFieldIsClearedKeptOrSet(t *testing.T) {
	events, seat := events(t, database.SQLite), "A1"
	create(t, events, newEvent{Title: "Jazz", Seat: &seat})

	want := map[string]*string{`{}`: &seat, `{"seat": null}`: nil, `{"seat": "B2"}`: new("B2")}
	got := map[string]*string{}

	for body := range want {
		got[body] = updateSeat(t, events, body)
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("seat after each change = %v, want %v", got, want)
	}
}

// updateSeat applies the change of the JSON body to event 1 and returns its seat, then sets the seat back to A1.
func updateSeat(t *testing.T, events *store.Table[Event], body string) *string {
	t.Helper()

	event, err := events.Update(t.Context(), 1, changeOf(t, body))
	if err != nil {
		t.Error(err)
	}

	resetSeat(t, events)

	return event.Seat
}

// changeOf is the change of the JSON body.
func changeOf(t *testing.T, body string) changeEvent {
	t.Helper()

	var change changeEvent

	if err := json.Unmarshal([]byte(body), &change); err != nil {
		t.Fatal(err)
	}

	return change
}

// resetSeat sets the seat of event 1 back to A1.
func resetSeat(t *testing.T, events *store.Table[Event]) {
	t.Helper()

	seat := "A1"

	if err := errOf(events.Update(t.Context(), 1, newEvent{Title: "Jazz", Seat: &seat})); err != nil {
		t.Fatal(err)
	}
}

func TestAWriteThatAConstraintRefusesIsAConflict(t *testing.T) {
	events := events(t, database.SQLite)
	create(t, events, newEvent{Title: "Jazz"}, newEvent{Title: "Blues"})

	errs := []error{
		errOf(events.Create(t.Context(), newEvent{Title: "Jazz"})),
		errOf(events.Update(t.Context(), 2, newEvent{Title: "Jazz"})),
	}
	if wrong := slices.DeleteFunc(errs, isConflict); len(wrong) > 0 {
		t.Errorf("Create of a taken title, Update to a taken title = %v, want ErrConflict", wrong)
	}
}

func TestADeleteThatAForeignKeyRefusesIsAConflict(t *testing.T) {
	db := openSQLite(t, "app.db?_pragma=foreign_keys(1)")
	execute(t, db, "CREATE TABLE authors (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)")
	execute(t, db, "CREATE TABLE books (id INTEGER PRIMARY KEY AUTOINCREMENT, author_id INTEGER REFERENCES authors(id))")
	execute(t, db, "INSERT INTO authors (name) VALUES ('Ada')")
	execute(t, db, "INSERT INTO books (author_id) VALUES (1)")

	authors := store.NewSQLStorage(db, database.SQLite).Table("authors")
	if _, err := authors.Delete(t.Context(), 1); !isConflict(err) {
		t.Errorf("Delete of an author of a book = %v, want ErrConflict", err)
	}
}

// isConflict tells whether the error is store.ErrConflict.
func isConflict(err error) bool {
	return errors.Is(err, store.ErrConflict)
}

func TestOnPostgreSQLAnIDTooLargeForItsColumnFindsNothing(t *testing.T) {
	// SQLite stands in for PostgreSQL: it reads CAST(? AS BIGINT) and RETURNING id too.
	events := events(t, database.Postgres)
	create(t, events, newEvent{Title: "Jazz"})

	got := []any{isNotFound(errOf(events.Find(t.Context(), math.MaxInt))), events.Delete(t.Context(), 1)}
	if !reflect.DeepEqual(got, []any{true, nil}) {
		t.Errorf("Find of a huge id not found, Delete = %v, want true, nil", got)
	}
}
