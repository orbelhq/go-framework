package store_test

import (
	"regexp"
	"slices"
	"testing"

	"github.com/orbelhq/go-framework/store"
)

func TestFakeValuesAreTheSameEveryTime(t *testing.T) {
	first, second := &store.Fake{}, &store.Fake{}

	if first.Name() != second.Name() || first.Email() != second.Email() {
		t.Error("two fakes made different values")
	}

	fake := &store.Fake{}
	checks := map[string]bool{
		"email":    regexp.MustCompile(`^[a-z]+\.\d+@example\.com$`).MatchString(fake.Email()),
		"sentence": regexp.MustCompile(`^[A-Z][a-z]+( [a-z]+){3}\.$`).MatchString(fake.Sentence(4)),
		"date":     regexp.MustCompile(`^2026-\d\d-\d\d$`).MatchString(fake.Date()),
		"number":   fake.Number(5, 5) == 5,
		"pick":     store.Pick(fake, []string{"draft"}) == "draft",
	}

	for name, ok := range checks {
		if !ok {
			t.Errorf("%s is not valid", name)
		}
	}

	_ = fake.Bool()
}

func TestFakeValuesDoNotChangeFromOneVersionToTheNext(t *testing.T) {
	// The seeds of a project fill the same rows after an upgrade of Orbel.
	fake := &store.Fake{}
	bools := []bool{}

	if name := fake.Name(); name != "Linus Kim" {
		t.Errorf("Name = %q, want Linus Kim", name)
	}

	for range 6 {
		bools = append(bools, fake.Bool())
	}

	if want := []bool{true, true, true, true, true, false}; !slices.Equal(bools, want) {
		t.Errorf("Bool = %v, want %v", bools, want)
	}

	numbers := &store.Fake{}
	got := []int{}

	for range 4 {
		got = append(got, numbers.Number(10, 12))
	}

	if want := []int{11, 10, 12, 12}; !slices.Equal(got, want) {
		t.Errorf("Number(10, 12) = %v, want %v", got, want)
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
