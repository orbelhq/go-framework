package orbel

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/orbelhq/go-framework/data"
	"github.com/orbelhq/go-framework/problem"
	"github.com/orbelhq/go-framework/validation"
)

// readInput reads the query string of a GET or HEAD, the form and files of multipart/form-data, the JSON body
// otherwise.
func readInput(r *http.Request, rules Rules) (map[string]any, error) {
	if r.Method == "GET" || r.Method == "HEAD" {
		return validation.Query(r.URL.Query(), rules), nil
	}

	if media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); media == "multipart/form-data" {
		return readForm(r, rules)
	}

	content, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, maxBody))

	if err != nil {
		return nil, problem.New(http.StatusRequestEntityTooLarge, "The request body is larger than 1 MB.")
	}

	if strings.TrimSpace(string(content)) == "" {
		return map[string]any{}, nil
	}

	if media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); !strings.HasSuffix(media, "json") {
		detail := "Send the body as application/json, or multipart/form-data with files."

		return nil, problem.New(http.StatusUnsupportedMediaType, detail)
	}

	return decode(content)
}

// readForm reads the fields of a multipart/form-data body, typed by their rules, and its files: the first file
// of each field.
func readForm(r *http.Request, rules Rules) (map[string]any, error) {
	r.Body = http.MaxBytesReader(nil, r.Body, maxForm)

	if err := r.ParseMultipartForm(maxBody); err != nil {
		var tooLarge *http.MaxBytesError

		if errors.As(err, &tooLarge) {
			return nil, problem.New(http.StatusRequestEntityTooLarge, "The request body is larger than 10 MB.")
		}

		return nil, problem.New(http.StatusBadRequest, "The request body is not a valid multipart form.")
	}

	input := validation.Query(r.MultipartForm.Value, rules)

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
	var input map[string]any

	if err := json.Unmarshal(content, &input); err != nil {
		var syntax *json.SyntaxError

		if errors.As(err, &syntax) {
			return nil, problem.New(http.StatusBadRequest, "The request body is not valid JSON.")
		}

		return nil, problem.New(http.StatusBadRequest, "The request body must be a JSON object.")
	}

	return input, nil
}

func readPage(r *http.Request) (data.Page, error) {
	number, numberErr := positive(r.URL.Query().Get("page"), 1)
	size, sizeErr := positive(r.URL.Query().Get("per_page"), data.DefaultSize)

	if numberErr != nil || sizeErr != nil || size > data.MaxSize {
		detail := fmt.Sprintf("Use page >= 1 and per_page between 1 and %d.", data.MaxSize)

		return data.Page{}, problem.New(http.StatusBadRequest, detail)
	}

	return data.Page{Number: number, Size: size}, nil
}

func positive(value string, fallback int) (int, error) {
	if value == "" {
		return fallback, nil
	}

	number, err := strconv.Atoi(value)

	if err == nil && number < 1 {
		err = errors.New("not positive")
	}

	return number, err
}
