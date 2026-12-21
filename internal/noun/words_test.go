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

func TestIsSnake(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"users", true}, {"order_items", true}, {"v2_logs", true}, {"a", true},
		{"", false}, {"Users", false}, {"2users", false}, {"_users", false}, {"order-items", false},
		{"users.json", false}, {"../users", false}, {"usérs", false},
	}

	for _, test := range tests {
		if got := noun.IsSnake(test.name); got != test.want {
			t.Errorf("IsSnake(%q) = %v, want %v", test.name, got, test.want)
		}
	}
}
