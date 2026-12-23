package store_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/orbelhq/go-framework/database"
	"github.com/orbelhq/go-framework/store"
)

// Player is a model whose email the unique rule checks; newPlayer is its row of a seed.
type (
	Player struct {
		ID    int    `json:"id"`
		Email string `json:"email"`
		Team  string `json:"team"`
	}
	newPlayer struct {
		Email string `json:"email" validate:"required,email,unique=players"`
		Team  string `json:"team,omitempty"`
	}
)

// club is a storage of the players, of its kind.
type club struct {
	kind    string
	storage *store.Storage
}

// clubs are the storages of the players: a JSON one and a SQLite one, whose table has no UNIQUE constraint.
func clubs(t *testing.T) []club {
	t.Helper()

	db := shopDatabase(t)
	execute(t, db, "CREATE TABLE players (id INTEGER PRIMARY KEY AUTOINCREMENT, email TEXT NOT NULL, team TEXT)")

	return []club{{"json", store.NewStorage(t.TempDir())}, {"sqlite", store.NewSQLStorage(db, database.SQLite)}}
}

// seed seeds 20 players, with a new seeder as each orbel db seed has, and gives the error and the players after.
func (c club) seed(t *testing.T, row func(fake *store.Fake, n int) any) string {
	t.Helper()

	err := store.NewSeeder(c.storage).Table(t.Context(), "players", 20, row)
	page, countErr := store.NewTable[Player](c.storage).Paginate(t.Context(), first, nil)

	return fmt.Sprint(errors.Is(err, store.ErrConflict), " ", page.Total, " ", countErr)
}

// player is a row whose email the unique rule checks.
func player(fake *store.Fake, _ int) any {
	return newPlayer{Email: fake.Email()}
}

func TestASeedRunTwiceIsRefusedByTheUniqueRule(t *testing.T) {
	for _, c := range clubs(t) {
		t.Run(c.kind, c.aSeedRunTwiceIsRefusedByTheUniqueRule)
	}
}

func (c club) aSeedRunTwiceIsRefusedByTheUniqueRule(t *testing.T) {
	if got := c.seed(t, player) + ", then " + c.seed(t, player); got != "false 20 <nil>, then true 20 <nil>" {
		t.Errorf("two seeds of the same emails = %s, want the second refused and 20 players", got)
	}
}

func TestASeedRefusesTwoOfItsOwnRowsThatHoldTheSameValue(t *testing.T) {
	for _, c := range clubs(t) {
		t.Run(c.kind, c.aSeedRefusesTwoOfItsOwnRowsThatHoldTheSameValue)
	}
}

func (c club) aSeedRefusesTwoOfItsOwnRowsThatHoldTheSameValue(t *testing.T) {
	same := func(*store.Fake, int) any { return &newPlayer{Email: "ada@example.com"} }

	if got := c.seed(t, same); got != "true 0 <nil>" {
		t.Errorf("a seed of one email 20 times = %s, want it refused and no player", got)
	}
}

func TestASeedWithoutAUniqueRuleRunsTwice(t *testing.T) {
	for _, c := range clubs(t) {
		t.Run(c.kind, c.aSeedWithoutAUniqueRuleRunsTwice)
	}
}

func (c club) aSeedWithoutAUniqueRuleRunsTwice(t *testing.T) {
	team := func(*store.Fake, int) any { return Player{Email: "ada@example.com", Team: "red"} }

	if got := c.seed(t, team) + ", then " + c.seed(t, team); got != "false 20 <nil>, then false 40 <nil>" {
		t.Errorf("two seeds without a unique rule = %s, want 40 players", got)
	}
}

// Contact is a part of a signing, whose phone the unique rule checks when it is given.
type Contact struct {
	Phone string `json:"phone,omitempty" validate:"unique=players"`
}

// newSigning is a row with each form of a unique field: embedded, without a json name, after a space, left out of
// JSON.
type newSigning struct {
	Contact

	Email    string `json:"email" validate:"required, unique=players"`
	Nickname string `validate:"unique=players"`
	Secret   string `json:"-" validate:"unique=players"`
}

// newAlias is a row whose unique rule is on an unexported field, which encoding/json leaves out although an exported
// field takes its name.
type newAlias struct {
	Email string `json:"email"`
	email string `validate:"unique=players"`
}

// signing is a case of a second seed, after a first one of Ada: the row it seeds and the error it gets.
type signing struct {
	name string
	row  newSigning
	want string
}

