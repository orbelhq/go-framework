package orbel

import (
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/orbelhq/go-framework/v3/store"
)

// problemResponse refers to the response of every error, in the components of the document.
func problemResponse() JSON {
	return JSON{"$ref": "#/components/responses/Problem"}
}

// problemSchema describes the problem details that every error answers (RFC 9457); errors comes with a 422.
func problemSchema() JSON {
	return JSON{
		"type":     "object",
		"required": []string{"type", "title", "status"},
		"properties": JSON{
			"type":   JSON{"type": "string", "examples": []any{"about:blank"}},
			"title":  JSON{"type": "string", "examples": []any{"Unprocessable Content"}},
			"status": JSON{"type": "integer", "examples": []any{422}},
			"detail": JSON{"type": "string", "examples": []any{"The request is invalid."}},
			"instance": JSON{
				"type": "string", "format": "uri-reference", "examples": []any{instanceOf("K3V6ZQ1W8N")},
			},
			"errors": JSON{
				"type":                 "object",
				"additionalProperties": JSON{"type": "array", "items": JSON{"type": "string"}},
				"examples":             []any{JSON{"email": []string{"The email field is required."}}},
			},
		},
	}
}

// OpenAPI is the OpenAPI 3.1 document of the routes: paths, parameters, bodies from the rules, answers from the types
// of the handlers, errors. Its version is APP_VERSION, 1.0.0 by default.
func (a *App) OpenAPI() JSON {
	paths := JSON{}

	for _, route := range a.typedRoutes() {
		operationsAt(paths, publicPath(route.segments))[strings.ToLower(route.Method)] = route.operation()
	}

	return JSON{
		"openapi":    "3.1.0",
		"info":       JSON{"title": a.config.Name, "version": a.config.Version},
		"paths":      paths,
		"components": components(),
	}
}

// typedRoutes are the routes whose handler tells what it takes and answers: all but those of App.Handle.
func (a *App) typedRoutes() []*mountedRoute {
	return slices.DeleteFunc(slices.Clone(a.routes), func(route *mountedRoute) bool { return route.raw != nil })
}

