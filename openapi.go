package orbel

import (
	"net/http"
	"strings"

	"github.com/orbelhq/go-framework/internal/validation"
)

// problemResponse refers to the response of every error, in the components of the document.
func problemResponse() JSON {
	return JSON{"$ref": "#/components/responses/Problem"}
}

// problemSchema describes the problem details that every error answers (RFC 9457); errors comes with a 422. It is
// a new value at each call: a document never shares it.
func problemSchema() JSON {
	return JSON{
		"type":     "object",
		"required": []string{"type", "title", "status"},
		"properties": JSON{
			"type":   JSON{"type": "string", "examples": []any{"about:blank"}},
			"title":  JSON{"type": "string", "examples": []any{"Unprocessable Content"}},
			"status": JSON{"type": "integer", "examples": []any{422}},
			"detail": JSON{"type": "string", "examples": []any{"The request is invalid."}},
			"errors": JSON{
				"type":                 "object",
				"additionalProperties": JSON{"type": "array", "items": JSON{"type": "string"}},
				"examples":             []any{JSON{"email": []string{"The email field is required."}}},
			},
		},
	}
}

// OpenAPI is the OpenAPI 3.1 document of the routes: paths, parameters, bodies from the rules, errors. Its version
// is APP_VERSION, 1.0.0 by default.
func (a *App) OpenAPI() JSON {
	paths := JSON{}

	for _, route := range a.routes {
		operations, _ := paths[route.Path].(JSON)

		if operations == nil {
			operations = JSON{}
			paths[route.Path] = operations
		}

		operations[strings.ToLower(route.Method)] = route.operation()
	}

	return JSON{
		"openapi": "3.1.0",
		"info":    JSON{"title": a.config.Name, "version": a.config.Version},
		"paths":   paths,
		"components": JSON{
			"schemas": JSON{"Problem": problemSchema()},
			"responses": JSON{"Problem": JSON{
				"description": "An error, as problem details (RFC 9457)",
				"content": JSON{"application/problem+json": JSON{
					"schema": JSON{"$ref": "#/components/schemas/Problem"},
				}},
			}},
		},
	}
}

func (route *Route) operation() JSON {
	operation := JSON{"responses": route.responses()}
	parameters := route.pathParameters()
	hasBody := len(route.rules) > 0 && takesBody(route.Method)

	if route.summary != "" {
		operation["summary"] = route.summary
	}

	if hasBody {
		content := JSON{mediaType(route.rules): JSON{"schema": bodySchema(route.rules)}}
		operation["requestBody"] = JSON{"required": true, "content": content}
	} else {
		parameters = append(parameters, route.queryParameters()...)
	}

	if len(parameters) > 0 {
		operation["parameters"] = parameters
	}

	return operation
}

// queryParameters are the fields of the rules, then ?page= and ?per_page= on a list.
func (route *Route) queryParameters() []JSON {
	var parameters []JSON

	for _, field := range route.rules {
		parameters = append(parameters, JSON{
			"name": field.Name, "in": "query", "required": field.Required, "schema": field.Schema(),
		})
	}

	if route.paginated {
		pages := pageParameters()

		for _, name := range []string{"page", "per_page"} {
			parameters = append(parameters, JSON{"name": name, "in": "query", "required": false, "schema": pages[name]})
		}
	}

	return parameters
}

func (route *Route) pathParameters() []JSON {
	var parameters []JSON

	for _, segment := range route.segments {
		if segment.name == "" {
			continue
		}

		schema := JSON{"type": "string"}

		if segment.integer {
			schema = JSON{"type": "integer"}
		}

		parameters = append(parameters, JSON{"name": segment.name, "in": "path", "required": true, "schema": schema})
	}

	return parameters
}

func (route *Route) responses() JSON {
	responses := JSON{"default": problemResponse()}

	switch route.Method {
	case http.MethodPost:
		responses["201"] = JSON{"description": "Created"}
	case http.MethodDelete:
		responses["204"] = JSON{"description": "No content"}
	default:
		responses["200"] = JSON{"description": "Success, in the data envelope"}
	}

	if schema := route.responseSchema(); schema != nil {
		for _, status := range []string{"200", "201"} {
			if response, ok := responses[status].(JSON); ok {
				response["content"] = JSON{"application/json": JSON{"schema": schema}}
			}
		}
	}

	route.addProblems(responses)

	return responses
}

// addProblems adds the errors the route can answer: 404 on a path with a parameter, 422 with rules, 400 for a page
// out of range.
func (route *Route) addProblems(responses JSON) {
	if strings.Contains(route.Path, "{") {
		responses["404"] = problemResponse()
	}

	if len(route.rules) > 0 {
		responses["422"] = problemResponse()
	}

	if route.paginated {
		responses["400"] = problemResponse()
	}
}

func bodySchema(rules validation.Rules) JSON {
	properties := JSON{}
	required := []string{}

	for _, field := range rules {
		properties[field.Name] = field.Schema()

		if field.Required {
			required = append(required, field.Name)
		}
	}

	schema := JSON{"type": "object", "properties": properties}

	if len(required) > 0 {
		schema["required"] = required
	}

	return schema
}

// mediaType is multipart/form-data when a field is a file, application/json otherwise.
func mediaType(rules validation.Rules) string {
	if rules.TakesFiles() {
		return "multipart/form-data"
	}

	return "application/json"
}

// takesBody tells whether the input of a route of the method is its body: POST, PUT and PATCH.
func takesBody(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch:
		return true
	}

	return false
}
