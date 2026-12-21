package orbel

import (
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/orbelhq/go-framework/internal/validation"
)

// schemaTypes gives the JSON schema type of a validation rule, in the order they are looked for.
var schemaTypes = [][2]string{
	{"string", "string"}, {"email", "string"}, {"url", "string"}, {"date", "string"}, {"datetime", "string"},
	{"uuid", "string"},
	{"file", "string"}, {"image", "string"}, {"integer", "integer"}, {"numeric", "number"},
	{"boolean", "boolean"}, {"array", "array"},
}

var formats = map[string]string{
	"email": "email", "url": "uri", "date": "date", "datetime": "date-time", "uuid": "uuid", "file": "binary",
	"image": "binary",
}

var problemResponse = JSON{"$ref": "#/components/responses/Problem"}

// problemSchema describes the problem details that every error answers (RFC 9457); errors comes with a 422.
var problemSchema = JSON{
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
		"info":    JSON{"title": a.Name, "version": a.Env.Get("APP_VERSION", "1.0.0")},
		"paths":   paths,
		"components": JSON{
			"schemas": JSON{"Problem": problemSchema},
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
	writes := []string{http.MethodPost, http.MethodPut, http.MethodPatch}
	hasBody := len(route.rules) > 0 && slices.Contains(writes, route.Method)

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

	for _, name := range slices.Sorted(maps.Keys(route.rules)) {
		required, schema := fieldSchema(route.rules[name])
		parameters = append(parameters, JSON{"name": name, "in": "query", "required": required, "schema": schema})
	}

	if route.lists() {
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
		name, isParam := parameter(segment)

		if !isParam {
			continue
		}

		schema := JSON{"type": "string"}

		if isID(name) {
			schema = JSON{"type": "integer"}
		}

		parameters = append(parameters, JSON{"name": name, "in": "path", "required": true, "schema": schema})
	}

	return parameters
}

func (route *Route) responses() JSON {
	responses := JSON{"default": problemResponse}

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
		responses["404"] = problemResponse
	}

	if len(route.rules) > 0 {
		responses["422"] = problemResponse
	}

	if route.lists() {
		responses["400"] = problemResponse
	}
}

func bodySchema(rules validation.Rules) JSON {
	properties := JSON{}
	required := []string{}

	for _, name := range slices.Sorted(maps.Keys(rules)) {
		isRequired, schema := fieldSchema(rules[name])
		properties[name] = schema

		if isRequired {
			required = append(required, name)
		}
	}

	schema := JSON{"type": "object", "properties": properties}

	if len(required) > 0 {
		schema["required"] = required
	}

	return schema
}

// fieldSchema turns "required|string|max:80" into a JSON schema, and tells whether the field is required.
func fieldSchema(rule string) (bool, JSON) {
	rules := map[string][]string{}

	for _, parsed := range validation.Parse(rule) {
		rules[parsed.Name] = parsed.Arguments
	}

	kind := schemaType(rules)
	schema := JSON{"type": nullable(kind, rules)}

	for name, format := range formats {
		if _, ok := rules[name]; ok {
			schema["format"] = format
		}
	}

	if values, ok := rules["in"]; ok {
		schema["enum"] = values
	}

	maps.Copy(schema, bounds(kind, rules))
	_, required := rules["required"]

	return required, schema
}

func nullable(kind string, rules map[string][]string) any {
	if _, ok := rules["nullable"]; ok {
		return []string{kind, "null"}
	}

	return kind
}

// schemaType is the JSON schema type of the rules. Every field has the rule of its Go type, so one always matches.
func schemaType(rules map[string][]string) string {
	match := slices.IndexFunc(schemaTypes, func(pair [2]string) bool {
		_, ok := rules[pair[0]]

		return ok
	})

	return schemaTypes[match][1]
}

// mediaType is multipart/form-data when a field is a file, application/json otherwise.
func mediaType(rules validation.Rules) string {
	for _, rule := range rules {
		for _, parsed := range validation.Parse(rule) {
			if parsed.Name == "file" || parsed.Name == "image" {
				return "multipart/form-data"
			}
		}
	}

	return "application/json"
}

// bounds turns min and max into minLength, minItems or minimum, depending on the type; the size of a file is told
// in its description.
func bounds(kind string, rules map[string][]string) JSON {
	_, file := rules["file"]
	_, image := rules["image"]

	if file || image {
		if limit := rules["max"]; len(limit) == 1 {
			return JSON{"description": "At most " + limit[0] + " KB"}
		}

		return JSON{}
	}

	keys := map[string][2]string{
		"string": {"minLength", "maxLength"}, "array": {"minItems", "maxItems"},
		"integer": {"minimum", "maximum"}, "number": {"minimum", "maximum"},
	}[kind]
	result := JSON{}

	for i, name := range []string{"min", "max"} {
		if arguments := rules[name]; keys[i] != "" && len(arguments) == 1 {
			if number, err := strconv.ParseFloat(arguments[0], 64); err == nil {
				result[keys[i]] = number
			}
		}
	}

	return result
}
