package validation_test

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/orbelhq/go-framework/internal/validation"
	"github.com/orbelhq/go-framework/nullable"
)

func TestADateTimeFollowsRFC3339(t *testing.T) {
	refused := []string{"The at field must be a date and time such as 2026-12-31T20:00:00Z."}
	want := map[string][]string{
		"2026-12-31T20:00:00Z": nil, "2026-12-31T20:00:00.5+01:00": nil, "2026-12-31t20:00:00z": nil,
		"2026-12-31 20:00:00": refused, "2026-12-31T20:00:00": refused, "2026-02-30T20:00:00Z": refused,
		"soon": refused,
	}
	rules := ruleset(map[string]string{"at": "datetime"})

	got := eachFieldErrors(t, validation.Validator{}, rules, "at", slices.Collect(maps.Keys(want)))

	if !reflect.DeepEqual(got, want) {
		t.Errorf("errors = %v, want %v", got, want)
	}
}

func TestLowercaseKeepsTheTextInLowercaseBeforeUnique(t *testing.T) {
	asked := &storage{free: true}
	input := map[string]any{"email": "Ada@Example.COM", "code": "AbC"}
	rules := ruleset(map[string]string{"email": "email,lowercase,unique=users", "code": "string"})

	valid, errs, err := validation.Validator{Unique: asked.unique}.Validate(t.Context(), input, rules, 0)
	got := []any{valid["email"], valid["code"], errs, err, asked.asked}
	want := []any{"ada@example.com", "AbC", validation.Errors{}, nil, []any{[]any{"users", "email", "ada@example.com", 0}}}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("email, code, errors, error, questions to the storage = %v, want %v", got, want)
	}
}

// venueRules checks that venue_id is the id of a row of venues.
var venueRules = ruleset(map[string]string{"venue_id": "integer,exists=venues"})

func TestExistsAsksTheStorageAboutAValidID(t *testing.T) {
	venues := &storage{existing: []int{1}}
	refused := []string{"The venue_id field must be the id of a row of venues."}
	want := map[any][]string{1: nil, 2: refused, 0: refused, "a": {"The venue_id field must be an integer."}}

	validator := validation.Validator{Exists: venues.exists}
	got := eachFieldErrors(t, validator, venueRules, "venue_id", slices.Collect(maps.Keys(want)))
	slices.Sort(venues.ids)

	if !reflect.DeepEqual([]any{got, venues.ids}, []any{want, []int{1, 2}}) {
		t.Errorf("errors = %v, ids asked = %v; want %v and the ids 1 and 2 only", got, venues.ids, want)
	}
}

func TestExistsReportsTheErrorOfTheStorage(t *testing.T) {
	down := func(context.Context, string, int) (bool, error) { return false, errors.New("down") }
	input := map[string]any{"venue_id": 1}

	if _, _, err := (validation.Validator{Exists: down}).Validate(t.Context(), input, venueRules, 0); err == nil {
		t.Error("the error of the storage was lost")
	}
}

func TestExistsIsSkippedWithoutStorage(t *testing.T) {
	input := map[string]any{"venue_id": 9}

	if _, errs, _ := (validation.Validator{}).Validate(t.Context(), input, venueRules, 0); len(errs) > 0 {
		t.Errorf("without storage, exists is skipped: %v", errs)
	}
}

func TestANullableFieldTakesTheRulesOfItsValue(t *testing.T) {
	type change struct {
		Seat  nullable.Value[string] `json:"seat,omitzero" validate:"max=3"`
		Count nullable.Value[int]    `json:"count,omitzero" validate:"nullable,min=1"`
	}

	want := ruleset(map[string]string{"seat": "string,nullable,max=3", "count": "integer,nullable,min=1"})

	if got := validation.RulesOf(change{}); !reflect.DeepEqual(got, want) {
		t.Errorf("RulesOf = %v, want %v", got, want)
	}
}

func TestExistsNeedsItsTable(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("exists without a table did not panic")
		}
	}()

	validation.Parse("venue_id", "exists")
}

func TestAFieldWritesItselfAsATag(t *testing.T) {
	want := map[string]string{
		"max=80,required,oneof=draft live":     "required,max=80,oneof=draft live",
		"email,lowercase,string,unique=users":  "string,email,lowercase,unique=users",
		"integer,nullable,min=1,exists=venues": "integer,nullable,min=1,exists=venues",
		"":                                     "",
	}
	got := map[string]string{}

	for tag := range want {
		got[tag] = validation.Parse("field", tag).Tag()
	}

	if !maps.Equal(got, want) {
		t.Errorf("Tag = %q, want %q", got, want)
	}
}
