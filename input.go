package orbel

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"github.com/orbelhq/go-framework/data"
	"github.com/orbelhq/go-framework/internal/jsonconv"
	"github.com/orbelhq/go-framework/internal/validation"
	"github.com/orbelhq/go-framework/problem"
)

// maxBody is the largest JSON body read, 1 MB; maxForm the largest multipart/form-data body, 10 MB, of which
// maxFormMemory is kept in memory and the rest in temporary files.
const (
	maxBody       = 1 << 20
	maxForm       = 10 << 20
	maxFormMemory = 1 << 20
)

// readInput reads the query string of a GET or HEAD, the form and files of multipart/form-data, the JSON body
// otherwise.
func readInput(w http.ResponseWriter, r *http.Request, rules validation.Rules) (map[string]any, error) {
	if isReadMethod(r.Method) {
		return validation.Cast(r.URL.Query(), rules), nil
	}

	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))

	if media == "multipart/form-data" && rules.TakesFiles() {
		return readForm(w, r, rules)
	}

	// A declared type that is not JSON is refused even without a body: a form of another site always declares one.
	if media != "" && !isJSON(media) {
		return nil, unsupportedMedia(rules)
	}

	content, err := readBody(w, r)
	if err != nil {
		return nil, err
	}

	if len(bytes.TrimSpace(content)) == 0 {
		return map[string]any{}, nil
	}

	if media == "" {
		return nil, unsupportedMedia(rules)
	}

	return decode(content)
}

// isJSON tells whether a media type is JSON: application/json, or a type with the +json suffix of RFC 6839 such as
// application/merge-patch+json.
func isJSON(media string) bool {
	return media == "application/json" || strings.HasPrefix(media, "application/") && strings.HasSuffix(media, "+json")
}

// unsupportedMedia is the 415 of a body that is neither JSON nor, on a route that takes files, a multipart form.
func unsupportedMedia(rules validation.Rules) error {
	detail := "Send the body as application/json."

	if rules.TakesFiles() {
		detail = "Send the body as application/json, or multipart/form-data with files."
	}

	return problem.New(http.StatusUnsupportedMediaType, detail)
}

// readForm reads the fields of a multipart/form-data body, typed by their rules, and its files: the first file
// of each field.
func readForm(w http.ResponseWriter, r *http.Request, rules validation.Rules) (map[string]any, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxForm)

	if err := r.ParseMultipartForm(maxFormMemory); err != nil {
		if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
			return nil, problem.New(http.StatusRequestEntityTooLarge, "The request body is larger than 10 MB.")
		}

		return nil, problem.New(http.StatusBadRequest, "The request body is not a valid multipart form.")
	}

	input := validation.Cast(r.MultipartForm.Value, rules)

	for field, files := range r.MultipartForm.File {
		if len(files) > 0 {
			input[field] = files[0]
		}
	}

	return input, nil
}

// removeFiles deletes the temporary files of a multipart form once the handler has returned.
func removeFiles(r *http.Request) {
	if r.MultipartForm != nil {
		_ = r.MultipartForm.RemoveAll()
	}
}

// decode reads a JSON object in one pass: a body that is not JSON, or holds more than one value, answers 400, and
// so does JSON that is not an object.
func decode(content []byte) (map[string]any, error) {
	var input map[string]any

	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()
	err := decoder.Decode(&input)

	if _, mismatch := errors.AsType[*json.UnmarshalTypeError](err); mismatch || err == nil && input == nil {
		return nil, problem.New(http.StatusBadRequest, "The request body must be a JSON object.")
	}

	if _, trailing := decoder.Token(); err != nil || !errors.Is(trailing, io.EOF) {
		return nil, problem.New(http.StatusBadRequest, "The request body is not valid JSON.")
	}

	numbers(input)

	return input, nil
}

