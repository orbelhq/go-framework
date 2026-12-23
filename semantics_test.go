package orbel_test

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/domain"
	"github.com/orbelhq/go-framework/v3/orbeltest"
)

func TestEveryResponseStartsWithTheDefaultHeaders(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Get("/v1/users"), status(http.StatusOK), header("Cache-Control", "no-cache"),
		header("X-Content-Type-Options", "nosniff"), header("Referrer-Policy", "no-referrer"),
		header("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'"), header("Vary", "Accept-Encoding"))
	want(t, client.Get("/users", "Accept-Version", "1"), status(http.StatusOK), header("Vary", "Accept-Version"))
	want(t, client.Get("/v1/users", "Authorization", "Bearer x"), status(http.StatusOK),
		header("Cache-Control", "private, no-cache"))
}

func TestA401IsNeverStored(t *testing.T) {
	client := orbeltest.New(t, withSessions)
	challenge := `Bearer error="invalid_token", error_description="The token is invalid or expired."`

	want(t, client.Get("/v1/me"), status(401), header("Cache-Control", "no-store"), header("WWW-Authenticate", "Bearer"))
	want(t, client.Get("/v1/me", "Authorization", "Bearer nope"), status(401), header("WWW-Authenticate", challenge))
}

func TestALargeBodyIsGzippedWhenTheClientAcceptsIt(t *testing.T) {
	client := withManyUsers(t)
	plain := client.Get("/v1/users")
	zipped := client.Get("/v1/users", "Accept-Encoding", "br, gzip;q=0.8")

	want(t, plain, status(http.StatusOK), header("Content-Encoding", ""), header("Vary", "Accept-Encoding"))
	want(t, zipped, status(http.StatusOK), header("Content-Encoding", "gzip"), header("Vary", "Accept-Encoding"),
		header("ETag", strings.TrimSuffix(plain.Header.Get("ETag"), `"`)+`-gzip"`))

	if got := gunzip(t, zipped.Body); !bytes.Equal(got, plain.Body) {
		t.Errorf("gunzip(body) = %q, want %q", got, plain.Body)
	}
}

func TestTheWeightsOfAcceptEncodingChooseGzip(t *testing.T) {
	client := withManyUsers(t)
	tag := client.Get("/v1/users").Header.Get("ETag")

	want(t, client.Get("/v1/users", "Accept-Encoding", "*, gzip;q=0"), status(http.StatusOK),
		header("Content-Encoding", ""))
	want(t, client.Get("/v1/users", "Accept-Encoding", "*"), status(http.StatusOK), header("Content-Encoding", "gzip"))
	want(t, client.Get("/v1/users", "Accept-Encoding", "gzip", "If-None-Match", tag), status(http.StatusNotModified))
}

func TestASmallBodyIsNeverGzippedButItsGzipTagMatches(t *testing.T) {
	client, tag := withAda(t)

	want(t, client.Get("/v1/users/1", "Accept-Encoding", "gzip"), status(http.StatusOK), header("Content-Encoding", ""))
	want(t, client.Patch("/v1/users/1", orbel.JSON{}, "If-Match", strings.TrimSuffix(tag, `"`)+`-gzip"`),
		status(http.StatusOK))
}

// withManyUsers is a client of the API of the tests holding 20 users, whose list is large enough to be gzipped.
func withManyUsers(t *testing.T) *orbeltest.Client {
	t.Helper()

	client := orbeltest.New(t, api)
	for i := range 20 {
		client.Post("/v1/users", CreateParams{Email: fmt.Sprintf("user%d@example.com", i), Name: strings.Repeat("a", 60)})
	}

	return client
}

func gunzip(t *testing.T, content []byte) []byte {
	t.Helper()

	reader, err := gzip.NewReader(bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}

	plain, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}

	return plain
}

func TestABodyOfOneKilobyteIsGzipped(t *testing.T) {
	client := orbeltest.New(t, sized)
	size := strconv.Itoa(1024 - len(client.Get("/v1/text/0").Body))

	if got := len(client.Get("/v1/text/" + size).Body); got != 1024 {
		t.Fatalf("the body is %d bytes, want 1024", got)
	}

	want(t, client.Get("/v1/text/"+size, "Accept-Encoding", "gzip"), status(http.StatusOK),
		header("Content-Encoding", "gzip"))
}

