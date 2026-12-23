package orbel

import (
	"maps"
	"net/http"
	"slices"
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

// success200, success201 and success204 are the status and the description of the successes that a route answers.
var (
	success200 = [2]string{"200", "Success, in the data envelope"}
	success201 = [2]string{"201", "Created"}
	success204 = [2]string{"204", "No content"}
)

// OpenAPI is the OpenAPI 3.1 document of the routes: paths, parameters, bodies from the rules, errors. Its version
// is APP_VERSION, 1.0.0 by default.
func (a *App) OpenAPI() JSON {
	return JSON{
		"openapi":    "3.1.0",
		"info":       JSON{"title": a.config.Name, "version": a.config.Version},
		"paths":      a.paths(),
		"components": components(),
	}
}

// components are the problem schema and response that every operation refers to.
func components() JSON {
	return JSON{
		"schemas": JSON{"Problem": problemSchema()},
		"responses": JSON{"Problem": JSON{
			"description": "An error, as problem details (RFC 9457)",
			"content": JSON{"application/problem+json": JSON{
				"schema": JSON{"$ref": "#/components/schemas/Problem"},
			}},
		}},
	}
}

// paths are the operations of each path, by method.
func (a *App) paths() JSON {
	paths := JSON{}

	for _, route := range a.routes {
		operationsAt(paths, route.Path)[strings.ToLower(route.Method)] = route.operation()
	}

	return paths
}

// operationsAt is the operations of the path, added to the paths when it has none yet.
func operationsAt(paths JSON, path string) JSON {
	operations, found := paths[path].(JSON)
	if !found {
		operations = JSON{}
		paths[path] = operations
	}

	return operations
}

// operation is the route as an OpenAPI operation: its summary, input and responses.
func (route *Route) operation() JSON {
	operation := JSON{"responses": route.responses()}

	if route.summary != "" {
		operation["summary"] = route.summary
	}

	maps.Copy(operation, route.inputEntries())

	return operation
}

// inputEntries are the request body of a write with rules and the path parameters, or the path and query
// parameters.
func (route *Route) inputEntries() JSON {
	parameters := route.pathParameters()

	if route.hasBody() {
		return withParameters(JSON{"requestBody": route.requestBody()}, parameters)
	}

	return withParameters(JSON{}, slices.Concat(parameters, route.queryParameters()))
}

// withParameters adds the parameters to the entries, when there are some.
func withParameters(entries JSON, parameters []JSON) JSON {
	if len(parameters) > 0 {
		entries["parameters"] = parameters
	}

	return entries
}

// hasBody tells whether the input of the route is its body: a POST, PUT or PATCH with rules.
func (route *Route) hasBody() bool {
	return len(route.rules) > 0 && takesBody(route.Method)
}

// requestBody is the body of the route, as JSON or as a multipart form.
func (route *Route) requestBody() JSON {
	content := JSON{mediaType(route.rules): JSON{"schema": bodySchema(route.rules)}}

	return JSON{"required": true, "content": content}
}

// queryParameters are the fields of the rules, then ?page= and ?per_page= on a list.
func (route *Route) queryParameters() []JSON {
	parameters := make([]JSON, 0, len(route.rules))

	for _, field := range route.rules {
		parameters = append(parameters, JSON{
			"name": field.Name, "in": "query", "required": field.Required, "schema": field.Schema(),
		})
	}

	return slices.Concat(parameters, route.pageQuery())
}

// pageQuery are ?page= and ?per_page= on a list.
func (route *Route) pageQuery() []JSON {
	if !route.paginated {
		return nil
	}

	pages := pageParameters()

	return []JSON{
		{"name": "page", "in": "query", "required": false, "schema": pages["page"]},
		{"name": "per_page", "in": "query", "required": false, "schema": pages["per_page"]},
	}
}

func (route *Route) pathParameters() []JSON {
	var parameters []JSON

	for _, parameter := range route.parameters {
		schema := JSON{"type": parameter.schemaType()}
		parameters = append(parameters, JSON{"name": parameter.name, "in": "path", "required": true, "schema": schema})
	}

	return parameters
}

// responses are the success of the route, with the schema of its data, and the errors it can answer.
func (route *Route) responses() JSON {
	responses := JSON{"default": problemResponse()}
	success := route.successOf()
	responses[success[0]] = route.successResponse(success[0], success[1])
	route.addProblems(responses)

	return responses
}

// mayCreate tells whether the route is a POST that returns a *Response, as Created makes.
func (route *Route) mayCreate() bool {
	return route.success == responseType && route.Method == http.MethodPost
}

// successOf is the status and the description of the success of the route, which the output of its handler tells:
// 204 for None, 200 for a value. A *Response chooses its status when it answers: 201 is the most likely one of a POST.
func (route *Route) successOf() [2]string {
	switch {
	case route.success == noneType:
		return success204
	case route.mayCreate():
		return success201
	}

	return success200
}

// successResponse is the response of a success, with the schema of its data unless it is a 204.
func (route *Route) successResponse(status, description string) JSON {
	response := JSON{"description": description}

	if schema := route.responseSchema(); schema != nil && status != "204" {
		response["content"] = JSON{"application/json": JSON{"schema": schema}}
	}

	return response
}

// addProblems adds the errors the route can answer: 404 on a path with a parameter, 422 with rules, 400 for a page
// out of range, 409 for a write that a business rule or a stored row refuses.
func (route *Route) addProblems(responses JSON) {
	problems := map[string]bool{
		"404": strings.Contains(route.Path, "{"), "422": len(route.rules) > 0, "400": route.paginated,
		"409": !isReadMethod(route.Method),
	}
	maps.DeleteFunc(problems, func(_ string, answered bool) bool { return !answered })

	for status := range problems {
		responses[status] = problemResponse()
	}
}

// bodySchema is the object of the fields of the rules, with those that are required.
func bodySchema(rules validation.Rules) JSON {
	properties := JSON{}

	for _, field := range rules {
		properties[field.Name] = field.Schema()
	}

	schema := JSON{"type": "object", "properties": properties}

	if required := requiredNames(rules); len(required) > 0 {
		schema["required"] = required
	}

	return schema
}

// requiredNames are the names of the required fields, in the order of the rules.
func requiredNames(rules validation.Rules) []string {
	required := slices.DeleteFunc(slices.Clone(rules), func(field validation.Field) bool { return !field.Required })
	names := make([]string, len(required))

	for i, field := range required {
		names[i] = field.Name
	}

	return names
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
