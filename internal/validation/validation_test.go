package validation_test

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/orbelhq/go-framework/v2/internal/validation"
	"github.com/orbelhq/go-framework/v2/nullable"
)

// account holds a field of each kind and format, with their rules.
type account struct {
	Name   string            `json:"name" validate:"required,min=2,max=5"`
	Email  string            `json:"email" validate:"email,lowercase"`
	Age    int               `json:"age" validate:"min=18"`
	Score  float64           `json:"score" validate:"max=10,oneof=9.5 1000000 10 11"`
	Admin  bool              `json:"admin"`
	Site   string            `json:"site" validate:"url"`
	Born   string            `json:"born" validate:"date"`
	Seen   time.Time         `json:"seen"`
	Key    string            `json:"key" validate:"uuid"`
	Role   string            `json:"role" validate:"oneof=admin user"`
	Tags   []string          `json:"tags" validate:"max=3"`
	Labels map[string]string `json:"labels" validate:"max=1"`
	Extra  any               `json:"extra"`
}

// messages are the values that a field refuses, each with its message.
var messages = []struct {
	field string
	value any
	want  string
}{
	{"name", 3, "must be a string"},
	{"name", json.Number("3"), "must be a string"},
	{"name", "A\x00da", "must be UTF-8 text without a NUL character"},
	{"name", "Ad\xffa", "must be UTF-8 text without a NUL character"},
	{"name", "A", "must be at least 2 characters"},
	{"name", "Augusta", "must be at most 5 characters"},
	{"email", "ada", "must be a valid email address"},
	{"email", "Ada <ada@example.com>", "must be a valid email address"},
	{"email", "ada@example", "must be a valid email address"},
	{"email", "ada@127.0.0.1", "must be a valid email address"},
	{"email", "ada@-example.com", "must be a valid email address"},
	{"email", "ada..l@example.com", "must be a valid email address"},
	{"email", "AD\xffA", "must be UTF-8 text without a NUL character"},
	{"age", "18", "must be an integer"},
	{"age", json.Number("36.0"), "must be an integer"},
	{"age", 17, "must be at least 18"},
	{"score", "3", "must be a number"},
	{"score", math.NaN(), "must be a number"},
	{"score", json.Number("1e999"), "must be a number"},
	{"score", 11.0, "must be at most 10"},
	{"score", 2.5, "must be one of: 9.5, 1000000, 10, 11"},
	{"admin", "yes", "must be a boolean"},
	{"site", "ftp://example.com", "must be a valid http or https URL"},
	{"born", "2026-02-30", "must be a date such as 2026-12-31"},
	{"seen", "2026-12-31 20:00:00", "must be a date and time such as 2026-12-31T20:00:00Z"},
	{"seen", "2026-12-31T20:00:00+24:00", "must be a date and time such as 2026-12-31T20:00:00Z"},
	{"seen", "2026-12-31T2:00:00Z", "must be a date and time such as 2026-12-31T20:00:00Z"},
	{"seen", "2026-12-31T20:00:00,5Z", "must be a date and time such as 2026-12-31T20:00:00Z"},
	{"key", "123", "must be a UUID"},
	{"role", "root", "must be one of: admin, user"},
	{"tags", "a", "must be an array"},
	{"tags", []any{"a", "b", "c", "d"}, "must be at most 3 items"},
	{"labels", []any{"a"}, "must be an object"},
	{"labels", map[string]any{"a": "1", "b": "2"}, "must be at most 1 entries"},
	{"labels", map[string]any{"a\x00": "1"}, "must hold only UTF-8 text without a NUL character"},
	{"extra", map[string]any{"k": []any{"v\x00"}}, "must hold only UTF-8 text without a NUL character"},
	{"extra", []any{map[string]any{"k\x00": 1}}, "must hold only UTF-8 text without a NUL character"},
}

func TestEachRuleReportsItsMessage(t *testing.T) {
	rules := rulesOf(t, account{})

	for _, test := range messages {
		_, errs := validated(t, rules, map[string]any{"name": "Ada", test.field: test.value})
		equal(t, errs, validation.Errors{test.field: {"The " + test.field + " field " + test.want + "."}})
	}
}

