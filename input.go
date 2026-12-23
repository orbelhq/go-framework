package orbel

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/v3/internal/validation"
	"github.com/orbelhq/go-framework/v3/problem"
)

// source is where a part of an input comes from: the path, the query string or the body. It holds the rules of its
// fields, and the place of each one in the struct of the input.
type source struct {
	rules  validation.Rules
	places map[string][]int
}

// input is how the struct of a handler is read from a request, planned once from its tags.
type input struct {
	path, query, body source
	kind              reflect.Type
	err               error
}

// inputOf plans the input of a handler, None for a handler that takes none.
func inputOf(kind reflect.Type) input {
	plan := input{kind: kind}

	if kind.Kind() != reflect.Struct {
		plan.err = fmt.Errorf("the input of a handler is a struct or orbel.None, not %s", kind)

		return plan
	}

	for _, field := range validation.Fields(kind) {
		plan.err = errors.Join(plan.err, plan.add(field))
	}

	return plan
}

// add gives a field to the source that its tag names.
func (in *input) add(field reflect.StructField) error {
	from, name := in.sourceOf(field)
	if from == nil || name == "" {
		return fmt.Errorf(`%s does not say where it comes from: tag it path:"id", query:"name" or json:"email"`, field.Name)
	}

	compiled, err := validation.Compile(field, name)
	from.add(compiled, field.Index)

	return cmp.Or(err, checkFiles(compiled))
}

// sourceOf is the source of a field, nil without a tag, and its name for the client. A field of the path or of the
// query string may have a json tag too, for the JSON that it is written to.
func (in *input) sourceOf(field reflect.StructField) (*source, string) {
	sources := []*source{&in.path, &in.query, &in.body}

	for i, tag := range []string{"path", "query", "json"} {
		if value, isTagged := field.Tag.Lookup(tag); isTagged {
			name, _, _ := strings.Cut(value, ",")

			return sources[i], name
		}
	}

	return nil, ""
}

// checkFiles refuses a file inside a list or a struct, which no form can send.
func checkFiles(field validation.Field) error {
	isInside := field.Element != nil && holdsFile(*field.Element) || slices.ContainsFunc(field.Fields, holdsFile)
	if isInside {
		return fmt.Errorf("%s holds a file: give the file a field of the input itself", field.Name)
	}

	return nil
}

// holdsFile tells whether the field is a file or holds one.
func holdsFile(field validation.Field) bool {
	return field.IsUpload() || checkFiles(field) != nil
}

// add adds a field to the source, its rules sorted by name.
func (s *source) add(field validation.Field, place []int) {
	if s.places == nil {
		s.places = map[string][]int{}
	}

	s.places[field.Name] = place
	s.rules = append(s.rules, field)
	slices.SortFunc(s.rules, func(a, b validation.Field) int { return strings.Compare(a.Name, b.Name) })
}

// check compares the input with the route: the method must take a body for a json field, a query string holds no
// object, and the path must have a parameter of the type of each path field.
func (in *input) check(route *mountedRoute) error {
	if in.err != nil {
		return in.err
	}

	if len(in.body.rules) > 0 && !takesBody(route.Method) {
		return fmt.Errorf("a %s takes no body: tag %q with query", route.Method, in.body.rules[0].Name)
	}

	return errors.Join(in.query.checkQuery(), in.path.checkPath(route.segments))
}

// takesBody tells whether a request of the method has a body: POST, PUT and PATCH.
func takesBody(method string) bool {
	return slices.Contains([]string{http.MethodPost, http.MethodPut, http.MethodPatch}, method)
}

// checkQuery refuses what a query string cannot hold.
func (s *source) checkQuery() error {
	i := slices.IndexFunc(s.rules, func(field validation.Field) bool {
		return field.Kind == validation.Object || holdsFile(field)
	})
	if i < 0 {
		return nil
	}

	return fmt.Errorf("a query string cannot hold %q", s.rules[i].Name)
}

// checkPath refuses a field that the path does not have, or has with another type.
func (s *source) checkPath(segments []segment) error {
	kinds := map[string]validation.Kind{}
	for _, parameter := range parametersOf(segments) {
		kinds[parameter.name] = parameterKinds[parameter.kind].field
	}

	for _, field := range s.rules {
		if kinds[field.Name] != field.Kind {
			return fmt.Errorf("the path has no {%s} of the type of the input: write {id:int} for an int, {name} for a string",
				field.Name)
		}
	}

	return nil
}

// read is the input of a request: each source checked, its errors together in one 422, then the struct filled.
func (route *mountedRoute) read(w http.ResponseWriter, r *http.Request) (reflect.Value, error) {
	target := reflect.New(route.input.kind).Elem()

	body, err := route.readBody(w, r)
	if err != nil {
		return target, err
	}

	errs := validation.Errors{}
	in := &route.input
	err = errors.Join(
		in.path.fill(target, in.path.rules.Cast(route.pathValues(r)), errs),
		in.query.fill(target, in.query.readQuery(r), errs),
		in.body.fill(target, body, errs),
	)

	if err == nil && len(errs) > 0 {
		err = invalidInput(errs)
	}

	return target, err
}

// readQuery is the query string as its fields read it. An empty text is not sent, unlike in a body: ?name= filters
// nothing.
func (s *source) readQuery(r *http.Request) map[string]any {
	sent := s.rules.Cast(queryOf(r))
	maps.DeleteFunc(sent, func(_ string, value any) bool { return value == "" })

	return sent
}

// pathValues are the parameters of the path, as a query string gives its own.
func (route *mountedRoute) pathValues(r *http.Request) map[string][]string {
	values := map[string][]string{}

	for _, parameter := range parametersOf(route.segments) {
		values[parameter.name] = []string{r.PathValue(parameter.name)}
	}

	return values
}

// invalidInput is the 422 of an input, with the errors of each field.
func invalidInput(errs validation.Errors) *problem.Error {
	return problem.New(http.StatusUnprocessableEntity, "The request is invalid.").WithExtension("errors", errs)
}

// fill checks the values that were sent and sets those that are valid in the struct. What is wrong with them goes in
// errs; the error is that of an upload that cannot be read.
func (s *source) fill(target reflect.Value, sent map[string]any, errs validation.Errors) error {
	valid, err := s.validate(sent, errs)

	for name, value := range valid {
		if set(target.FieldByIndex(s.places[name]), value) != nil {
			errs.Add(name, "holds a value of the wrong type")
		}
	}

	return err
}

// validate is the values as their fields read them, none when one of them is wrong.
func (s *source) validate(sent map[string]any, errs validation.Errors) (map[string]any, error) {
	valid, found, err := s.rules.Validate(sent)

	for path, messages := range found {
		errs[path] = append(errs[path], messages...)
	}

	if err != nil || len(found) > 0 {
		return nil, err
	}

	return valid, nil
}

// set sets a field to a checked value: a file as it is, any other value as encoding/json reads it. The error is that of
// a value that the type of the field refuses, such as 300 for an int8.
func set(field reflect.Value, value any) error {
	if file := reflect.ValueOf(value); field.Type() == uploadType && file.IsValid() {
		field.Set(file)

		return nil
	}

	// The value was read from JSON or from a text.
	content, _ := json.Marshal(value)

	return json.Unmarshal(content, field.Addr().Interface())
}
