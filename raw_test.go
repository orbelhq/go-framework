package orbel_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/orbeltest"
)

// received is a standard handler, which answers the parameter of its path and its body.
func received(w http.ResponseWriter, r *http.Request) {
	content, _ := io.ReadAll(r.Body)
	_ = json.NewEncoder(w).Encode([]string{r.PathValue("name"), string(content)})
}

// metrics is a standard handler that is no function.
type metrics struct{}

func (metrics) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	_, _ = io.WriteString(w, "requests 1")
}

// withRaw mounts standard handlers beside the API of the tests.
func withRaw(app *orbel.App) {
	app.Use(trace("app"))
	app.Handle(http.MethodGet, "/metrics", metrics{})
	app.Handle(http.MethodPost, "/hooks/{name}", http.HandlerFunc(received))
	app.Version(1, orbel.Routes{orbel.Get("/a", ok).Summary("Answer")})
}

func TestAStandardHandlerRunsBesideTheRoutes(t *testing.T) {
	client := orbeltest.New(t, withRaw)
	scraped := client.Get("/metrics", "X-Request-Id", "abc")

	want(t, scraped, status(http.StatusOK), header("X-Request-Id", "abc"), values("X-Trace", "app"))
	want(t, client.Post("/metrics", nil), status(http.StatusMethodNotAllowed), header("Allow", "GET, HEAD, OPTIONS"))

	got := string(scraped.Body) + " " + string(client.Post("/hooks/stripe", orbel.JSON{"id": 1}).Body)
	if got != `requests 1 ["stripe","{\"id\":1}"]`+"\n" {
		t.Errorf("the handlers answer %s", got)
	}
}

func TestAStandardHandlerIsListedButNotDocumented(t *testing.T) {
	app := built(t, withRaw)

	var names []string

	for route := range app.Endpoints() {
		names = append(names, route.Method+" "+route.Path+" "+route.Handler)
	}

	got := strings.Join(names, ", ")
	holdsAll(t, got, "GET /metrics orbel_test.metrics", "POST /hooks/{name} v3_test.received")

	if document := documentOf(t, app); strings.Contains(document, "/metrics") || !strings.Contains(document, "/v1/a") {
		t.Errorf("the document is %s, want the typed routes alone", document)
	}
}

func TestAStandardHandlerThatCannotRunStopsTheStart(t *testing.T) {
	got := refusal(t, func(app *orbel.App) {
		app.Handle("get", "/a", metrics{})
		app.Handle(http.MethodGet, "/b", nil)
		app.Handle(http.MethodGet, "/{c", metrics{})
	})

	holdsAll(t, got, "orbel: get /a needs a handler and one of the methods GET, POST, PUT, PATCH, DELETE",
		"orbel: GET /b needs a handler", "orbel: GET /{c: ")
}

// capped answers 413 when the body is over the cap, and the number of bytes it read otherwise.
func capped(w http.ResponseWriter, r *http.Request) {
	content, err := io.ReadAll(r.Body)

	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		w.WriteHeader(http.StatusRequestEntityTooLarge)

		return
	}

	_, _ = io.WriteString(w, strconv.Itoa(len(content)))
}

func TestARawHandlerCapsItsBodyAtAMegabyteByDefault(t *testing.T) {
	client := orbeltest.New(t, func(app *orbel.App) {
		app.Handle(http.MethodPost, "/hook", http.HandlerFunc(capped))
		app.Handle(http.MethodPost, "/big", http.HandlerFunc(capped)).MaxBody(4 << 20)
		app.Version(1, orbel.Routes{orbel.Get("/a", ok).Summary("Answer")})
	})

	small := bytes.Repeat([]byte("x"), 200<<10)
	huge := bytes.Repeat([]byte("x"), 2<<20)

	want(t, client.Send(rawPost(t, "/hook", small)), status(http.StatusOK))
	want(t, client.Send(rawPost(t, "/hook", huge)), status(http.StatusRequestEntityTooLarge))
	want(t, client.Send(rawPost(t, "/big", huge)), status(http.StatusOK))
}

func rawPost(t *testing.T, path string, body []byte) *http.Request {
	t.Helper()

	return httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, bytes.NewReader(body))
}
