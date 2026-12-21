package validation_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/orbelhq/go-framework/internal/validation"
	"github.com/orbelhq/go-framework/nullable"
)

func TestADateTimeFollowsRFC3339(t *testing.T) {
	rules := ruleset(map[string]string{"at": "datetime"})

	for value, valid := range map[string]bool{
		"2026-12-31T20:00:00Z": true, "2026-12-31T20:00:00.5+01:00": true, "2026-12-31t20:00:00z": true,
		"2026-12-31 20:00:00": false, "2026-12-31T20:00:00": false, "2026-02-30T20:00:00Z": false, "soon": false,
	} {
		_, errs, _ := validation.Validator{}.Validate(t.Context(), map[string]any{"at": value}, rules, 0)
		want := []string{"The at field must be a date and time such as 2026-12-31T20:00:00Z."}

		if valid != (len(errs) == 0) || (!valid && !reflect.DeepEqual(errs["at"], want)) {
			t.Errorf("%q: errors %v, want valid %v", value, errs, valid)
		}
	}
}

func TestLowercaseKeepsTheTextInLowercaseBeforeUnique(t *testing.T) {
	var asked any
	unique := func(_ context.Context, _, _ string, value any, _ int) (bool, error) { asked = value; return true, nil }
	input := map[string]any{"email": "Ada@Example.COM", "code": "AbC"}
	rules := ruleset(map[string]string{"email": "email,lowercase,unique=users", "code": "string"})

	valid, errs, err := validation.Validator{Unique: unique}.Validate(t.Context(), input, rules, 0)
	if err != nil || len(errs) > 0 || valid["email"] != "ada@example.com" || valid["code"] != "AbC" ||
		asked != "ada@example.com" {
		t.Errorf("valid = %v, errors %v, %v; unique asked about %v", valid, errs, err, asked)
	}
}

// venueRules checks that venue_id is the id of a row of venues.
var venueRules = ruleset(map[string]string{"venue_id": "integer,exists=venues"})

func TestExistsAsksTheStorageAboutAValidID(t *testing.T) {
	var asked []int
	exists := func(_ context.Context, table string, id int) (bool, error) {
		asked = append(asked, id)

		return table == "venues" && id == 1, nil
	}
	refused := []string{"The venue_id field must be the id of a row of venues."}
	notAnInteger := []string{"The venue_id field must be an integer."}

	for value, want := range map[any][]string{1: nil, 2: refused, 0: refused, "a": notAnInteger} {
		input := map[string]any{"venue_id": value}
		_, errs, err := validation.Validator{Exists: exists}.Validate(t.Context(), input, venueRules, 0)
		if err != nil || !reflect.DeepEqual(errs["venue_id"], want) {
			t.Errorf("venue_id %v: %v, %v, want %v", value, errs, err, want)
		}
	}

	slices.Sort(asked)

	if !reflect.DeepEqual(asked, []int{1, 2}) {
		t.Errorf("the storage was asked about %v, want the ids 1 and 2 only", asked)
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
	tests := []struct{ tag, want string }{
		{"max=80,required,oneof=draft live", "required,max=80,oneof=draft live"},
		{"email,lowercase,string,unique=users", "string,email,lowercase,unique=users"},
		{"integer,nullable,min=1,exists=venues", "integer,nullable,min=1,exists=venues"},
		{"", ""},
	}

	for _, test := range tests {
		if got := validation.Parse("field", test.tag).Tag(); got != test.want {
			t.Errorf("Parse(%q).Tag() = %q, want %q", test.tag, got, test.want)
		}
	}
}
