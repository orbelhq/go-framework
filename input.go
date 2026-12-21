package orbel

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"mime/multipart"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"github.com/orbelhq/go-framework/data"
	"github.com/orbelhq/go-framework/internal/validation"
	"github.com/orbelhq/go-framework/problem"
)

// readInput reads the query string of a GET or HEAD, the form and files of multipart/form-data, the JSON body
// otherwise.
func readInput(r *http.Request, rules validation.Rules) (map[string]any, error) {
	if reads(r.Method) {
		return validation.Cast(r.URL.Query(), rules), nil
	}

	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))

	if media == "multipart/form-data" && takesFiles(rules) {
		return readForm(r, rules)
	}

	// A declared type that is not JSON is refused even without a body: a form of another site always declares one.
	if media != "" && !strings.HasSuffix(media, "json") {
		return nil, unsupportedMedia(rules)
	}

	content, err := readBody(r)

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

// takesFiles tells whether a field of the rules is a file: only such a route reads multipart/form-data, which a page
// of another site can send without a CORS preflight.
func takesFiles(rules validation.Rules) bool {
	for _, fieldRules := range rules {
		for name := range strings.SplitSeq(fieldRules, "|") {
			if name == "file" || name == "image" {
				return true
			}
		}
	}

	return false
}

// unsupportedMedia is the 415 of a body that is neither JSON nor, on a route that takes files, a multipart form.
func unsupportedMedia(rules validation.Rules) error {
	detail := "Send the body as application/json."

	if takesFiles(rules) {
		detail = "Send the body as application/json, or multipart/form-data with files."
	}

	return problem.New(http.StatusUnsupportedMediaType, detail)
}

// readForm reads the fields of a multipart/form-data body, typed by their rules, and its files: the first file
// of each field.
func readForm(r *http.Request, rules validation.Rules) (map[string]any, error) {
	r.Body = http.MaxBytesReader(nil, r.Body, maxForm)

	if err := r.ParseMultipartForm(maxBody); err != nil {
		var tooLarge *http.MaxBytesError

		if errors.As(err, &tooLarge) {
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

func decode(content []byte) (map[string]any, error) {
	if !json.Valid(content) {
		return nil, problem.New(http.StatusBadRequest, "The request body is not valid JSON.")
	}

	var input map[string]any

	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()

	if err := decoder.Decode(&input); err != nil || input == nil {
		return nil, problem.New(http.StatusBadRequest, "The request body must be a JSON object.")
	}

	return numbers(input).(map[string]any), nil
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

func readPage(r *http.Request) (data.Page, error) {
	query := r.URL.Query()
	number, numberOK := positive(query.Get("page"), 1)
	size, sizeOK := positive(query.Get("per_page"), data.DefaultSize)

	// A page past math.MaxInt / per_page would overflow its offset.
	if !numberOK || !sizeOK || size > data.MaxSize || number > math.MaxInt/size {
		detail := fmt.Sprintf("Use page >= 1 and per_page between 1 and %d.", data.MaxSize)

		return data.Page{}, problem.New(http.StatusBadRequest, detail)
	}

	return data.Page{Number: number, Size: size}, nil
}

// positive reads a whole number of at least 1, or the fallback for an empty value; false when it is not one.
func positive(value string, fallback int) (int, bool) {
	if value == "" {
		return fallback, true
	}

	number, err := strconv.Atoi(value)

	return number, err == nil && number >= 1
}

// readBody reads a body of at most 1 MB, and answers 413 beyond.
func readBody(r *http.Request) ([]byte, error) {
	content, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, maxBody))
	var tooLarge *http.MaxBytesError

	if errors.As(err, &tooLarge) {
		return nil, problem.New(http.StatusRequestEntityTooLarge, "The request body is larger than 1 MB.")
	}

	return content, err
}

// bind fills a new value of the input type with the validated fields: the files as they are, the others through
// their json tags.
func bind(input reflect.Type, valid map[string]any) (any, error) {
	files, values := splitFiles(valid)
	target := reflect.New(input)
	content, err := json.Marshal(values)

	if err == nil {
		err = json.Unmarshal(content, target.Interface())
	}

	if mismatch := (*json.UnmarshalTypeError)(nil); errors.As(err, &mismatch) {
		return nil, invalidField(strings.SplitN(mismatch.Field, ".", 2)[0])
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

// invalidField answers 422 for a value that passed the rules but does not fit the Go type of its field, such as
// ["a", 1] for a []string.
func invalidField(field string) error {
	invalid := problem.New(http.StatusUnprocessableEntity, "The request is invalid.")
	invalid.Extensions = map[string]any{"errors": map[string][]string{
		field: {fmt.Sprintf("The %s field holds a value of the wrong type.", field)},
	}}

	return invalid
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
