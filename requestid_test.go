package orbel_test

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/orbeltest"
	"github.com/orbelhq/go-framework/v3/problem"
)

// generatedIDs are the request IDs the API makes: 26 base32 characters.
var generatedIDs = regexp.MustCompile(`^[A-Z2-7]{26}$`)

func TestEveryResponseCarriesARequestID(t *testing.T) {
	client := orbeltest.New(t, serving(orbel.Get("/whoami", whoami)))
	want(
		t,
		client.Get("/v1/whoami", "X-Request-Id", "abc-123"),
		status(http.StatusOK),
		header("X-Request-Id", "abc-123"),
		header("X-Content-Type-Options", "nosniff"),
		body("data.id", "abc-123"),
	)
	want(t, client.Get("/health", "X-Request-Id", "no spaces allowed"), generatedID)
	want(t, client.Get("/v1/missing"), generatedID)
}

// whoami answers the request ID.
func whoami(r *orbel.Request, _ orbel.None) (orbel.JSON, error) {
	return orbel.JSON{"id": r.RequestID()}, nil
}

// generatedID checks that the response carries a request ID the API made.
func generatedID(t *testing.T, res *orbeltest.Response) {
	t.Helper()

	if id := res.Header.Get("X-Request-Id"); !generatedIDs.MatchString(id) {
		t.Errorf("X-Request-Id = %q, want 26 base32 characters", id)
	}
}

// atDebugLevel logs in text at the debug level to log.
func atDebugLevel(log *bytes.Buffer) func(cfg *orbel.Config) {
	logger := slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug}))

	return func(cfg *orbel.Config) { cfg.Logger = logger }
}

func TestTheDebugLevelLogsOneLinePerRequest(t *testing.T) {
	log := new(bytes.Buffer)
	client := orbeltest.New(t, api, atDebugLevel(log))
	want(t, client.Get("/v1/users?name=secret", "X-Request-Id", "abc-123"), status(http.StatusOK))
	want(t, client.Get("/v1/missing"), status(http.StatusNotFound))

	lines := twoLines(t, log.String())
	holdsAll(t, lines[0], "method=GET path=/v1/users status=200", "request_id=abc-123")
	holdsAll(t, lines[1], "path=/v1/missing status=404")

	if strings.Contains(log.String(), "secret") {
		t.Errorf("log = %q, want no query string", log.String())
	}
}

// twoLines are the two lines of a text, which stops the test when it has another number of lines.
func twoLines(t *testing.T, text string) [2]string {
	t.Helper()

	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) != 2 {
		t.Fatalf("text = %q, want two lines", text)
	}

	return [2]string(lines)
}

func TestTheInfoLevelLogsNoRequest(t *testing.T) {
	var log bytes.Buffer

	want(t, orbeltest.New(t, api, inDebug, logging(&log)).Get("/v1/users"), status(http.StatusOK))

	if log.Len() != 0 {
		t.Errorf("log = %q, want nothing below the debug level", log.String())
	}
}

func TestTheLineOfARequestHasTheLevelOfItsSetting(t *testing.T) {
	t.Setenv("ACCESS_LOG_LEVEL", "warn")

	settings := loaded(t)

	var log bytes.Buffer

	atLevel := func(cfg *orbel.Config) { cfg.AccessLogLevel = settings.AccessLogLevel }
	client := orbeltest.New(t, api, logging(&log), atLevel)
	want(t, client.Get("/health"), status(http.StatusOK))
	holdsAll(t, log.String(), "level=WARN msg=request method=GET path=/health status=200")
}

func TestARequestIDHoldsSafeBytesOnly(t *testing.T) {
	client := orbeltest.New(t, api)

	for id, kept := range map[string]bool{
		"Abc.9_z-Z": true, strings.Repeat("a", 64): true, strings.Repeat("a", 65): false, "a/b": false, "é": false,
		"a b": false,
	} {
		if got := client.Get("/health", "X-Request-Id", id).Header.Get("X-Request-Id"); (got == id) != kept {
			t.Errorf("X-Request-Id %q gives %q, kept = %v", id, got, kept)
		}
	}
}

func TestARecordOfAHandlerCarriesTheRequestID(t *testing.T) {
	var log bytes.Buffer

	client := orbeltest.New(t, noting, logging(&log))
	want(t, client.Post("/v1/notes", nil, "X-Request-Id", "abc-123"), status(http.StatusNoContent))

	lines := twoLines(t, log.String())
	holdsAll(t, lines[0], `msg="with context" id=3 request_id=abc-123`)
	holdsAll(t, lines[1], `msg=without`)

	if strings.Contains(lines[1], "request_id") {
		t.Errorf("line = %q, want no request id without the context of the request", lines[1])
	}
}

