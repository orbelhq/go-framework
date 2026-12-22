package store_test

import (
	"errors"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/orbelhq/go-framework/store"
)

// Member is a model whose email and code a unique rule checks.
type Member struct {
	ID    int    `json:"id"`
	Email string `json:"email"`
	Code  any    `json:"code"`
	Name  string `json:"name"`
}

// memberChange changes the given fields of a member.
type memberChange struct {
	Email *string `json:"email,omitempty"`
	Name  string  `json:"name,omitempty"`
}

// members is a JSON table of the members, whose email and code the unique rule checked, and its folder.
func members(t *testing.T, entries ...Member) (*store.Table[Member], string) {
	t.Helper()

	dir := t.TempDir()
	storage := store.NewStorage(dir)
	checkUnique(t, storage, "email", "code")
	table := store.NewTable[Member](storage)

	for _, entry := range entries {
		createMember(t, table, entry)
	}

	return table, dir
}

// checkUnique checks the unique rule on each column of the members, as a validated request does.
func checkUnique(t *testing.T, storage *store.Storage, columns ...string) {
	t.Helper()

	var errs []error
	for _, column := range columns {
		_, err := storage.Unique(t.Context(), "members", column, "", 0)
		errs = append(errs, err)
	}

	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
}

// createMember creates the member; an error fails the test.
func createMember(t *testing.T, table *store.Table[Member], member Member) {
	t.Helper()

	if _, err := table.Create(t.Context(), member); err != nil {
		t.Fatal(err)
	}
}

func TestAJSONTableRefusesAValueOfAUniqueColumnThatAnotherRowHolds(t *testing.T) {
	table, dir := members(t, Member{Email: "ada@example.com"}, Member{Email: "alan@example.com", Code: 3})
	before, _ := fs.ReadFile(os.DirFS(dir), "members.json")
	errs := []error{
		errOf(table.Create(t.Context(), Member{Email: "ada@example.com"})),
		errOf(table.Update(t.Context(), 2, memberChange{Email: new("ada@example.com")})),
		errOf(table.Create(t.Context(), Member{Email: "grace@example.com", Code: 3.0})),
	}
	after, _ := fs.ReadFile(os.DirFS(dir), "members.json")

	if wrong := slices.DeleteFunc(errs, isConflict); len(wrong) > 0 || string(before) != string(after) {
		t.Errorf("Create, Update, Create of 3.0 against 3 = %v not ErrConflict, or the file changed", wrong)
	}
}

func TestAJSONTableLetsAWriteThatTakesNoValueOfAnotherRow(t *testing.T) {
	table, _ := members(t, Member{Email: "ada@example.com", Code: 0}, Member{Email: "alan@example.com", Code: ""})
	_, ownErr := table.Update(t.Context(), 1, memberChange{Email: new("ada@example.com")})
	_, nameErr := table.Update(t.Context(), 1, memberChange{Name: "Ada"})
	_, blankErr := table.Create(t.Context(), Member{Email: "grace@example.com", Code: ""})
	_, zeroErr := table.Create(t.Context(), Member{Email: "linus@example.com", Code: 0})

	if got := []any{ownErr, nameErr, blankErr, isConflict(zeroErr)}; !reflect.DeepEqual(got, []any{nil, nil, nil, true}) {
		t.Errorf("Update to its own email, of a name, Create of \"\", conflict of 0 = %v, want only the last", got)
	}
}

func TestAJSONTableFreesTheValueOfADeletedRow(t *testing.T) {
	table, _ := members(t, Member{Email: "ada@example.com"})
	deleteErr := table.Delete(t.Context(), 1)
	created, createErr := table.Create(t.Context(), Member{Email: "ada@example.com"})

	if got := []any{deleteErr, createErr, created.ID}; !reflect.DeepEqual(got, []any{nil, nil, 2}) {
		t.Errorf("Delete, Create of its email, new id = %v, want the id 2", got)
	}
}

func TestAJSONTableKeepsUniqueOnlyTheColumnsThatTheRuleChecked(t *testing.T) {
	table, _ := members(t, Member{Email: "ada@example.com", Name: "Ada"})

	if _, err := table.Create(t.Context(), Member{Email: "grace@example.com", Name: "Ada"}); err != nil {
		t.Errorf("Create of a name that another row holds = %v, want nil", err)
	}
}

func TestAUniqueColumnBelongsToItsTable(t *testing.T) {
	storage := store.NewStorage(t.TempDir())
	checkUnique(t, storage, "email")
	guests := store.NewTable[Guest](storage)
	_, firstErr := guests.Create(t.Context(), Guest{Email: "ada@example.com"})
	_, secondErr := guests.Create(t.Context(), Guest{Email: "ada@example.com"})

	if err := errors.Join(firstErr, secondErr); err != nil {
		t.Errorf("two guests of one email = %v, want nil: the rule checked the members", err)
	}
}

// Guest is a model of another table than the members, with an email too.
type Guest struct {
	ID    int    `json:"id"`
	Email string `json:"email"`
}

func TestAnotherStorageOfTheFolderKnowsNoUniqueColumn(t *testing.T) {
	_, dir := members(t, Member{Email: "ada@example.com"})

	// The columns are known by the storage that checked the rule, in its process.
	other := store.NewTable[Member](store.NewStorage(dir))
	if _, err := other.Create(t.Context(), Member{Email: "ada@example.com"}); err != nil {
		t.Errorf("Create through another storage = %v, want nil", err)
	}
}
