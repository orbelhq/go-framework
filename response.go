package orbel

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/orbelhq/go-framework/v3/problem"
)

// document is a body with its status and its media type.
type document struct {
	status int
	media  string
	value  any
}

// envelope is the body of a successful response: {"data": ...}, with "meta" for a page.
func envelope(value any) map[string]any {
	if page, ok := value.(paginated); ok {
		return map[string]any{"data": page.Contents(), "meta": page.Meta()}
	}

	return map[string]any{"data": value}
}

// writeJSON writes the value as application/json, with the status 200.
func (a *App) writeJSON(w http.ResponseWriter, r *http.Request, value any) {
	a.write(w, r, document{status: http.StatusOK, media: "application/json", value: value})
}

// write writes a document, gzipped when the client takes it. A value that encoding/json cannot encode, such as a
// problem with a channel in its extensions, is logged and answers a bare 500 problem.
func (a *App) write(w http.ResponseWriter, r *http.Request, answer document) {
	content, err := json.Marshal(answer.value)
	if err != nil {
		a.config.Logger.ErrorContext(r.Context(), "unencodable response", slog.Any("error", err))
		answer = document{status: http.StatusInternalServerError, media: problem.MediaType}
		// A title, a status and the id of the request always encode.
		content, _ = json.Marshal(problemDocument(r, problem.New(answer.status, "")))
	}

	w.Header().Set("Content-Type", answer.media)

	if negotiateGzip(w.Header(), r, len(content)) {
		content = compress(w.Header(), content)
	}

	(&representation{Status: answer.status}).writeBody(w, r, content)
}

// representation is the answer of a handler as it goes to the client, or in the database for an Idempotent route.
type representation struct {
	Status int
	Header http.Header
	// Content is the JSON of the body, nil without one.
	Content []byte
	// Tag is its ETag, empty when it is no version of a resource.
	Tag string
}

// representation is the JSON of the answer, with its ETag. A body that encoding/json cannot encode is an error.
func (answer reply) representation() (*representation, error) {
	shown := &representation{Status: answer.status, Header: answer.header}
	if answer.isEmpty {
		return shown, nil
	}

	var err error

	if shown.Content, err = json.Marshal(envelope(answer.body)); err != nil {
		return nil, fmt.Errorf("orbel: the response cannot be JSON: %w", err)
	}

	shown.Tag, err = answer.tag(shown.Content)

	return shown, err
}

// tag is the ETag of the resource that the answer shows, or the one that the handler gave; empty without a resource.
func (answer reply) tag(content []byte) (string, error) {
	if given := canonicalHeader(answer.header).Get("ETag"); given != "" || !answer.isResource {
		return given, nil
	}

	return resourceTag(answer.body, content)
}

// write writes the status, the headers and the body. The answer that shows a resource has its ETag, and a GET whose
// If-None-Match already names it gets 304 without the body.
func (shown *representation) write(w http.ResponseWriter, r *http.Request) {
	if shown.Content == nil {
		mergeHeaders(w.Header(), shown.Header)
		w.WriteHeader(shown.Status)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	mergeHeaders(w.Header(), shown.Header)
	shown.writeContent(w, r)
}

// writeContent writes the body, compressed when the client takes gzip, or 304 when the client already has it.
func (shown *representation) writeContent(w http.ResponseWriter, r *http.Request) {
	content := shown.Content
	isGzipped := negotiateGzip(w.Header(), r, len(content))

	if shown.Tag != "" {
		w.Header().Set("ETag", shownTag(shown.Tag, isGzipped))
	}

	if shown.isKnown(r) {
		writeNotModified(w)

		return
	}

	if isGzipped {
		content = compress(w.Header(), content)
	}

	shown.writeBody(w, r, content)
}

// writeBody writes the status and the content, of which a HEAD gets the length only.
func (shown *representation) writeBody(w http.ResponseWriter, r *http.Request, content []byte) {
	if r.Method == http.MethodHead {
		w.Header().Set("Content-Length", strconv.Itoa(len(content)))
	}

	w.WriteHeader(shown.Status)

	if r.Method != http.MethodHead {
		_, _ = w.Write(content)
	}
}

// isKnown tells whether the client that reads the resource already has it.
func (shown *representation) isKnown(r *http.Request) bool {
	return shown.Tag != "" && shown.Status == http.StatusOK && isReadMethod(r.Method) &&
		matchesTag(r.Header.Get("If-None-Match"), strings.TrimPrefix(shown.Tag, "W/"), false)
}

// representationHeaders describe a body, which a 304 does not send (RFC 9110 §15.4.5).
var representationHeaders = []string{"Content-Type", "Content-Language"}

// writeNotModified answers 304 with the headers of the response, but none that describes a body.
func writeNotModified(w http.ResponseWriter) {
	for _, name := range representationHeaders {
		w.Header().Del(name)
	}

	w.WriteHeader(http.StatusNotModified)
}