func TestALargeDocumentIsGzipped(t *testing.T) {
	res := orbeltest.New(t, api, inDebug).Get("/openapi.json", "Accept-Encoding", "gzip")
	want(t, res, header("Content-Encoding", "gzip"))

	gunzip(t, res.Body)
}

// flushing is a middleware that flushes the response.
func flushing(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)

		_ = http.NewResponseController(w).Flush()
	})
}

func TestAMiddlewareCanFlushThroughTheAccessLog(t *testing.T) {
	app := built(t, behind(api, flushing), atDebugLevel(new(bytes.Buffer)))
	recorder := httptest.NewRecorder()

	app.ServeHTTP(recorder, bare(t, http.MethodGet, "/v1/users"))

	if !recorder.Flushed {
		t.Error("the response was not flushed")
	}
}

func TestA415NamesWhatTheRouteTakes(t *testing.T) {
	client := orbeltest.New(t, api)
	ada := CreateParams{Name: "Ada", Email: "ada@example.com"}

	want(t, client.Patch("/v1/users/1", ada, "Content-Type", "application/merge-patch+json"),
		status(http.StatusUnsupportedMediaType), header("Accept-Patch", "application/json"))
	want(t, client.Post("/v1/users", ada, "Content-Encoding", "gzip"), status(http.StatusUnsupportedMediaType),
		header("Accept-Encoding", "identity"), body("detail", "Send the body without a Content-Encoding."))
	want(t, client.Post("/v1/users", ada, "Content-Encoding", "Identity"), status(http.StatusCreated))
	want(t, client.Send(bare(t, http.MethodOptions, "/v1/users/1")), status(http.StatusNoContent),
		header("Accept-Patch", "application/json"))
	want(t, client.Put("/v1/users/1", ada), status(http.StatusMethodNotAllowed),
		header("Accept-Patch", "application/json"))
}

func TestABodyIsReadInUTF8(t *testing.T) {
	client := orbeltest.New(t, api)

	for media, code := range map[string]int{
		"application/json; charset=iso-8859-1": http.StatusUnsupportedMediaType,
		`application/json;Charset="UTF-16"`:    http.StatusUnsupportedMediaType,
		`application/json; charset="UTF-8"`:    http.StatusCreated,
		"application/json; charset=us-ascii":   http.StatusCreated,
	} {
		ada := CreateParams{Name: "Ada", Email: strconv.Itoa(len(media)) + "@example.com"}
		want(t, client.Post("/v1/users", ada, "Content-Type", media), status(code))
	}
}

func TestAnAnswerIsUsedForAWhileWhenItsRouteSaysSo(t *testing.T) {
	client := orbeltest.New(t, serving(
		orbel.Get("/countries", answering([]string{"BF"})).Cache(90*time.Second),
		orbel.Get("/own", answering(orbel.Response[orbel.JSON]{Header: http.Header{"cache-control": {"no-store"}}})).
			Cache(time.Hour),
		orbel.Get("/late", answering(orbel.Response[orbel.JSON]{Status: http.StatusAccepted})).Cache(time.Hour),
		orbel.Get("/broken", failing(domain.NotFound("Nothing is here."))).Cache(time.Hour),
	))
	fresh := client.Get("/v1/countries")

	want(t, fresh, header("Cache-Control", "max-age=90"))
	want(t, client.Get("/v1/countries", "If-None-Match", fresh.Header.Get("ETag")), status(http.StatusNotModified),
		header("Cache-Control", "max-age=90"))
	want(t, client.Get("/v1/countries", "Authorization", "Bearer x"), values("Cache-Control", "private", "max-age=90"))
	want(t, client.Get("/v1/own"), values("Cache-Control", "no-store"))
	want(t, client.Get("/v1/late"), header("Cache-Control", "no-cache"))
	want(t, client.Get("/v1/broken"), status(http.StatusNotFound), header("Cache-Control", "no-cache"))
}

func TestACacheThatNoAnswerCanHaveStopsTheStart(t *testing.T) {
	holdsAll(t, refusal(t, serving(orbel.Post("/a", ok).Cache(time.Hour))),
		"POST /v1/a: only the answer of a GET is kept with Cache")
	holdsAll(t, refusal(t, serving(orbel.Get("/a", ok).Cache(0))), "GET /v1/a: Cache keeps an answer for 1 second or more")
}
