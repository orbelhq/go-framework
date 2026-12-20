package data_test

import (
	"regexp"
	"testing"

	"github.com/orbelhq/go-framework/data"
)

func TestFakeValuesAreTheSameEveryTime(t *testing.T) {
	first, second := &data.Fake{}, &data.Fake{}

	if first.Name() != second.Name() || first.Email() != second.Email() {
		t.Error("two fakes made different values")
	}

	fake := &data.Fake{}
	checks := map[string]bool{
		"email":    regexp.MustCompile(`^[a-z]+\.\d+@example\.com$`).MatchString(fake.Email()),
		"sentence": regexp.MustCompile(`^[A-Z][a-z]+( [a-z]+){3}\.$`).MatchString(fake.Sentence(4)),
		"date":     regexp.MustCompile(`^2026-\d\d-\d\d$`).MatchString(fake.Date()),
		"number":   fake.Number(5, 5) == 5,
		"pick":     data.Pick(fake, []string{"draft"}) == "draft",
	}

	for name, ok := range checks {
		if !ok {
			t.Errorf("%s is not valid", name)
		}
	}

	_ = fake.Bool()
}
