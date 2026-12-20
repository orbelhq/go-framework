package noun_test

import (
	"testing"

	"github.com/orbelhq/go-framework/internal/noun"
)

func TestPlural(t *testing.T) {
	for word, want := range map[string]string{
		"user": "users", "category": "categories", "order_item": "order_items", "day": "days", "address": "addresses",
		"box": "boxes", "match": "matches", "wish": "wishes", "waltz": "waltzes", "y": "ys", "key": "keys",
	} {
		if got := noun.Plural(word); got != want {
			t.Errorf("Plural(%q) = %q, want %q", word, got, want)
		}
	}
}

func TestSingular(t *testing.T) {
	for plural, want := range map[string]string{
		"users": "user", "categories": "category", "addresses": "address", "boxes": "box", "matches": "match",
		"waltzes": "waltz", "buses": "bus", "statuses": "status",
		"days": "day", "keys": "key", "order_items": "order_item", "notes": "note", "phones": "phone",
	} {
		if got := noun.Singular(plural); got != want {
			t.Errorf("Singular(%q) = %q, want %q", plural, got, want)
		}
	}
}
