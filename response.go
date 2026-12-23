package orbel

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/orbelhq/go-framework/v2/problem"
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

// unencodable is the body of a 500 for a value that encoding/json cannot encode.
const unencodable = `{"type":"about:blank","title":"Internal Server Error","status":500}`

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
		answer, content = document{status: http.StatusInternalServerError, media: problem.MediaType}, []byte(unencodable)
	}

	w.Header().Set("Content-Type", answer.media)

	if negotiateGzip(w.Header(), r, len(content)) {
		content = compress(w.Header(), content)
	}

	w.WriteHeader(answer.status)
	_, _ = w.Write(content)
}

// writeReply writes what the handler returned: its status, its headers and its body. The answer that shows a resource
// has its ETag, and a GET whose If-None-Match already names it gets 304 without the body. A body that encoding/json
// cannot encode is an error, returned before anything of the response is written.
func writeReply(w http.ResponseWriter, r *http.Request, answer reply) error {
	if answer.isEmpty {
		mergeHeaders(w.Header(), answer.header)
		w.WriteHeader(answer.status)

		return nil
	}

	body, err := answer.representation()
	if err != nil {
		return err
	}

	w.Header().Set("Content-Type", "application/json")
	mergeHeaders(w.Header(), answer.header)
	writeContent(w, r, body)

	return nil
}

// representation is the JSON of the answer, with its ETag.
func (answer reply) representation() (representation, error) {
	content, err := json.Marshal(envelope(answer.body))
	if err != nil {
		return representation{}, fmt.Errorf("orbel: the response cannot be JSON: %w", err)
	}

	tag, err := answer.tag(content)

	return representation{status: answer.status, content: content, tag: tag}, err
}

// tag is the ETag of the resource that the answer shows, or the one that the handler gave; empty without a resource.
func (answer reply) tag(content []byte) (string, error) {
	if given := canonicalHeader(answer.header).Get("ETag"); given != "" || !answer.isResource {
		return given, nil
	}

	return resourceTag(answer.body, content)
}

// representation is the JSON of a resource, as a request gets it.
type representation struct {
	status  int
	content []byte
	// tag is its ETag, empty when it is no version of a resource.
	tag string
}

// writeContent writes the body, compressed when the client takes gzip, or 304 when the client already has it.
func writeContent(w http.ResponseWriter, r *http.Request, body representation) {
	isGzipped := negotiateGzip(w.Header(), r, len(body.content))

	if body.tag != "" {
		w.Header().Set("ETag", shownTag(body.tag, isGzipped))
	}

	if body.isKnown(r) {
		writeNotModified(w)

		return
	}

	if isGzipped {
		body.content = compress(w.Header(), body.content)
	}

	body.writeTo(w, r)
}

// isKnown tells whether the client that reads the resource already has it.
func (body representation) isKnown(r *http.Request) bool {
	return body.tag != "" && body.status == http.StatusOK && isReadMethod(r.Method) &&
		matchesTag(r.Header.Get("If-None-Match"), strings.TrimPrefix(body.tag, "W/"), false)
}

// writeTo writes the status and the body, which a HEAD does not get.
func (body representation) writeTo(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(body.status)

	if r.Method != http.MethodHead {
		_, _ = w.Write(body.content)
	}
}
