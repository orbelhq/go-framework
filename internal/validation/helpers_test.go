package validation_test

import (
	"context"
	"slices"
	"testing"

	"github.com/orbelhq/go-framework/internal/validation"
)

// fieldErrors validates the value of the field alone and returns the messages of the field, nil when it is valid.
// An error of the storage fails the test.
func fieldErrors(t *testing.T, v validation.Validator, rules validation.Rules, field string, value any) []string {
	t.Helper()

	_, errs, err := v.Validate(t.Context(), map[string]any{field: value}, rules, 0)
	if err != nil {
		t.Errorf("Validate(%v) = %v", value, err)
	}

	return errs[field]
}

// eachFieldErrors is the fieldErrors of each value.
func eachFieldErrors[K comparable](
	t *testing.T, v validation.Validator, rules validation.Rules, field string, values []K,
) map[K][]string {
	t.Helper()

	got := make(map[K][]string, len(values))

	for _, value := range values {
		got[value] = fieldErrors(t, v, rules, field, value)
	}

	return got
}

// panics tells whether the function panics.
func panics(function func()) (panicked bool) {
	defer func() { panicked = recover() != nil }()

	function()

	return false
}

// parsePanics tells whether Parse panics on the tag.
func parsePanics(tag string) bool {
	return panics(func() { validation.Parse("name", tag) })
}

// storage is a fake storage: it records the questions of the unique and exists rules and answers them. A value is
// free when free is set; a row of venues exists when its id is in existing.
type storage struct {
	asked    []any
	ids      []int
	existing []int
	free     bool
	err      error
}

func (s *storage) unique(_ context.Context, table, column string, value any, id int) (bool, error) {
	s.asked = append(s.asked, []any{table, column, value, id})

	return s.free, s.err
}

func (s *storage) exists(_ context.Context, table string, id int) (bool, error) {
	s.ids = append(s.ids, id)

	return table == "venues" && slices.Contains(s.existing, id), s.err
}
