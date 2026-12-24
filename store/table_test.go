package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/orbelhq/go-framework/v2/database"
	"github.com/orbelhq/go-framework/v2/domain"
	"github.com/orbelhq/go-framework/v2/store"
)

func TestAModelIsCreatedThenFound(t *testing.T) {
	table, _ := users(t)
	created, createErr := table.Create(t.Context(), named("Ada"))
	found, findErr := table.Find(t.Context(), created.ID)

	expect(t, "{1 Ada Ada@example.com true [] <nil> } <nil>", created, createErr)
	expect(t, "{1 Ada Ada@example.com true [] <nil> } <nil>", found, findErr)
}

func TestAMissingModelIsNotFound(t *testing.T) {
	table, _ := users(t)
	_, findErr := table.Find(t.Context(), 7)
	_, updateErr := table.Update(t.Context(), 7, nil)

	deleteErr := table.Delete(t.Context(), 7)

	expect(t, "Nothing in users has the id 7. true true", findErr, updateErr.Error() == findErr.Error(),
		deleteErr.Error() == findErr.Error())

	if _, ok := errors.AsType[*domain.NotFoundError](findErr); !ok {
		t.Errorf("Find = %T, want a NotFoundError", findErr)
	}
}

// ListParams are the params of a list: a filter that the client may not send, and one that is a boolean.
type ListParams struct {
	Name   string `query:"name"`
	Active *bool  `query:"active"`
}

func TestAPageKeepsTheModelsEqualToTheFilter(t *testing.T) {
	table, _ := users(t, "Ada", "Grace", "Linus")
	if _, err := table.Change(t.Context(), 2, (*User).Deactivate); err != nil {
		t.Fatal(err)
	}

	for want, filter := range map[string]any{
		"[Ada Grace Linus] 3 <nil>": nil,
		"[Ada Linus] 2 <nil>":       ListParams{Active: new(true)},
		"[Grace] 1 <nil>":           &ListParams{Active: new(false)},
		"[] 0 <nil>":                ListParams{Name: "Grace", Active: new(true)},
	} {
		expect(t, want, namesOf(table.Paginate(t.Context(), page, filter)))
	}
}

func TestANilValueOfAFilterIsNull(t *testing.T) {
	table, storage := users(t, "Ada", "Grace")
	if _, err := storage.Connection(t.Context()).ExecContext(t.Context(),
		"UPDATE users SET tags = '[]' WHERE id = 1"); err != nil {
		t.Fatal(err)
	}

	expect(t, "[Grace] 1 <nil>", namesOf(table.Paginate(t.Context(), page, struct {
		Tags []string `json:"tags"`
	}{})))
}

func TestAPageIsSorted(t *testing.T) {
	table, _ := users(t, "Grace", "Ada", "Linus")
	second := store.PageRequest{Number: 2, Size: 2}

	expect(t, "[Ada Grace Linus] 3 <nil>", namesOf(table.Paginate(t.Context(), page, nil, store.SortBy("name"))))
	expect(t, "[Grace] 3 <nil>", namesOf(table.Paginate(t.Context(), second, nil, store.SortBy("-id"))))
	expect(t, "[Grace Ada Linus] 3 <nil>", namesOf(table.Paginate(t.Context(), page, nil, store.SortBy("-active"))))
}

func TestAnUnknownFieldIsRefused(t *testing.T) {
	table, _ := users(t)
	filter := struct {
		Age int `json:"age"`
	}{3}

	_, filterErr := table.Paginate(t.Context(), page, filter)
	_, createErr := table.Create(t.Context(), filter)
	_, updateErr := table.Update(t.Context(), 1, filter)

	for _, err := range []error{filterErr, createErr, updateErr} {
		expect(t, `store: User has no field "age"`, err)
	}
}

func TestAnUnknownSortFieldIsAFaultOfTheRequest(t *testing.T) {
	table, _ := users(t)

	_, _, err := table.First(t.Context(), nil, store.SortBy("-age"))

	if _, ok := errors.AsType[*store.UnknownSortError](err); !ok {
		t.Fatalf("sort by an unknown field = %v, want an UnknownSortError", err)
	}

	expect(t, `store: User has no field "age" to sort by`, err)
}

