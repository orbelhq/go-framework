package validation_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"mime/multipart"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/internal/validation"
)

// messages are the message of each rule for a value that breaks it.
var messages = []struct {
	rule  string
	value any
	want  string
}{
	{"string", 3.0, "The field field must be a string."},
	{"integer", 1.5, "The field field must be an integer."},
	{"numeric", "3", "The field field must be a number."},
	{"boolean", "yes", "The field field must be a boolean."},
	{"array", "a", "The field field must be an array."},
	{"email", "ada", "The field field must be a valid email address."},
	{"url", "ftp://example.com", "The field field must be a valid http or https URL."},
	{"date", "2026-02-30", "The field field must be a date such as 2026-12-31."},
	{"uuid", "123", "The field field must be a UUID."},
	{"oneof=a b", "c", "The field field must be one of: a, b."},
	{"min=3", "ab", "The field field must be at least 3 characters."},
	{"max=2", []any{1.0, 2.0, 3.0}, "The field field must be at most 2 items."},
	{"max=10", 11.0, "The field field must be at most 10."},
}

func TestEachRuleReportsItsMessage(t *testing.T) {
	for _, test := range messages {
		input := map[string]any{"field": test.value}
		_, errs, _ := validation.Validator{}.Validate(t.Context(), input, ruleset(map[string]string{"field": test.rule}), 0)

		if got := errs["field"]; len(got) != 1 || got[0] != test.want {
			t.Errorf("%s with %v: %v, want %q", test.rule, test.value, got, test.want)
		}
	}
}

func TestValidValuesPass(t *testing.T) {
	input := map[string]any{
		"name": "Ada", "age": json.Number("36"), "score": json.Number("9.5"), "admin": true, "tags": []any{"a"},
		"email": "ada@example.com", "site": "https://example.com", "born": "1815-12-10",
		"key": "123e4567-e89b-12d3-a456-426614174000", "role": "admin", "extra": "dropped",
	}
	rules := ruleset(map[string]string{
		"name": "required,string,min=2,max=80", "age": "integer,min=18", "score": "numeric,max=10",
		"admin": "boolean", "tags": "array,max=3", "email": "email", "site": "url", "born": "date", "key": "uuid",
		"role": "oneof=admin user", "missing": "string",
	})

	valid, errors, err := validation.Validator{}.Validate(t.Context(), input, rules, 0)
	if err != nil || len(errors) > 0 {
		t.Fatalf("errors = %v, %v", errors, err)
	}

	if valid["age"] != 36 || valid["extra"] != nil || len(valid) != 10 {
		t.Errorf("valid = %v", valid)
	}
}

func TestRequiredAndNullable(t *testing.T) {
	rules := ruleset(map[string]string{
		"a": "required", "b": "required,nullable", "c": "nullable,string", "d": "string", "e": "required,string",
	})
	input := map[string]any{"a": "", "b": nil, "c": nil, "d": nil, "e": nil}
	_, errors, _ := validation.Validator{}.Validate(t.Context(), input, rules, 0)

	want := validation.Errors{
		"a": {"The a field is required."}, "d": {"The d field must not be null."}, "e": {"The e field is required."},
	}

	if !reflect.DeepEqual(errors, want) {
		t.Errorf("errors = %v, want %v", errors, want)
	}
}

func TestUniqueAsksTheStorage(t *testing.T) {
	var asked []any

	validator := validation.Validator{
		Unique: func(_ context.Context, table, column string, value any, id int) (bool, error) {
			asked = []any{table, column, value, id}

			return false, nil
		},
	}

	_, errors, _ := validator.Validate(
		t.Context(),
		map[string]any{"email": "a@b.co"},
		ruleset(map[string]string{"email": "unique=users"}),
		7,
	)

	if !reflect.DeepEqual(asked, []any{"users", "email", "a@b.co", 7}) || len(errors["email"]) != 1 {
		t.Errorf("asked = %v, errors = %v", asked, errors)
	}
}

func TestUniqueOnlyAsksAboutAValidValue(t *testing.T) {
	asked := 0

	validator := validation.Validator{Unique: func(context.Context, string, string, any, int) (bool, error) {
		asked++

		return true, nil
	}}
	rules := ruleset(map[string]string{"email": "string,email,unique=users"})

	for _, value := range []any{[]any{"a"}, map[string]any{"a": 1.0}, 42.0, "not an email"} {
		_, errs, err := validator.Validate(t.Context(), map[string]any{"email": value}, rules, 0)
		if err != nil || len(errs["email"]) == 0 {
			t.Errorf("Validate(%v) = %v, %v", value, errs, err)
		}
	}

	tags := map[string]any{"tags": []any{"a"}}
	tagRules := ruleset(map[string]string{"tags": "array,unique=posts"})

	if _, errs, err := validator.Validate(t.Context(), tags, tagRules, 0); err != nil || len(errs) > 0 {
		t.Errorf("Validate(array) = %v, %v", errs, err)
	}

	if asked != 0 {
		t.Errorf("unique asked the storage %d times about values a column cannot hold", asked)
	}
}

