package noun_test

import (
	"maps"
	"testing"

	"github.com/orbelhq/go-framework/v3/internal/noun"
)

func TestPlural(t *testing.T) {
	want := map[string]string{
		"user": "users", "category": "categories", "order_item": "order_items", "day": "days", "address": "addresses",
		"box": "boxes", "match": "matches", "wish": "wishes", "waltz": "waltzes", "y": "ys", "key": "keys",
	}

	if got := applied(want, noun.Plural); !maps.Equal(got, want) {
		t.Errorf("Plural = %v, want %v", got, want)
	}
}

func TestSingular(t *testing.T) {
	want := map[string]string{
		"users": "user", "categories": "category", "addresses": "address", "boxes": "box", "matches": "match",
		"waltzes": "waltz", "buses": "bus", "statuses": "status",
		"days": "day", "keys": "key", "order_items": "order_item", "notes": "note", "phones": "phone",
	}

	if got := applied(want, noun.Singular); !maps.Equal(got, want) {
		t.Errorf("Singular = %v, want %v", got, want)
	}
}

func TestIsSnake(t *testing.T) {
	want := map[string]bool{
		"users": true, "order_items": true, "v2_logs": true, "a": true,
		"": false, "Users": false, "2users": false, "_users": false, "order-items": false,
		"users.json": false, "../users": false, "usérs": false,
	}

	if got := applied(want, noun.IsSnake); !maps.Equal(got, want) {
		t.Errorf("IsSnake = %v, want %v", got, want)
	}
}

// applied is the result of the function for each key of want.
func applied[V any](want map[string]V, function func(string) V) map[string]V {
	got := make(map[string]V, len(want))

	for word := range want {
		got[word] = function(word)
	}

	return got
}
