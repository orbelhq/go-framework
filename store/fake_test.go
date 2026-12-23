package store_test

import (
	"reflect"
	"regexp"
	"slices"
	"testing"

	"github.com/orbelhq/go-framework/v3/store"
)

func TestFakeValuesAreTheSameEveryTime(t *testing.T) {
	one, other, fake := &store.Fake{}, &store.Fake{}, &store.Fake{}
	got := []bool{
		one.Name() == other.Name(), one.Email() == other.Email(),
		regexp.MustCompile(`^[a-z]+\.\d+@example\.com$`).MatchString(fake.Email()),
		regexp.MustCompile(`^[A-Z][a-z]+( [a-z]+){3}\.$`).MatchString(fake.Sentence(4)),
		regexp.MustCompile(`^2026-\d\d-\d\d$`).MatchString(fake.Date()),
		fake.Number(5, 5) == 5, store.Pick(fake, []string{"draft"}) == "draft",
	}

	if slices.Contains(got, false) {
		t.Errorf("same name, same email, valid email, sentence, date, number, pick = %v, want all true", got)
	}

	_ = fake.Bool()
}

func TestFakeValuesDoNotChangeFromOneVersionToTheNext(t *testing.T) {
	// The seeds of a project fill the same rows after an upgrade of Orbel.
	fake, numbers := &store.Fake{}, &store.Fake{}
	name := fake.Name()
	got := []any{name, repeat(6, fake.Bool), repeat(4, func() int { return numbers.Number(10, 12) })}

	want := []any{"Linus Kim", []bool{true, true, true, true, true, false}, []int{11, 10, 12, 12}}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("Name, Bool, Number(10, 12) = %v, want %v", got, want)
	}
}

func TestAPageStartsAfterThePreviousOnes(t *testing.T) {
	if offset := (store.PageRequest{Number: 3, Size: 20}).Offset(); offset != 40 {
		t.Errorf("Offset of page 3 = %d, want 40", offset)
	}
}

func TestPickOfNoValueIsTheZeroValue(t *testing.T) {
	if got := store.Pick(&store.Fake{}, []string{}); got != "" {
		t.Errorf("Pick = %q, want the zero value", got)
	}
}

// repeat is the next n values.
func repeat[T any](n int, next func() T) []T {
	values := make([]T, n)

	for i := range values {
		values[i] = next()
	}

	return values
}
