package orbel_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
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