func TestAValidInputIsReadByTheKindsOfItsFields(t *testing.T) {
	valid, errs := validated(t, rulesOf(t, account{}), map[string]any{
		"name": "Ad", "email": "Ada@Example.com", "age": json.Number("9007199254740993"), "score": json.Number("9.5"),
		"admin": true, "site": "https://example.com", "born": "1815-12-10", "seen": "2026-12-31t20:00:00.5z",
		"key": "123e4567-e89b-12d3-a456-426614174000", "role": "admin", "tags": []any{"a", "b", "c"},
		"labels": map[string]any{"a": "1"}, "extra": nil, "unknown": "dropped",
	})

	equal(t, errs, validation.Errors{})
	equal(t, valid, map[string]any{
		"name": "Ad", "email": "ada@example.com", "age": 9007199254740993, "score": 9.5,
		"admin": true, "site": "https://example.com", "born": "1815-12-10", "seen": "2026-12-31T20:00:00.5Z",
		"key": "123e4567-e89b-12d3-a456-426614174000", "role": "admin", "tags": []any{"a", "b", "c"},
		"labels": map[string]any{"a": "1"}, "extra": nil,
	})
}

func TestARequiredFieldIsNeitherMissingNullNorEmpty(t *testing.T) {
	type input struct {
		A string                 `json:"a" validate:"required"`
		B nullable.Value[string] `json:"b" validate:"required"`
		C nullable.Value[string] `json:"c" validate:"max=2"`
		D *string                `json:"d" validate:"min=2"`
		E int                    `json:"e" validate:"required"`
		F string                 `json:"f" validate:"required"`
	}

	valid, errs := validated(t, rulesOf(t, input{}), map[string]any{"a": "", "b": nil, "c": nil, "e": nil})
	equal(t, errs, validation.Errors{
		"a": {"The a field is required."}, "e": {"The e field is required."}, "f": {"The f field is required."},
	})
	equal(t, []any{valid["b"], valid["c"]}, []any{nil, nil})

	_, errs = validated(t, rulesOf(t, input{}), map[string]any{"a": "x", "b": "", "d": nil, "e": 0, "f": "x"})
	equal(t, errs, validation.Errors{"b": {"The b field is required."}, "d": {"The d field must not be null."}})
}

// change holds an optional text for each rule that an empty one breaks, then two that take it.
type change struct {
	Name   *string                `json:"name" validate:"min=1"`
	Email  *string                `json:"email" validate:"email"`
	Site   nullable.Value[string] `json:"site" validate:"url"`
	Key    *string                `json:"key" validate:"uuid"`
	Born   *string                `json:"born" validate:"date"`
	Seen   *time.Time             `json:"seen"`
	Role   *string                `json:"role" validate:"oneof=admin user"`
	Bio    *string                `json:"bio" validate:"max=3"`
	Labels []string               `json:"labels"`
}

func TestAnEmptyTextIsAValueThatEachRuleChecks(t *testing.T) {
	rules := rulesOf(t, change{})

	for field, want := range map[string]string{
		"name": "must be at least 1 characters", "email": "must be a valid email address",
		"site": "must be a valid http or https URL", "key": "must be a UUID", "born": "must be a date such as 2026-12-31",
		"seen": "must be a date and time such as 2026-12-31T20:00:00Z", "role": "must be one of: admin, user",
	} {
		_, errs := validated(t, rules, map[string]any{field: ""})
		equal(t, errs, validation.Errors{field: {"The " + field + " field " + want + "."}})
	}

	valid, errs := validated(t, rules, map[string]any{"bio": "", "labels": []any{""}})
	equal(t, errs, validation.Errors{})
	equal(t, valid, map[string]any{"bio": "", "labels": []any{""}})
}

// line is a struct inside an order.
type line struct {
	SKU      string `json:"sku" validate:"required,max=8"`
	Quantity int    `json:"quantity" validate:"min=1"`
}

// audited is embedded in an order: its fields are those of the order.
type audited struct {
	Reason string `json:"reason" validate:"max=3"`
}

// order holds structs in a struct, a list and a map.
type order struct {
	audited

	Main   line               `json:"main" validate:"required"`
	Lines  []line             `json:"lines" validate:"min=1"`
	Spare  map[string]*line   `json:"spare"`
	Prices map[string]float64 `json:"prices"`
}