func TestASeedChecksEachUniqueFieldAsEncodingJSONNamesIt(t *testing.T) {
	for _, c := range []signing{
		{"the phone of an embedded struct", newSigning{Contact{"555"}, "bob@example.com", "Bob", "b"},
			"the data conflicts with a stored row, such as a value that must be unique: another row of players holds the " +
				"phone 555"},
		{"a field without a json name", newSigning{Contact{"556"}, "bob@example.com", "Ada", "b"},
			"the data conflicts with a stored row, such as a value that must be unique: another row of players holds the " +
				"Nickname Ada"},
		{"a rule after a space", newSigning{Contact{"556"}, "ada@example.com", "Bob", "b"},
			"the data conflicts with a stored row, such as a value that must be unique: another row of players holds the " +
				"email ada@example.com"},
		{"no phone", newSigning{Contact{}, "bob@example.com", "Bob", "a"}, "<nil>"},
	} {
		t.Run(c.name, c.seeded)
	}
}

// seeded fails the test unless the row, seeded after Ada, gets the error of the case.
func (c signing) seeded(t *testing.T) {
	storage := store.NewStorage(t.TempDir())
	ada := store.NewSeeder(storage).Table(t.Context(), "players", 1, func(*store.Fake, int) any {
		return newSigning{Contact{"555"}, "ada@example.com", "Ada", "a"}
	})
	err := store.NewSeeder(storage).Table(t.Context(), "players", 1, func(*store.Fake, int) any { return c.row })

	if got := fmt.Sprint(err); ada != nil || got != c.want {
		t.Errorf("a seed of %+v after Ada = %v, %s, want %s", c.row, ada, got, c.want)
	}
}

func TestASeedThatCannotReadTheTableOfAUniqueRuleFailsWithItsError(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "teams.json"), "{")

	err := store.NewSeeder(store.NewStorage(dir)).Table(t.Context(), "players", 1, func(*store.Fake, int) any {
		return newTeamPlayer{Team: "red"}
	})
	if err == nil || errors.Is(err, store.ErrConflict) {
		t.Errorf("a seed whose unique rule reads a broken file = %v, want its error, not ErrConflict", err)
	}
}

// newTeamPlayer is a player whose team the unique rule checks in the table of the teams.
type newTeamPlayer struct {
	Team string `json:"team" validate:"unique=teams"`
}

func TestASeedLetsManyRowsLeaveAUniqueFieldBlank(t *testing.T) {
	seeder := store.NewSeeder(store.NewStorage(t.TempDir()))
	err := seeder.Table(t.Context(), "players", 3, func(fake *store.Fake, _ int) any {
		return newSigning{Email: fake.Email(), Nickname: ""}
	})

	if err != nil {
		t.Errorf("a seed of 3 players without a phone and with an empty nickname = %v, want them inserted", err)
	}
}

func TestASeedLeavesOutTheUnexportedFields(t *testing.T) {
	seeder := store.NewSeeder(store.NewStorage(t.TempDir()))
	alias := func(*store.Fake, int) any { return newAlias{Email: "ada@example.com", email: "ada@example.com"} }

	if err := seeder.Table(t.Context(), "players", 2, alias); err != nil {
		t.Errorf("a seed of one email twice, whose unique rule is on an unexported field = %v, want no check", err)
	}
}

// newDuo is a player whose email and team the unique rule checks.
type newDuo struct {
	Email string `json:"email" validate:"unique=players"`
	Team  string `json:"team" validate:"unique=players"`
}

func TestASeedStopsAtTheFirstUniqueFieldThatAnotherRowHolds(t *testing.T) {
	storage := clubs(t)[1].storage
	seed := func(team string) error {
		return store.NewSeeder(storage).Table(t.Context(), "players", 1, func(*store.Fake, int) any {
			return newDuo{Email: "ada@example.com", Team: team}
		})
	}

	if first, second := seed("red"), seed("blue"); first != nil || !errors.Is(second, store.ErrConflict) {
		t.Errorf("two seeds of one email on SQLite, in two teams = %v, %v, want the second refused", first, second)
	}
}

func TestAJSONTableNamesTheTableOfAConflict(t *testing.T) {
	storage := store.NewStorage(t.TempDir())
	_, uniqueErr := storage.Unique(t.Context(), "players", "email", "ada@example.com", 0)
	players := store.NewTable[Player](storage)
	_, first := players.Create(t.Context(), newPlayer{Email: "ada@example.com"})
	_, second := players.Create(t.Context(), newPlayer{Email: "ada@example.com"})

	if got := fmt.Sprint(errors.Join(uniqueErr, first), ", ", second); got != "<nil>, the data conflicts with a "+
		"stored row, such as a value that must be unique: another row of players holds the email ada@example.com" {
		t.Errorf("two players of one email = %s", got)
	}
}
