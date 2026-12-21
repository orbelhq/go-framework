package orbel

import (
	"encoding/json"
	"reflect"

	"github.com/orbelhq/go-framework/store"
)

// Returns gives the example of the response of the route in the OpenAPI document. The schema comes from the
// output type of the handler, or from the example when the handler returns any or a *Response. A handler that
// answers a store.Page documents the items of its page, with its meta, and takes the items as example:
//
//	orbel.Get(r, "/users/{id}", user.Get).Returns(users.Response{ID: 1, Name: "Ada"})
//	orbel.Get(r, "/users", user.List).Returns([]users.Response{{ID: 1, Name: "Ada"}})
func (route *Route) Returns(example any) *Route {
	route.example = example

	return route
}

// pageParameters are the schemas of ?page= and ?per_page=.
func pageParameters() map[string]JSON {
	return map[string]JSON{
		"page":     {"type": "integer", "minimum": 1, "default": 1},
		"per_page": {"type": "integer", "minimum": 1, "maximum": store.MaxPageSize, "default": store.DefaultPageSize},
	}
}

// responseSchema is the schema of the data envelope, nil when neither the output of the handler nor an example
// tells it, or for a type that JSON cannot hold. The schema comes from the Go type of the output, else of the
// example, never from its values: a nil pointer is the nullable schema of what it points to, an empty slice still
// has its items. The example itself is given as is.
func (route *Route) responseSchema() JSON {
	value := route.schemaValue()
	if !value.IsValid() {
		return nil
	}

	schema, ok := valueSchema(value, map[reflect.Type]bool{})
	if !ok {
		return nil
	}

	addExample(schema, route.example)

	return JSON{"type": "object", "properties": route.envelope(schema)}
}

// schemaValue is the value whose type the schema reads: a zero output of the handler, else the example.
func (route *Route) schemaValue() reflect.Value {
	if route.output != nil {
		return reflect.Zero(route.output)
	}

	return reflect.ValueOf(route.example)
}

// envelope is the properties of the response: its data, and the meta of a page.
func (route *Route) envelope(schema JSON) JSON {
	if !route.paginated {
		return JSON{"data": schema}
	}

	meta, _ := valueSchema(reflect.ValueOf(store.Meta{}), map[reflect.Type]bool{})

	return JSON{"data": schema, "meta": meta}
}

// addExample gives the schema its example, or the first element of a list to the schema of its elements.
func addExample(schema JSON, example any) {
	sample, ok := decoded(example)
	if !ok {
		return
	}

	if reflect.ValueOf(example).Kind() != reflect.Slice {
		schema["examples"] = []any{sample}

		return
	}

	addElementExample(schema, sample)
}

// addElementExample gives the first element of a decoded list to the schema of the elements, if there is one.
func addElementExample(schema JSON, sample any) {
	elements, _ := sample.([]any)
	elementSchema, hasElements := schema["items"].(JSON)

	if len(elements) == 0 || !hasElements {
		return
	}

	elementSchema["examples"] = []any{elements[0]}
}

// decoded is the example as JSON reads it back, for the examples of the schema; false without an example.
func decoded(example any) (any, bool) {
	if example == nil {
		return nil, false
	}

	encoded, err := json.Marshal(example)
	if err != nil {
		return nil, false
	}

	var sample any

	return sample, json.Unmarshal(encoded, &sample) == nil
}
