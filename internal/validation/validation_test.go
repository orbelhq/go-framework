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
	"strconv"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/internal/validation"
)

// nested is the message of a list or an object that holds a text that is not clean.
const nested = "The field field must hold only UTF-8 text without a NUL character."

// oneNulAmongTexts is an object of twenty clean texts and one with a NUL, which no order of its keys hides.
func oneNulAmongTexts() map[string]any {
	object := map[string]any{"nul": "v\x00"}

	for i := range 20 {
		object[strconv.Itoa(i)] = "v"
	}

	return object
}

// messages are the message of each rule for a value that breaks it.
var messages = []struct {
	rule  string
	value any
	want  string
}{
	{"string", 3.0, "The field field must be a string."},
	{"string", "A\x00da", "The field field must be UTF-8 text without a NUL character."},
	{"string", "Ad\xffa", "The field field must be UTF-8 text without a NUL character."},
	{"integer", "1\x00", "The field field must be an integer."},
	{"array", []any{[]any{"y\x00"}}, nested},
	{"array", []any{oneNulAmongTexts()}, nested},
	{"email,max=3", "a\x00@b.co", "The field field must be UTF-8 text without a NUL character."},
	{"lowercase", "AD\xffA", "The field field must be UTF-8 text without a NUL character."},
	{"array", []any{"x", "y\x00"}, "The field field must hold only UTF-8 text without a NUL character."},
	{"", map[string]any{"k": []any{"v\x00"}}, "The field field must hold only UTF-8 text without a NUL character."},
	{"", map[string]any{"k\x00": "v"}, "The field field must hold only UTF-8 text without a NUL character."},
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
	got := make([]string, len(messages))
	want := make([]string, len(messages))

	for i, test := range messages {
		rules := ruleset(map[string]string{"field": test.rule})
		got[i] = strings.Join(fieldErrors(t, validation.Validator{}, rules, "field", test.value), " | ")
		want[i] = test.want
	}

	if !slices.Equal(got, want) {
		t.Errorf("messages = %q, want %q", got, want)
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

	valid, errs, err := validation.Validator{}.Validate(t.Context(), input, rules, 0)
	got, want := []any{err, errs, valid["age"], valid["extra"], len(valid)}, []any{nil, validation.Errors{}, 36, nil, 10}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("error, errors, age, extra, valid fields = %v, want %v", got, want)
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

func TestAnEmptyTextIsAValueThatEachRuleChecks(t *testing.T) {
	got, want := map[string][]string{}, map[string][]string{
		"min=1": {"The field field must be at least 1 characters."},
		"email": {"The field field must be a valid email address."},
		"url":   {"The field field must be a valid http or https URL."}, "uuid": {"The field field must be a UUID."},
		"date": {"The field field must be a date such as 2026-12-31."}, "integer": {"The field field must be an integer."},
		"oneof=a b": {"The field field must be one of: a, b."}, "required": {"The field field is required."},
		"string,max=3": nil, "nullable,string": nil,
	}

	for rule := range want {
		rules := ruleset(map[string]string{"field": rule})
		got[rule] = fieldErrors(t, validation.Validator{}, rules, "field", "")
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("messages of an empty text = %q, want %q", got, want)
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
	asked := &storage{free: true}
	validator := validation.Validator{Unique: asked.unique}
	rules := ruleset(map[string]string{"email": "string,email,unique=users"})

	accepted := slices.DeleteFunc([]any{[]any{"a"}, map[string]any{"a": 1.0}, 42.0, "not an email"}, func(value any) bool {
		return fieldErrors(t, validator, rules, "email", value) != nil
	})
	tags := fieldErrors(t, validator, ruleset(map[string]string{"tags": "array,unique=posts"}), "tags", []any{"a"})

	if got := []any{accepted, tags, asked.asked}; !reflect.DeepEqual(got, []any{[]any{}, []string(nil), []any(nil)}) {
		t.Errorf("accepted, errors of an array, questions to the storage = %v, want none", got)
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
	calm := slices.DeleteFunc([]string{
		"max", "max=eighty", "max=Inf", "min=NaN", "min=1 2", "oneof", "unique",
		"unique=Users", "exists=venue-list", "exists=../users",
	}, parsePanics)

	if len(calm) > 0 {
		t.Errorf("Parse did not panic on %q", calm)
	}
}

func TestUniqueIsSkippedWithoutStorageAndStopsOnItsError(t *testing.T) {
	input, rules := map[string]any{"email": "a@b.co"}, ruleset(map[string]string{"email": "unique=users"})
	down := &storage{err: errors.New("database down")}

	valid, errs, err := (validation.Validator{}).Validate(t.Context(), input, rules, 0)
	_, _, stopped := validation.Validator{Unique: down.unique}.Validate(t.Context(), input, rules, 0)
	got, want := []any{valid["email"], errs, err, errors.Is(stopped, down.err)},
		[]any{"a@b.co", validation.Errors{}, nil, true}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("without storage: email, errors, error; with a failing storage: its error = %v, want %v", got, want)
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

	body, boundary := photoForm(content)

	form, err := multipart.NewReader(body, boundary).ReadForm(0)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = form.RemoveAll() })

	return form.File["photo"][0], func() { _ = form.RemoveAll() }
}

// photoForm is a multipart form with the file photo.png, and its boundary. A multipart writer on a bytes.Buffer
// cannot fail: the buffer grows as needed.
func photoForm(content []byte) (*bytes.Buffer, string) {
	var body bytes.Buffer

	writer := multipart.NewWriter(&body)
	part, _ := writer.CreateFormFile("photo", "photo.png")
	_, _ = part.Write(content)
	_ = writer.Close()

	return &body, writer.Boundary()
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
	got := eachFieldErrors(t, validation.Validator{}, rules, "limit", []any{1e6, 2.5})

	if want := (map[any][]string{1e6: nil, 2.5: nil}); !reflect.DeepEqual(got, want) {
		t.Errorf("errors = %v, want none", got)
	}
}
