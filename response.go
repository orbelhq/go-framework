package orbel

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/orbelhq/go-framework/data"
	"github.com/orbelhq/go-framework/problem"
)

// JSON is a JSON object, the usual shape of a resource: orbel.JSON{"id": user.ID, "name": user.Name}.
type JSON = map[string]any

// Rules maps a field to its validation rules: orbel.Rules{"email": "required|email", "name": "string|max:80"}.
type Rules = map[string]string

// Collection turns a page of models into a page of resources: orbel.Collection(users, Resource). It is
// rendered as {"data": [...], "meta": {"page": 1, "per_page": 20, "total": 53, "last_page": 3}}.
func Collection[T, U any](page data.Paginated[T], resource func(T) U) data.Paginated[U] {
	items := make([]U, len(page.Items))

	for i, item := range page.Items {
		items[i] = resource(item)
	}

	return data.Paginated[U]{Items: items, Total: page.Total, Page: page.Page}
}

type paginated interface {
	Meta() map[string]int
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
	object, ok := result.(map[string]any)

	if !ok || object["id"] == nil {
		return ""
	}

	return fmt.Sprintf("%s/%v", path, object["id"])
}

func writeJSON(w http.ResponseWriter, status int, contentType string, value any) {
	var buffer bytes.Buffer

	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)

	if err := encoder.Encode(value); err != nil {
		http.Error(w, `{"title":"Internal Server Error","status":500}`, http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	_, _ = w.Write(buffer.Bytes())
}

// writeError renders the error as a problem document (RFC 9457). Any error that is not a *problem.Error is a
// 500: it is logged, and its message only reaches the client in debug.
func (a *App) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var known *problem.Error
	var notFound *data.NotFoundError

	if errors.As(err, &notFound) {
		known = problem.New(http.StatusNotFound, notFound.Error()+".")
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

	writeJSON(w, known.Status, "application/problem+json", known.Body())
}