// numbers turns the JSON numbers of a decoded value into float64, the type the rules read. A number too large for
// a float64, such as 1e999, becomes an infinity, which the rules refuse with a 422 on its field.
func numbers(value any) any {
	switch typed := value.(type) {
	case json.Number:
		number, _ := strconv.ParseFloat(typed.String(), 64)

		return number
	case map[string]any:
		for key, item := range typed {
			typed[key] = numbers(item)
		}
	case []any:
		for i, item := range typed {
			typed[i] = numbers(item)
		}
	}

	return value
}

// readBody reads a body of at most 1 MB, and answers 413 beyond: the server then closes the connection. A body cut
// short by the client answers 400.
func readBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	content, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		return nil, problem.New(http.StatusRequestEntityTooLarge, "The request body is larger than 1 MB.")
	}

	if err != nil {
		return nil, problem.New(http.StatusBadRequest, "The request body could not be read.").WithCause(err)
	}

	return content, nil
}

// bind fills a new value of the input type with the validated fields: the files as they are, the others through
// their json tags.
func bind(input reflect.Type, valid map[string]any) (any, error) {
	files, values := splitFiles(valid)
	target := reflect.New(input)
	err := jsonconv.Convert(values, target.Interface())
	if mismatch, ok := errors.AsType[*json.UnmarshalTypeError](err); ok {
		field, _, _ := strings.Cut(mismatch.Field, ".")

		return nil, invalidInput(validation.Errors{field: {
			fmt.Sprintf("The %s field holds a value of the wrong type.", field),
		}})
	}

	if err != nil {
		return nil, fmt.Errorf("the input does not fit %s: %w", input, err)
	}

	for i := range input.NumField() {
		if file, ok := files[validation.JSONName(input.Field(i))]; ok {
			target.Elem().Field(i).Set(reflect.ValueOf(file))
		}
	}

	return target.Elem().Interface(), nil
}

// invalidInput is the 422 of an input, with the errors of each field: those of the rules, or a value that passed
// them but does not fit the Go type of its field, such as ["a", 1] for a []string.
func invalidInput(errs validation.Errors) *problem.Error {
	return problem.New(http.StatusUnprocessableEntity, "The request is invalid.").WithExtension("errors", errs)
}

// splitFiles separates the uploaded files, set by reflection, from the values decoded through json.
func splitFiles(valid map[string]any) (files, values map[string]any) {
	files, values = map[string]any{}, map[string]any{}

	for name, value := range valid {
		if _, ok := value.(*multipart.FileHeader); ok {
			files[name] = value
		} else {
			values[name] = value
		}
	}

	return files, values
}

// prepare checks the session and the input of the request, then gives it to the handler.
func (a *App) prepare(w http.ResponseWriter, r *http.Request, route *Route) (*Request, error) {
	session, err := a.authenticate(r, route)
	if err != nil {
		return nil, err
	}

	request, err := a.newRequest(w, r, route)
	if err != nil {
		return nil, err
	}

	request.session = session

	return request, nil
}

// newRequest is the request a handler gets: its validated input, bound to the struct of the route, and its page.
func (a *App) newRequest(w http.ResponseWriter, r *http.Request, route *Route) (*Request, error) {
	request := &Request{Request: r, route: route, page: data.Page{Number: 1, Size: data.DefaultSize}}
	raw, err := readInput(w, r, route.rules)
	if err != nil {
		return nil, err
	}

	if route.paginated && isReadMethod(r.Method) {
		if request.page, err = readPage(r); err != nil {
			return nil, err
		}
	}

	valid, err := a.validate(r, route, raw)
	if err != nil {
		return nil, err
	}

	if route.input == nil {
		return request, nil
	}

	if request.input, err = bind(route.input, valid); err != nil {
		return nil, err
	}

	return request, nil
}

// validate checks the input against the rules of the route, and answers 422 with the errors of each field.
func (a *App) validate(r *http.Request, route *Route, raw map[string]any) (map[string]any, error) {
	id, _ := strconv.Atoi(r.PathValue("id"))
	validator := validation.Validator{Unique: a.storage.Unique, Exists: a.storage.Exists}
	valid, errs, err := validator.Validate(r.Context(), raw, route.rules, id)
	if err != nil || len(errs) == 0 {
		return valid, err
	}

	return nil, invalidInput(errs)
}