func TestQueryCastsTextToTheTypeOfTheRules(t *testing.T) {
	query := map[string][]string{"id": {"3"}, "price": {"9.5"}, "active": {"true"}, "name": {"7"}, "page": {"x"}}
	rules := ruleset(map[string]string{"id": "integer", "price": "numeric", "active": "boolean", "name": "string"})

	got := validation.Cast(query, rules)
	want := map[string]any{"id": 3, "price": 9.5, "active": true, "name": "7", "page": "x"}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("Query = %v, want %v", got, want)
	}
}

func TestAnUnknownRulePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()

	validation.Parse("name", "required,strin")
}

func TestAWrongArgumentPanics(t *testing.T) {
	for _, rules := range []string{
		"max", "max=eighty", "max=Inf", "min=NaN", "min=1 2", "oneof", "unique",
		"unique=Users", "exists=venue-list", "exists=../users",
	} {
		t.Run(rules, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("Tag(%q) did not panic", rules)
				}
			}()

			validation.Parse("name", rules)
		})
	}
}

func TestUniqueIsSkippedWithoutStorageAndStopsOnItsError(t *testing.T) {
	input, rules := map[string]any{"email": "a@b.co"}, ruleset(map[string]string{"email": "unique=users"})

	if valid, errors, err := (validation.Validator{}).Validate(t.Context(), input, rules, 0); err != nil ||
		len(errors) != 0 || valid["email"] != "a@b.co" {
		t.Errorf("Validate without storage = %v, %v, %v", valid, errors, err)
	}

	failure := errors.New("database down")
	validator := validation.Validator{Unique: func(context.Context, string, string, any, int) (bool, error) {
		return false, failure
	}}

	if _, _, err := validator.Validate(t.Context(), input, rules, 0); !errors.Is(err, failure) {
		t.Errorf("Validate = %v, want the error of the storage", err)
	}
}

func TestAnImageIsReadFromTheFile(t *testing.T) {
	empty, _ := upload(t, nil)
	rules := ruleset(map[string]string{"photo": "image"})

	_, errs, err := validation.Validator{}.Validate(t.Context(), map[string]any{"photo": empty}, rules, 0)
	if err != nil || len(errs["photo"]) != 1 {
		t.Errorf("an empty file: errors = %v, %v, want it refused as an image", errs, err)
	}
}

func TestAnUploadThatCannotBeReadIsAnError(t *testing.T) {
	removed, removeTemporary := upload(t, []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"))
	removeTemporary()

	_, _, err := validation.Validator{}.Validate(t.Context(), map[string]any{"photo": removed},
		ruleset(map[string]string{"photo": "image"}), 0)
	if err == nil || !strings.Contains(err.Error(), "cannot be opened") {
		t.Errorf("a removed file: error = %v, want the error of the disk", err)
	}
}

// upload is the file of a form read the way a server reads a large upload: in a temporary file, which
// removeTemporary deletes.
func upload(t *testing.T, content []byte) (file *multipart.FileHeader, removeTemporary func()) {
	t.Helper()

	var body bytes.Buffer

	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("photo", "photo.png")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	form, err := multipart.NewReader(&body, writer.Boundary()).ReadForm(0)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = form.RemoveAll() })

	return form.File["photo"][0], func() { _ = form.RemoveAll() }
}

// ruleset compiles the rules of each field from its validate tag, sorted by name as RulesOf sorts them.
func ruleset(tags map[string]string) validation.Rules {
	var rules validation.Rules

	for _, name := range slices.Sorted(maps.Keys(tags)) {
		rules = append(rules, validation.Parse(name, tags[name]))
	}

	return rules
}

func TestOneOfComparesANumberAsItIsWritten(t *testing.T) {
	rules := ruleset(map[string]string{"limit": "numeric,oneof=1000000 2.5"})

	for _, value := range []any{1e6, 2.5} {
		_, errs, _ := validation.Validator{}.Validate(t.Context(), map[string]any{"limit": value}, rules, 0)
		if len(errs) > 0 {
			t.Errorf("%v: errors = %v, want none", value, errs)
		}
	}
}
