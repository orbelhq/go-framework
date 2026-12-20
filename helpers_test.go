package orbel_test

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/orbeltest"
)

// check is one expectation on a response: a value of its JSON body or one of its headers.
type check func(t *testing.T, res *orbeltest.Response)

// want fails the test when the response has another status, 0 for any, or fails one of the checks.
func want(t *testing.T, res *orbeltest.Response, status int, checks ...check) {
	t.Helper()

	if status != 0 && res.Status != status {
		t.Errorf("status = %d, want %d; body: %s", res.Status, status, res.Body)
	}

	for _, c := range checks {
		c(t, res)
	}
}

// body checks the value at a dotted path of the JSON body: "data.0.name", "errors.email".
func body(path string, value any) check {
	return func(t *testing.T, res *orbeltest.Response) {
		t.Helper()

		if got := jsonPath(t, res, path); !reflect.DeepEqual(got, decoded(value)) {
			t.Errorf("%s = %v, want %v", path, got, value)
		}
	}
}

// header checks a header of the response.
func header(name, value string) check {
	return func(t *testing.T, res *orbeltest.Response) {
		t.Helper()

		if got := res.Header.Get(name); got != value {
			t.Errorf("header %s = %q, want %q", name, got, value)
		}
	}
}

// jsonPath is the value at a dotted path of the JSON body, nil when the path is missing.
func jsonPath(t *testing.T, res *orbeltest.Response, path string) any {
	t.Helper()

	var value any

	res.Decode(&value)

	for _, key := range strings.Split(path, ".") {
		switch node := value.(type) {
		case map[string]any:
			value = node[key]
		case []any:
			index, err := strconv.Atoi(key)

			if err != nil || index < 0 || index >= len(node) {
				return nil
			}

			value = node[index]
		default:
			return nil
		}
	}

	return value
}

// decoded gives a value the types of decoded JSON, so that 1 equals 1.0.
func decoded(value any) any {
	encoded, err := json.Marshal(value)

	if err != nil {
		return value
	}

	var result any

	_ = json.Unmarshal(encoded, &result)

	return result
}
