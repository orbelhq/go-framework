package orbel

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/orbelhq/go-framework/data"
	"github.com/orbelhq/go-framework/problem"
)

// JSON is a JSON object of any shape, such as the data of a session: orbel.JSON{"user_id": 7}.
type JSON = map[string]any

type paginated interface {
	Meta() data.Meta
	Data() any
}

// body is the envelope of a successful response: {"data": ...}, with "meta" for a page.
func body(result any) map[string]any {
	if page, ok := result.(paginated); ok {
		return map[string]any{"data": page.Data(), "meta": page.Meta()}
	}

	return map[string]any{"data": result}
}

// location is the URL of what a POST created, when it has an "id": POST /v1/users → /v1/users/3.
func location(path string, result any) string {
	var created struct {
		ID json.RawMessage `json:"id"`
	}

	content, err := json.Marshal(result)

	if err != nil || json.Unmarshal(content, &created) != nil || len(created.ID) == 0 || string(created.ID) == "null" {
		return ""
	}

	return path + "/" + strings.Trim(string(created.ID), `"`)
}

func writeJSON(w http.ResponseWriter, r *http.Request, status int, contentType string, value any) {
	content, err := encodeJSON(value)

	if err != nil {
		http.Error(w, `{"title":"Internal Server Error","status":500}`, http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", contentType)
	writeBody(w, r, status, content)
}

// encodeJSON is the JSON of a response, with <, > and & kept as they are.
func encodeJSON(value any) ([]byte, error) {
	var buffer bytes.Buffer

	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	err := encoder.Encode(value)

	return buffer.Bytes(), err
}

// writeError renders the error as a problem document (RFC 9457). Any error that is not a *problem.Error is a
// 500: it is logged, and its message only reaches the client in debug.
func (a *App) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var known *problem.Error
	var notFound *data.NotFoundError

	if errors.As(err, &notFound) {
		known = problem.New(http.StatusNotFound, notFound.Error()+".")
	}

	if errors.Is(err, data.ErrConflict) {
		known = problem.New(http.StatusConflict, "The data conflicts with a stored row, such as a value that must be unique.")
	}

	if known == nil && !errors.As(err, &known) {
		a.Log.Error("internal error", slog.Any("error", err), slog.String("method", r.Method),
			slog.String("path", r.URL.Path), slog.String("request_id", requestID(r)))
		known = problem.New(http.StatusInternalServerError, "")

		if a.Debug {
			known.Detail = err.Error()
		}
	}

	for name, value := range known.Headers {
		w.Header().Set(name, value)
	}

	if known.Status == http.StatusUnauthorized {
		w.Header().Set("Cache-Control", "no-store")
	}

	writeJSON(w, r, known.Status, "application/problem+json", known.Body())
}
