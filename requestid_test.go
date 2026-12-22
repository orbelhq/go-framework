package orbel_test

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
	"github.com/orbelhq/go-framework/problem"
)

// generatedIDs are the request IDs the API makes: 26 base32 characters.
var generatedIDs = regexp.MustCompile(`^[A-Z2-7]{26}$`)

func TestEveryResponseCarriesARequestID(t *testing.T) {
	client := orbeltest.New(t, versioned(whoamiRoutes))
	want(
		t,
		client.Get("/v1/whoami", "X-Request-Id", "abc-123"),
		http.StatusOK,
		header("X-Request-Id", "abc-123"),
		header("X-Content-Type-Options", "nosniff"),
		body("data.id", "abc-123"),
	)
	want(t, client.Get("/health", "X-Request-Id", "no spaces allowed"), 0, generatedID)
	want(t, client.Get("/v1/missing"), 0, generatedID)
}

// whoamiRoutes answer the request ID with GET /v1/whoami.
func whoamiRoutes(r *orbel.Router, _ *orbel.App) {
	orbel.Get(r, "/whoami", func(r *orbel.Request, _ orbel.None) (any, error) {
		return orbel.JSON{"id": r.RequestID()}, nil
	})
}

// generatedID checks that the response carries a request ID the API made.
func generatedID(t *testing.T, res *orbeltest.Response) {
	t.Helper()

	if id := res.Header.Get("X-Request-Id"); !generatedIDs.MatchString(id) {
		t.Errorf("X-Request-Id = %q, want 26 base32 characters", id)
	}
}

// logged is the API of the builder, logging in text to log.
func logged(
	build func(cfg orbel.Config) (*orbel.App, error), log *bytes.Buffer,
) func(cfg orbel.Config) (*orbel.App, error) {
	return configured(build, func(cfg *orbel.Config) { cfg.Logger = slog.New(slog.NewTextHandler(log, nil)) })
}

func TestTheDebugLevelLogsOneLinePerRequest(t *testing.T) {
	client, log := debugLogged(t)
	want(t, client.Get("/v1/users?name=secret", "X-Request-Id", "abc-123"), http.StatusOK)
	want(t, client.Get("/v1/missing"), http.StatusNotFound)

	lines := twoLines(t, log.String())
	holdsAll(t, lines[0], "method=GET path=/v1/users status=200", "request_id=abc-123")
	holdsAll(t, lines[1], "path=/v1/missing status=404")

	if strings.Contains(log.String(), "secret") {
		t.Errorf("log = %q, want no query string", log.String())
	}
}

// debugLogged is a client of the API of the tests, logging in text at the debug level to the buffer.
func debugLogged(t *testing.T) (*orbeltest.Client, *bytes.Buffer) {
	t.Helper()

	log := new(bytes.Buffer)
	debug := slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug}))

	return orbeltest.New(t, configured(api, func(cfg *orbel.Config) { cfg.Logger = debug })), log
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
	t.Setenv("APP_DEBUG", "true")
	t.Setenv("APP_ENV", "local")

	var log bytes.Buffer

	want(t, orbeltest.New(t, logged(api, &log)).Get("/v1/users"), http.StatusOK)

	if log.Len() != 0 {
		t.Errorf("log = %q, want nothing below the debug level", log.String())
	}
}

func TestARequestIDHoldsSafeBytesOnly(t *testing.T) {
	client := orbeltest.New(t, api)

	for id, kept := range map[string]bool{
		"Abc.9_z-Z": true, strings.Repeat("a", 64): true, strings.Repeat("a", 65): false, "a/b": false, "é": false,
		"a b": false,
	} {
		keepsID(t, client, id, kept)
	}
}

// keepsID fails the test unless the API keeps the request ID it is given exactly when kept.
func keepsID(t *testing.T, client *orbeltest.Client, id string, kept bool) {
	t.Helper()

	if got := client.Get("/health", "X-Request-Id", id).Header.Get("X-Request-Id"); (got == id) != kept {
		t.Errorf("X-Request-Id %q gives %q, kept = %v", id, got, kept)
	}
}