func TestFirstIsTheFirstModelOfTheOrder(t *testing.T) {
	table, _ := users(t, "Ada", "Grace")
	last, found, err := table.First(t.Context(), nil, store.SortBy("-name"))
	_, none, noneErr := table.First(t.Context(), ListParams{Name: "Linus"})

	expect(t, "Grace true <nil> false <nil>", last.Name, found, err, none, noneErr)
}

func TestFindManyGivesTheModelsThatExistByID(t *testing.T) {
	table, _ := users(t, "Ada", "Grace")
	found, err := table.FindMany(t.Context(), []int{2, 7, 2})
	none, noneErr := table.FindMany(t.Context(), nil)

	expect(t, "1 Grace <nil> 0 <nil>", len(found), found[2].Name, err, len(none), noneErr)
}

func TestUpdateChangesTheFieldsThatWereSent(t *testing.T) {
	table, _ := users(t, "Ada")
	updated, err := table.Update(t.Context(), 1, updateParams{ID: 9, Name: new("Ada L."), Tags: []string{"x"}})
	same, sameErr := table.Update(t.Context(), 1, updateParams{})

	expect(t, "{1 Ada L. Ada@example.com true [x] <nil> } <nil>", updated, err)
	expect(t, "{1 Ada L. Ada@example.com true [x] <nil> } <nil>", same, sameErr)
}

func TestATakenValueNamesItsField(t *testing.T) {
	table, _ := users(t, "Ada", "Grace")
	_, createErr := table.Create(t.Context(), named("Ada"))
	_, updateErr := table.Update(t.Context(), 2, updateParams{Email: new("Ada@example.com")})
	_, ownErr := table.Update(t.Context(), 1, updateParams{Email: new("Ada@example.com")})

	expect(t, "The email field is already taken. The email field is already taken. <nil>", createErr, updateErr, ownErr)
}

func TestACheckRefusesTheWriteOfTheStoredModel(t *testing.T) {
	table, _ := users(t, "Ada")
	refusal := errors.New("changed since")
	check := func(stored User) error {
		if stored.Name == "Ada" {
			return refusal
		}

		return nil
	}

	_, updateErr := table.Update(t.Context(), 1, updateParams{Name: new("Grace")}, check)
	deleteErr := table.Delete(t.Context(), 1, check)
	kept, _ := table.Find(t.Context(), 1)

	expect(t, "changed since changed since Ada", updateErr, deleteErr, kept.Name)
}

func TestChangeStoresWhatTheRuleChanged(t *testing.T) {
	table, _ := users(t, "Ada")
	changed, err := table.Change(t.Context(), 1, (*User).Deactivate)
	_, again := table.Change(t.Context(), 1, (*User).Deactivate)

	expect(t, "Ada false <nil> the user is already inactive", changed.Name, changed.Active, err, again)
}

func TestOfTwoChangesAtOnceTheSecondSeesTheFirst(t *testing.T) {
	table, _ := users(t, "Ada")
	results := make(chan error, 8)

	for range cap(results) {
		go func() {
			_, err := table.Change(context.WithoutCancel(t.Context()), 1, (*User).Deactivate)
			results <- err
		}()
	}

	refused := 0
	for range cap(results) {
		if errors.Is(<-results, errInactive) {
			refused++
		}
	}

	if refused != cap(results)-1 {
		t.Errorf("%d of %d changes refused, want all but one", refused, cap(results))
	}
}

func TestOfTwoCreationsOfAUniqueValueAtOnceOneNamesItsField(t *testing.T) {
	table, _ := users(t)
	results := make(chan error, 8)

	for range cap(results) {
		go func() {
			_, err := table.Create(context.WithoutCancel(t.Context()), named("Ada"))
			results <- err
		}()
	}

	taken := 0
	for range cap(results) {
		if _, ok := errors.AsType[*domain.TakenError](<-results); ok {
			taken++
		}
	}

	if taken != cap(results)-1 {
		t.Errorf("%d of %d creations named the taken field, want all but one", taken, cap(results))
	}
}

