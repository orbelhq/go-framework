package orbel

import (
	"encoding/json"
	"math"

	"github.com/orbelhq/go-framework/data"
)

// Returns documents the response of the route in the OpenAPI document with an example: its schema is read from
// the example. A slice documents a page, with its meta:
//
//	r.Get("/users/{id}", user.Get).Returns(users.Resource(users.User{ID: 1, Name: "Ada"}))
//	r.Get("/users", user.List).Returns([]orbel.JSON{users.Resource(users.User{ID: 1, Name: "Ada"})})
func (route *Route) Returns(example any) *Route {
	route.example = example

	return route
}

// responseSchema is the schema of the data envelope of the example, nil without example.
func (route *Route) responseSchema() JSON {
	if route.example == nil {
		return nil
	}

	encoded, err := json.Marshal(route.example)

	var sample any

	if err != nil || json.Unmarshal(encoded, &sample) != nil {
		return nil
	}

	properties := JSON{"data": withExample(schemaOf(sample), sample)}

	if items, ok := sample.([]any); ok {
		if len(items) > 0 {
			properties["data"] = JSON{"type": "array", "items": withExample(schemaOf(items[0]), items[0])}
		}

		meta := map[string]any{"page": 1, "per_page": data.DefaultSize, "total": 1, "last_page": 1}
		properties["meta"] = schemaOf(meta)
	}

	return JSON{"type": "object", "properties": properties}
}

func withExample(schema JSON, example any) JSON {
	if _, isList := example.([]any); !isList {
		schema["examples"] = []any{example}
	}

	return schema
}

// schemaOf is the JSON schema of a decoded JSON value: 1 is an integer, 1.5 a number.
func schemaOf(value any) JSON {
	switch typed := value.(type) {
	case map[string]any:
		properties := JSON{}

		for name, field := range typed {
			properties[name] = schemaOf(field)
		}

		return JSON{"type": "object", "properties": properties}
	case []any:
		return JSON{"type": "array"}
	case float64:
		if typed == math.Trunc(typed) {
			return JSON{"type": "integer"}
		}

		return JSON{"type": "number"}
	case int:
		return JSON{"type": "integer"}
	case string:
		return JSON{"type": "string"}
	case bool:
		return JSON{"type": "boolean"}
	}

	return JSON{"type": "null"}
}