// components are what the operations refer to: the session, the problem and the position of a page.
func components() JSON {
	meta, _ := schemaOf(metaType)

	return JSON{
		"securitySchemes": JSON{"Session": JSON{"type": "http", "scheme": "bearer"}},
		"schemas":         JSON{"Problem": problemSchema(), "PageMeta": meta},
		"responses": JSON{"Problem": JSON{
			"description": "An error, as problem details (RFC 9457)",
			"content":     JSON{"application/problem+json": JSON{"schema": JSON{"$ref": "#/components/schemas/Problem"}}},
		}},
	}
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

// operation is the route as an OpenAPI operation: its name, its input, its session and its answers.
func (route *mountedRoute) operation() JSON {
	operation := JSON{"operationId": route.operationName(), "responses": route.responses()}

	if route.summary != "" {
		operation["summary"] = route.summary
	}

	parameters := slices.Concat(route.pathParameters(), route.queryParameters(), route.sentHeaders())
	if len(parameters) > 0 {
		operation["parameters"] = parameters
	}

	if len(route.input.body.rules) > 0 {
		operation["requestBody"] = route.requestBody()
	}

	if route.guards.requiresSession {
		operation["security"] = []JSON{{"Session": []string{}}}
	}

	return operation
}

// requestBody is the body of the route, as JSON, or as a multipart form when a field is a file.
func (route *mountedRoute) requestBody() JSON {
	media := "application/json"
	if route.takesFiles() {
		media = "multipart/form-data"
	}

	return JSON{"required": true, "content": JSON{media: JSON{"schema": route.input.body.rules.Schema()}}}
}

// pathParameters are the parameters of the path.
func (route *mountedRoute) pathParameters() []JSON {
	var parameters []JSON

	for _, parameter := range parametersOf(route.segments) {
		parameters = append(parameters, JSON{
			"name": parameter.name, "in": "path", "required": true, "schema": parameterKinds[parameter.kind].schema,
		})
	}

	return parameters
}

// queryParameters are the query fields of the input, then ?page= and ?per_page= on a route that answers a page.
func (route *mountedRoute) queryParameters() []JSON {
	var parameters []JSON

	for _, field := range route.input.query.rules {
		parameters = append(parameters, JSON{
			"name": field.Name, "in": "query", "required": field.Required, "schema": field.Schema(),
		})
	}

	if route.output.isPaginated {
		parameters = append(parameters,
			JSON{"name": "page", "in": "query", "required": false, "schema": pageSchema()},
			JSON{"name": "per_page", "in": "query", "required": false, "schema": pageSizeSchema()})
	}

	return parameters
}

// sentHeaders are the headers that the route reads: If-Match when it checks one, and the key of an Idempotent route.
func (route *mountedRoute) sentHeaders() []JSON {
	var headers []JSON

	if route.precondition != unchecked {
		headers = append(headers, JSON{
			"name": "If-Match", "in": "header", "required": route.precondition == required, "schema": JSON{"type": "string"},
			"description": "The ETag of the version that the client read: 412 when it is no longer the current one.",
		})
	}

	if route.isIdempotent {
		headers = append(headers, JSON{
			"name": "Idempotency-Key", "in": "header", "required": true, "schema": JSON{"type": "string"},
			"description": "A new UUID for each operation, and the same one to try it again: the answer is then the first one.",
		})
	}

	return headers
}

// answeredHeaders are the headers of the success: those of Orbel, and those that the route describes.
func (route *mountedRoute) answeredHeaders() JSON {
	descriptions := map[string]string{}
	if route.hasTag() {
		descriptions["ETag"] = "The version, for If-Match and If-None-Match."
	}

	if route.isIdempotent {
		descriptions[replayedHeader] = "true when the answer is the one that the Idempotency-Key already got."
	}

	maps.Copy(descriptions, route.output.headers)
	maps.Copy(descriptions, route.headers)

	headers := JSON{}
	for name, description := range descriptions {
		headers[name] = JSON{"description": description, "schema": JSON{"type": "string"}}
	}

	return headers
}

// hasTag tells whether the success names a version: that of a GET, of a change and of a creation, and that of an action
// when it is Versioned, not that of a DELETE.
func (route *mountedRoute) hasTag() bool {
	shown := route.output

	switch {
	case shown.status == http.StatusCreated:
		return shown.body != nil
	case shown.status != http.StatusOK || route.Method == http.MethodDelete:
		return false
	case route.Method == http.MethodPost:
		return shown.body.Implements(versionedType)
	}

	return true
}

// queryNames are the names of the query parameters.
func (route *mountedRoute) queryNames() []string {
	var names []string

	for _, field := range route.input.query.rules {
		names = append(names, field.Name)
	}

	if route.output.isPaginated {
		names = append(names, "page", "per_page")
	}

	return names
}

// pageSchema is the schema of ?page=.
func pageSchema() JSON {
	return JSON{"type": "integer", "minimum": 1, "maximum": maxPage, "default": 1}
}

// pageSizeSchema is the schema of ?per_page=.
func pageSizeSchema() JSON {
	return JSON{"type": "integer", "minimum": 1, "maximum": store.MaxPageSize, "default": store.DefaultPageSize}
}

// responses are the success that the type of the handler tells, and the errors that the route can answer.
func (route *mountedRoute) responses() JSON {
	responses := JSON{"default": problemResponse()}
	success := route.output.success()

	if headers := route.answeredHeaders(); len(headers) > 0 {
		success["headers"] = headers
	}

	responses[strconv.Itoa(route.output.status)] = success

	for status, isPossible := range route.problems() {
		if isPossible {
			responses[status] = problemResponse()
		}
	}

	return responses
}

// problems tells which problems the route itself makes possible, by status.
func (route *mountedRoute) problems() map[string]bool {
	return map[string]bool{
		"400": route.isIdempotent || len(route.input.body.rules) > 0 || route.output.isPaginated,
		"401": route.guards.requiresSession,
		"404": len(parametersOf(route.segments)) > 0,
		"409": route.isIdempotent,
		"412": route.precondition != unchecked,
		"428": route.precondition == required,
		"422": route.isIdempotent || len(route.input.body.rules)+len(route.input.query.rules) > 0,
	}
}

// success is the answer of the output, with the schema of its envelope when it has a body.
func (o output) success() JSON {
	if o.body == nil {
		return JSON{"description": http.StatusText(o.status)}
	}

	body, _ := schemaOf(o.body)
	properties, required := JSON{"data": body}, []string{"data"}

	if o.isPaginated {
		properties["meta"] = JSON{"$ref": "#/components/schemas/PageMeta"}
		required = append(required, "meta")
	}

	schema := JSON{"type": "object", "required": required, "properties": properties}

	return JSON{
		"description": http.StatusText(o.status),
		"content":     JSON{"application/json": JSON{"schema": schema}},
	}
}
