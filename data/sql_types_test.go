package data_test

import (
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/orbelhq/go-framework/data"
	"github.com/orbelhq/go-framework/database"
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
	Seat data.Nullable[string] `json:"seat,omitzero"`
}

// events opens a new SQLite database holding the table events, with a UNIQUE title.
func events(t *testing.T, dialect data.Dialect) *data.Store[Event] {
	t.Helper()

	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = db.Close() })

	create := "CREATE TABLE events (id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT UNIQUE, online BOOLEAN, " +
		"tags TEXT, labels TEXT, seat TEXT, visible BOOLEAN, Rank INTEGER)"

	if _, err := db.ExecContext(t.Context(), create); err != nil {
		t.Fatal(err)
	}

	return data.NewStore[Event](data.NewSQLStorage(db, dialect))
}

func TestASQLTableKeepsListsObjectsAndBooleans(t *testing.T) {
	store := events(t, database.SQLite)
	seat, yes := "A1", true
	values := newEvent{"Jazz", true, []string{"live", "night"}, map[string]string{"city": "Dakar"}, &seat, &yes}

	created, err := store.Create(t.Context(), values)
	want := Event{1, "Jazz", true, []string{"live", "night"}, map[string]string{"city": "Dakar"}, &seat, &yes, 0}

	if err != nil || !reflect.DeepEqual(created, want) {
		t.Errorf("Create = %+v, %v, want %+v", created, err, want)
	}

	page, err := store.Paginate(t.Context(), first, struct {
		Online bool `json:"online"`
	}{true})

	if err != nil || page.Total != 1 || !reflect.DeepEqual(page.Items[0], want) {
		t.Errorf("Paginate(online) = %+v, %v", page, err)
	}
}

func TestANullableFieldIsClearedKeptOrSet(t *testing.T) {
	store := events(t, database.SQLite)
	seat := "A1"

	if _, err := store.Create(t.Context(), newEvent{Title: "Jazz", Seat: &seat}); err != nil {
		t.Fatal(err)
	}

	for body, want := range map[string]*string{`{}`: &seat, `{"seat": null}`: nil, `{"seat": "B2"}`: new("B2")} {
		var change changeEvent

		if err := json.Unmarshal([]byte(body), &change); err != nil {
			t.Fatal(err)
		}

		event, err := store.Update(t.Context(), 1, change)
		if err != nil || !reflect.DeepEqual(event.Seat, want) {
			t.Errorf("Update(%s) seat = %v, %v, want %v", body, event.Seat, err, want)
		}

		if _, err := store.Update(t.Context(), 1, newEvent{Title: "Jazz", Seat: &seat}); err != nil {
			t.Fatal(err)
		}
	}

	if got := (data.Nullable[string]{}).ValueType(); got != reflect.TypeFor[string]() {
		t.Errorf("ValueType = %v, want string", got)
	}
}

func TestAWriteThatAConstraintRefusesIsAConflict(t *testing.T) {
	store := events(t, database.SQLite)

	for _, title := range []string{"Jazz", "Blues"} {
		if _, err := store.Create(t.Context(), newEvent{Title: title}); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := store.Create(t.Context(), newEvent{Title: "Jazz"}); !errors.Is(err, data.ErrConflict) {
		t.Errorf("Create of a taken title = %v, want ErrConflict", err)
	}

	if _, err := store.Update(t.Context(), 2, newEvent{Title: "Jazz"}); !errors.Is(err, data.ErrConflict) {
		t.Errorf("Update to a taken title = %v, want ErrConflict", err)
	}
}

func TestOnPostgreSQLAnIDTooLargeForItsColumnFindsNothing(t *testing.T) {
	// SQLite stands in for PostgreSQL: it reads CAST(? AS BIGINT) and RETURNING id too.
	store := events(t, database.Postgres)

	if _, err := store.Create(t.Context(), newEvent{Title: "Jazz"}); err != nil {
		t.Fatal(err)
	}

	if _, err := store.Find(t.Context(), math.MaxInt); err == nil || errors.Is(err, data.ErrConflict) {
		t.Errorf("Get of a huge id = %v, want a NotFoundError", err)
	}

	if err := store.Delete(t.Context(), 1); err != nil {
		t.Errorf("Delete = %v", err)
	}
}