// noting logs one record with the context of the request, and one without, at POST /v1/notes, a tool of MCP.
func noting(app *orbel.App) {
	logger := app.Config().Logger

	app.Version(1, orbel.Routes{orbel.Post("/notes", func(r *orbel.Request, _ orbel.None) (orbel.None, error) {
		logger.InfoContext(r.Context(), "with context", slog.Int("id", 3))
		logger.Info("without")

		return orbel.None{}, nil
	}).MCP()})
}

func TestARecordOfAToolCallCarriesTheIDOfTheMCPRequest(t *testing.T) {
	var log bytes.Buffer

	client := orbeltest.New(t, noting, logging(&log))
	id := callTool(client, "post_v1_notes", orbel.JSON{}).Header.Get("X-Request-Id")

	holdsAll(t, twoLines(t, log.String())[0], "request_id="+id)
}

func TestALoggerWithAttributesOrAGroupKeepsTheRequestID(t *testing.T) {
	var log bytes.Buffer

	client := orbeltest.New(t, deriving, logging(&log))
	want(t, client.Post("/v1/notes", nil, "X-Request-Id", "abc-123"), status(http.StatusNoContent))

	lines := twoLines(t, log.String())
	holdsAll(t, lines[0], "domain=notes request_id=abc-123")
	holdsAll(t, lines[1], "notes.request_id=abc-123")
}

// deriving logs with a logger of an attribute, then of a group, at POST /v1/notes.
func deriving(app *orbel.App) {
	logger := app.Config().Logger

	app.Version(1, orbel.Routes{orbel.Post("/notes", func(r *orbel.Request, _ orbel.None) (orbel.None, error) {
		logger.With("domain", "notes").InfoContext(r.Context(), "attribute")
		logger.WithGroup("notes").InfoContext(r.Context(), "group")

		return orbel.None{}, nil
	})})
}

func TestTheConfigurationOfAnAppGivesTheRequestIDOnce(t *testing.T) {
	var log bytes.Buffer

	first := built(t, empty, logging(&log)).Config()
	client := orbeltest.New(t, noting, func(cfg *orbel.Config) { cfg.Logger = first.Logger })
	want(t, client.Post("/v1/notes", nil, "X-Request-Id", "abc-123"), status(http.StatusNoContent))

	if line := twoLines(t, log.String())[0]; strings.Count(line, "request_id") != 1 {
		t.Errorf("line = %q, want one request id", line)
	}
}

func TestEveryServerErrorIsLoggedWithItsRequest(t *testing.T) {
	var log bytes.Buffer

	client := orbeltest.New(t, unavailable, logging(&log))
	want(t, client.Get("/v1/bare", "X-Request-Id", "bare"), status(http.StatusServiceUnavailable))
	want(t, client.Get("/v1/caused", "X-Request-Id", "caused"), status(http.StatusServiceUnavailable))
	want(t, client.Get("/v1/missing"), status(http.StatusNotFound))

	lines := twoLines(t, log.String())
	holdsAll(t, lines[0], `error="503 Service Unavailable: Closed."`, "method=GET path=/v1/bare request_id=bare")
	holdsAll(t, lines[1], `error="no disk"`, "path=/v1/caused request_id=caused")
}

// unavailable answers 503 without a cause at GET /v1/bare, with one at GET /v1/caused.
var unavailable = serving(
	orbel.Get("/bare", failing(problem.New(http.StatusServiceUnavailable, "Closed."))),
	orbel.Get("/caused", failing(problem.New(http.StatusServiceUnavailable, "Closed.").WithCause(errors.New("no disk")))),
)

func TestTheLogNamesTheTraceOfTheRequest(t *testing.T) {
	const trace, parent, zeros = "4bf92f3577b34da6a3ce929d0e0e4736", "00f067aa0ba902b7", "0000000000000000"

	for traceparent, want := range map[string]string{
		"00-" + trace + "-" + parent + "-01":         "trace_id=" + trace,
		"cc-" + trace + "-" + parent + "-01-more":    "trace_id=" + trace,
		"00-" + trace + "-" + parent + "-01-more":    "",
		"ff-" + trace + "-" + parent + "-01":         "",
		"00-" + zeros + zeros + "-" + parent + "-01": "",
		"00-" + trace + "-" + zeros + "-01":          "",
		"trace":                                      "",
	} {
		if got := tracedAs(t, traceparent); got != want {
			t.Errorf("traceparent %s is logged %q, want %q", traceparent, got, want)
		}
	}
}

// tracedAs is the trace_id of the log of a request with this traceparent.
func tracedAs(t *testing.T, traceparent string) string {
	t.Helper()

	log := new(bytes.Buffer)
	orbeltest.New(t, api, atDebugLevel(log)).Get("/v1/users", "traceparent", traceparent)

	return regexp.MustCompile(`trace_id=\w+`).FindString(log.String())
}