func TestDeleteRemovesTheModelUnlessAnotherRowRefersToIt(t *testing.T) {
	table, storage := users(t, "Ada", "Grace")
	if _, err := storage.Connection(t.Context()).ExecContext(t.Context(),
		"INSERT INTO orders (user_id) VALUES (1)"); err != nil {
		t.Fatal(err)
	}

	refused, ok := errors.AsType[*domain.RefusedError](table.Delete(t.Context(), 1))
	if !ok || refused.Unwrap() == nil {
		t.Fatalf("Delete of a user with an order = %v, want a refusal and its cause", refused)
	}

	expect(t, "The request conflicts with what is stored. <nil>", refused, table.Delete(t.Context(), 2))
	expect(t, "[Ada] 1 <nil>", namesOf(table.Paginate(t.Context(), page, nil)))
}

func TestTheErrorsOfTheDatabaseAreGivenBack(t *testing.T) {
	table, _ := users(t, "Ada")
	ctx := canceled(t)
	_, pageErr := table.Paginate(ctx, page, nil)
	_, _, firstErr := table.First(ctx, nil)
	_, findErr := table.Find(ctx, 1)
	_, manyErr := table.FindMany(ctx, []int{1})
	_, createErr := table.Create(ctx, named("Grace"))
	_, changeErr := table.Change(ctx, 1, (*User).Deactivate)

	for _, err := range []error{pageErr, firstErr, findErr, manyErr, createErr, changeErr, table.Delete(ctx, 1)} {
		if !errors.Is(err, context.Canceled) {
			t.Errorf("error = %v, want the one of the context", err)
		}
	}
}

func TestAConstraintThatIsNotAConflictIsAnError(t *testing.T) {
	storage := migrated(t, "CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL CHECK (name <> ''), "+
		"email TEXT, active BOOLEAN, tags TEXT, seen_at DATETIME);")
	table := store.NewTable[User](storage)
	_, createErr := table.Create(t.Context(), named(""))
	_, _ = table.Create(t.Context(), named("Ada"))
	_, updateErr := table.Update(t.Context(), 1, updateParams{Name: new("")})

	for _, err := range []error{createErr, updateErr} {
		if _, refused := errors.AsType[*domain.RefusedError](err); err == nil || refused {
			t.Errorf("a value that a CHECK refuses = %v, want an error of the server", err)
		}
	}
}

func TestOnMySQLTheIDOfANewModelIsTheLastOneInserted(t *testing.T) {
	// SQLite reads the statements of MySQL that hold no lock: it stands in for MySQL.
	db, err := database.Open(t.Context(), "sqlite:"+filepath.Join(t.TempDir(), "database.sqlite"))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = db.Close() }()

	table := store.NewTable[User](store.New(&database.DB{DB: db.DB, Dialect: database.MySQL}))
	_, missing := table.Create(t.Context(), named("Ada"))

	if _, err := db.ExecContext(t.Context(), createUsers); err != nil {
		t.Fatal(err)
	}

	created, createErr := table.Create(t.Context(), named("Ada"))
	_, notNull := table.Create(t.Context(), struct {
		Name string `json:"name"`
	}{"Grace"})

	expect(t, "true 1 <nil> true", missing != nil, created.ID, createErr, notNull != nil)
}

func TestAPageIsMappedToResponses(t *testing.T) {
	table, _ := users(t, "Ada", "Grace")
	found, _ := table.Paginate(t.Context(), store.PageRequest{Number: 2, Size: 1}, nil)
	names := store.MapPage(found, func(user User) string { return user.Name })

	expect(t, "[Grace] {2 1 2 2}", names.Contents(), names.Meta())
}

func TestAFilterIsAStruct(t *testing.T) {
	table, _ := users(t)
	_, err := table.Paginate(t.Context(), page, 3)

	expect(t, "store: int is not a struct with json tags", err)
}