func TestARecordOfAHandlerCarriesTheRequestID(t *testing.T) {
	var log bytes.Buffer

	client := orbeltest.New(t, logged(versioned(notingRoutes), &log))
	want(t, client.Post("/v1/notes", nil, "X-Request-Id", "abc-123"), http.StatusNoContent)

	lines := twoLines(t, log.String())
	holdsAll(t, lines[0], `msg="with context" id=3 request_id=abc-123`)
	holdsAll(t, lines[1], `msg=without`)

	if strings.Contains(lines[1], "request_id") {
		t.Errorf("line = %q, want no request id without the context of the request", lines[1])
	}
}

// notingRoutes log one record with the context of the request, and one without, at POST /v1/notes, a tool of MCP.
func notingRoutes(r *orbel.Router, app *orbel.App) {
	logger := app.Config().Logger

	orbel.Post(r, "/notes", func(r *orbel.Request, _ orbel.None) (orbel.None, error) {
		logger.InfoContext(r.Context(), "with context", slog.Int("id", 3))
		logger.Info("without")

		return orbel.None{}, nil
	}).MCP()
}

func TestARecordOfAToolCallCarriesTheIDOfTheMCPRequest(t *testing.T) {
	var log bytes.Buffer

	client := orbeltest.New(t, logged(versioned(notingRoutes), &log))
	id := callTool(client, "post_v1_notes", orbel.JSON{}).Header.Get("X-Request-Id")

	holdsAll(t, twoLines(t, log.String())[0], "request_id="+id)
}

func TestALoggerWithAttributesOrAGroupKeepsTheRequestID(t *testing.T) {
	var log bytes.Buffer

	client := orbeltest.New(t, logged(versioned(derivedRoutes), &log))
	want(t, client.Post("/v1/notes", nil, "X-Request-Id", "abc-123"), http.StatusNoContent)

	lines := twoLines(t, log.String())
	holdsAll(t, lines[0], "domain=notes request_id=abc-123")
	holdsAll(t, lines[1], "notes.request_id=abc-123")
}

// derivedRoutes log with a logger of an attribute, then of a group, at POST /v1/notes.
func derivedRoutes(r *orbel.Router, app *orbel.App) {
	logger := app.Config().Logger

	orbel.Post(r, "/notes", func(r *orbel.Request, _ orbel.None) (orbel.None, error) {
		logger.With("domain", "notes").InfoContext(r.Context(), "attribute")
		logger.WithGroup("notes").InfoContext(r.Context(), "group")

		return orbel.None{}, nil
	})
}

func TestTheConfigurationOfAnAppGivesTheRequestIDOnce(t *testing.T) {
	var log bytes.Buffer

	client := orbeltest.New(t, logged(rebuilt, &log))
	want(t, client.Post("/v1/notes", nil, "X-Request-Id", "abc-123"), http.StatusNoContent)

	if line := twoLines(t, log.String())[0]; strings.Count(line, "request_id") != 1 {
		t.Errorf("line = %q, want one request id", line)
	}
}

// rebuilt is an API made of the configuration that another one gives.
func rebuilt(cfg orbel.Config) (*orbel.App, error) {
	first, err := orbel.New(cfg)
	if err != nil {
		return nil, err
	}

	return versioned(notingRoutes)(first.Config())
}

func TestEveryServerErrorIsLoggedWithItsRequest(t *testing.T) {
	var log bytes.Buffer

	client := orbeltest.New(t, logged(versioned(unavailableRoutes), &log))
	want(t, client.Get("/v1/bare", "X-Request-Id", "bare"), http.StatusServiceUnavailable)
	want(t, client.Get("/v1/caused", "X-Request-Id", "caused"), http.StatusServiceUnavailable)
	want(t, client.Get("/v1/missing"), http.StatusNotFound)

	lines := twoLines(t, log.String())
	holdsAll(t, lines[0], `error="503 Service Unavailable: Closed."`, "method=GET path=/v1/bare request_id=bare")
	holdsAll(t, lines[1], `error="no disk"`, "path=/v1/caused request_id=caused")
}

// unavailableRoutes answer 503 without a cause at GET /v1/bare, with one at GET /v1/caused.
func unavailableRoutes(r *orbel.Router, _ *orbel.App) {
	orbel.Get(r, "/bare", func(*orbel.Request, orbel.None) (orbel.None, error) {
		return orbel.None{}, problem.New(http.StatusServiceUnavailable, "Closed.")
	})
	orbel.Get(r, "/caused", func(*orbel.Request, orbel.None) (orbel.None, error) {
		return orbel.None{}, problem.New(http.StatusServiceUnavailable, "Closed.").WithCause(errors.New("no disk"))
	})
}
