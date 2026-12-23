package orbel

import (
	"net/http"
	"reflect"
)

// None is the input of a route that takes none, and the output of a route that answers 204 No Content:
//
//	orbel.Delete(r, "/users/{id}", func(r *orbel.Request, _ orbel.None) (orbel.None, error) {
//		return orbel.None{}, store.Delete(r.Context(), r.ID())
//	})
type None struct{}

// HandlerFunc answers a route: it gets the validated input In, and returns Out, which goes in {"data": ...}, or an
// error. In is a struct with validate tags, read from the JSON body, a multipart form, or the query string of a
// GET; None takes no input. Out gives the schema of the response: a store.Page[T] answers a page and reads
// ?page= and ?per_page=, None and a nil pointer answer 204, and a *Response chooses its status and headers.
type HandlerFunc[In, Out any] func(r *Request, in In) (Out, error)

var (
	noneType      = reflect.TypeFor[None]()
	paginatedType = reflect.TypeFor[paginated]()
	responseType  = reflect.TypeFor[*Response]()
)

// Get declares a GET route: orbel.Get(r, "/users/{id}", user.Show). {id} and {..._id} only match integers.
func Get[In, Out any](r *Router, path string, handler HandlerFunc[In, Out]) *Route {
	return declare(r, http.MethodGet, path, handler)
}

// Post declares a POST route; a handler that creates a resource returns orbel.Created, for 201 with its Location.
func Post[In, Out any](r *Router, path string, handler HandlerFunc[In, Out]) *Route {
	return declare(r, http.MethodPost, path, handler)
}

// Put declares a PUT route.
func Put[In, Out any](r *Router, path string, handler HandlerFunc[In, Out]) *Route {
	return declare(r, http.MethodPut, path, handler)
}

// Patch declares a PATCH route.
func Patch[In, Out any](r *Router, path string, handler HandlerFunc[In, Out]) *Route {
	return declare(r, http.MethodPatch, path, handler)
}

// Delete declares a DELETE route; a handler that returns None answers 204.
func Delete[In, Out any](r *Router, path string, handler HandlerFunc[In, Out]) *Route {
	return declare(r, http.MethodDelete, path, handler)
}

// declare adds the route of a typed handler: its input gives the rules, its output the schema and the pagination.
func declare[In, Out any](r *Router, method, path string, handler HandlerFunc[In, Out]) *Route {
	route := r.add(method, path, func(request *Request) (any, error) {
		input, _ := request.input.(In)
		output, err := handler(request, input)

		return result(output), err
	})
	route.function = handler

	if input := reflect.TypeFor[In](); input != noneType {
		route.setInput(input)
	}

	output := reflect.TypeFor[Out]()
	route.paginated = output.Implements(paginatedType)
	route.output, route.success = bodyType(output), output

	return route
}

// result is what the response writes: nothing for None or a nil pointer, the value otherwise.
func result(output any) any {
	value := reflect.ValueOf(output)

	if !value.IsValid() || isEmpty(value) {
		return nil
	}

	return output
}

// isEmpty tells whether a valid output writes nothing: None, or a nil pointer.
func isEmpty(value reflect.Value) bool {
	return value.Type() == noneType || value.Kind() == reflect.Pointer && value.IsNil()
}

// bodyType is the type of {"data": ...} for an output: the items of a page; nil when the output does not tell it,
// for None, a *Response or an interface.
func bodyType(output reflect.Type) reflect.Type {
	switch {
	case output == noneType, output == responseType, output.Kind() == reflect.Interface:
		return nil
	case output.Implements(paginatedType):
		return output.Field(0).Type
	}

	return output
}