func TestTheRulesOfANestedStructAreCheckedWithThePathOfTheField(t *testing.T) {
	_, errs := validated(t, rulesOf(t, order{}), map[string]any{
		"main": map[string]any{"quantity": 0}, "reason": "lost", "prices": map[string]any{"ada": "free"},
		"lines": []any{map[string]any{"sku": "a"}, map[string]any{"sku": 7}, "b", nil},
		"spare": map[string]any{"b": map[string]any{"sku": ""}, "a": map[string]any{"sku": "a\x00"}},
	})

	equal(t, errs, validation.Errors{
		"main.sku":      {"The main.sku field is required."},
		"main.quantity": {"The main.quantity field must be at least 1."},
		"lines.1.sku":   {"The lines.1.sku field must be a string."},
		"lines.2":       {"The lines.2 field must be an object."},
		"lines.3":       {"The lines.3 field must not be null."},
		"spare.a.sku":   {"The spare.a.sku field must be UTF-8 text without a NUL character."},
		"spare.b.sku":   {"The spare.b.sku field is required."},
		"prices.ada":    {"The prices.ada field must be a number."},
		"reason":        {"The reason field must be at most 3 characters."},
	})
}

func TestANestedStructKeepsItsDeclaredFieldsOnly(t *testing.T) {
	valid, errs := validated(t, rulesOf(t, order{}), map[string]any{
		"main": map[string]any{"sku": "a", "admin": true}, "lines": []any{map[string]any{"sku": "b", "admin": true}},
	})

	equal(t, errs, validation.Errors{})
	equal(t, valid, map[string]any{"main": map[string]any{"sku": "a"}, "lines": []any{map[string]any{"sku": "b"}}})
}

// search is a query string with each kind.
type search struct {
	ID     int                   `json:"id"`
	Price  float64               `json:"price"`
	Active bool                  `json:"active"`
	Name   string                `json:"name"`
	Page   int                   `json:"page"`
	Rank   int                   `json:"rank"`
	Empty  string                `json:"empty"`
	Tags   []string              `json:"tags"`
	IDs    []int                 `json:"ids"`
	Ratios []float64             `json:"ratios"`
	Flags  nullable.Value[[]int] `json:"flags"`
	Unsent []int                 `json:"unsent"`
}

func TestCastReadsATextByTheKindOfItsField(t *testing.T) {
	got := rulesOf(t, search{}).Cast(map[string][]string{
		"id": {"3"}, "price": {"9.5"}, "active": {"false"}, "name": {"7", "8"}, "page": {"+1"}, "rank": {""},
		"empty": {""}, "tags": {"7", "", "a,b"}, "ids": {"1", "x", "01", "1.0"},
		"ratios": {"0.5", "1e3", "NaN", "0x1p3", "01.5"}, "flags": {""}, "unknown": {"1"},
	})

	equal(t, got, map[string]any{
		"id": 3, "price": 9.5, "active": false, "name": "8", "page": "+1", "empty": "", "tags": []any{"7", "a,b"},
		"ids": []any{1, "x", "01", "1.0"}, "ratios": []any{0.5, 1000.0, "NaN", "0x1p3", "01.5"}, "flags": []any{},
	})
}

func TestAnUploadedImageIsKnownByItsContent(t *testing.T) {
	rules := rulesOf(t, portrait{})

	for size, want := range map[int]validation.Errors{
		100: {}, 1024: {}, 2048: {"photo": {"The photo field must be at most 1 KB."}},
		0: {"photo": {"The photo field must be a JPEG, PNG, GIF or WebP image."}},
	} {
		file, _ := upload(t, png(size))
		_, errs := validated(t, rules, map[string]any{"photo": file})
		equal(t, errs, want)
	}

	_, errs := validated(t, rules, map[string]any{"photo": "x", "notes": "x"})
	equal(t, errs, validation.Errors{
		"photo": {"The photo field must be a JPEG, PNG, GIF or WebP image."},
		"notes": {"The notes field must be an uploaded file."},
	})
}

func TestAnUploadThatCannotBeReadIsAnError(t *testing.T) {
	removed, removeTemporary := upload(t, png(100))
	removeTemporary()

	_, _, err := rulesOf(t, portrait{}).Validate(map[string]any{"photo": removed})
	if err == nil || !strings.Contains(err.Error(), "cannot be opened") {
		t.Errorf("a removed file: error = %v, want the error of the disk", err)
	}
}
