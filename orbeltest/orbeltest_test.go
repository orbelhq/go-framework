package orbeltest_test

import (
	"errors"
	"fmt"
	"math"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/orbeltest"
	_ "modernc.org/sqlite"
)

// recorder is a test that records why it failed, to check the failures of the client.
type recorder struct {
	testing.TB
	failures []string
}

// Fatalf records the failure and stops the call, as the one of a test does.
func (r *recorder) Fatalf(format string, args ...any) {
	r.failures = append(r.failures, fmt.Sprintf(format, args...))

	runtime.Goexit()
}

// failsWith fails the test unless the call fails its own test once, with a message that starts with want.
func failsWith(t *testing.T, want string, call func(tb testing.TB)) {
	t.Helper()

	var ended sync.WaitGroup

	test := &recorder{TB: t}

	ended.Go(func() { call(test) })
	ended.Wait()

	if len(test.failures) != 1 || !strings.HasPrefix(test.failures[0], want) {
		t.Errorf("failures = %q, want %q", test.failures, want)
	}
}

// empty is an API without routes.
func empty(*orbel.App) {}

func TestTheClientFailsTheTestOnWhatItCannotDo(t *testing.T) {
	failsWith(t, "cannot build the API: orbel: the version 0 is below 1 or declared twice", func(tb testing.TB) {
		tb.Helper()
		orbeltest.New(tb, func(app *orbel.App) { app.Version(0) })
	})
	failsWith(t, "cannot encode the body: json: unsupported value: +Inf", func(tb testing.TB) {
		tb.Helper()
		orbeltest.New(tb, empty).Post("/v1/ratios", orbel.JSON{"ratio": math.Inf(1)})
	})
	failsWith(t, `GET /health: the headers come in pairs, name then value: ["X-Request-Id"]`, func(tb testing.TB) {
		tb.Helper()
		orbeltest.New(tb, empty).Get("/health", "X-Request-Id")
	})
	failsWith(t, "cannot decode the body into *int", func(tb testing.TB) {
		tb.Helper()
		orbeltest.New(tb, empty).Get("/missing").Decode(new(int))
	})
}

// project makes a project with a migration, and moves the test to the folder of a package in it.
func project(t *testing.T, migration string) {
	t.Helper()

	folder := t.TempDir()
	migrations, inside := filepath.Join(folder, "database", "migrations"), filepath.Join(folder, "internal", "users")
	err := errors.Join(os.MkdirAll(migrations, 0o750), os.MkdirAll(inside, 0o750),
		os.WriteFile(filepath.Join(folder, "go.mod"), []byte("module app\n"), 0o600),
		os.WriteFile(filepath.Join(migrations, "0001_create_users.sql"), []byte(migration), 0o600))

	if err != nil {
		t.Fatal(err)
	}

	t.Chdir(inside)
}

func TestNewAppliesTheMigrationsOfTheProject(t *testing.T) {
	project(t, "CREATE TABLE users (id INTEGER PRIMARY KEY);")

	client := orbeltest.New(t, empty)
	if _, err := client.App().DB().ExecContext(t.Context(), "INSERT INTO users DEFAULT VALUES"); err != nil {
		t.Error(err)
	}
}

func TestConfigFailsTheTestOnAMigrationThatFails(t *testing.T) {
	project(t, "CREATE TABLE;")

	failsWith(t, "cannot migrate the database of the test:", func(tb testing.TB) {
		tb.Helper()
		orbeltest.Config(tb)
	})
}

func TestNewFailsTheTestOfAProjectThatServesOtherDomains(t *testing.T) {
	project(t, "CREATE TABLE users (id INTEGER PRIMARY KEY);")

	if err := os.WriteFile("routes.go", []byte("package users\n\nfunc Routes() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	failsWith(t, "bootstrap/domains_gen.go is not up to date with the folders of internal/: run go generate ./...",
		func(tb testing.TB) {
			tb.Helper()
			orbeltest.New(tb, empty)
		})
}

func TestNewFailsTheTestOfAProjectWithADomainThatAnswersNobody(t *testing.T) {
	project(t, "CREATE TABLE users (id INTEGER PRIMARY KEY);")

	if err := os.WriteFile("handler.go", []byte("package users\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	failsWith(t, "cannot serve the domains of the project: internal/users/handler.go answers nobody", func(tb testing.TB) {
		tb.Helper()
		orbeltest.New(tb, empty)
	})
}

func TestConfigTakesNothingOfTheEnvironmentAndNewChangesIt(t *testing.T) {
	t.Setenv("APP_DEBUG", "true")
	t.Setenv("APP_NAME", "Library")

	cfg := orbeltest.New(t, empty, func(cfg *orbel.Config) { cfg.Name = "Shop" }).App().Config()
	if cfg.Name != "Shop" || cfg.Debug || cfg.Environment != "testing" {
		t.Errorf("Config() = %+v, want the shop, in the environment testing, out of debug", cfg)
	}
}

// echo is an API that answers the headers A and B, and the text of a form.
func echo(app *orbel.App) {
	answer := func(r *orbel.Request, in struct {
		File *multipart.FileHeader `json:"file"`
		Name string                `json:"name"`
	}) (map[string]string, error) {
		return map[string]string{"a": r.Header.Get("A"), "b": r.Header.Get("B"), "name": in.Name}, nil
	}

	app.Version(1, orbel.Routes{orbel.Post("/echo", answer), orbel.Put("/echo", answer), orbel.Patch("/echo", answer)})
}

func TestTheClientSendsItsHeadersAndItsBody(t *testing.T) {
	client := orbeltest.New(t, echo)
	ada := orbel.JSON{"name": "Ada"}
	headers := []string{"A", "1", "B", "2"}
	form := orbeltest.Form{"name": "Ada", "file": orbeltest.File("ada.txt", []byte("Ada"))}

	for _, response := range []*orbeltest.Response{
		client.Post("/v1/echo", ada, headers...), client.Put("/v1/echo", ada, headers...),
		client.Patch("/v1/echo", ada, headers...), client.PostForm("/v1/echo", form, headers...),
	} {
		if string(response.Body) != `{"data":{"a":"1","b":"2","name":"Ada"}}` {
			t.Errorf("response = %d %s, want the headers and the name echoed", response.Status, response.Body)
		}
	}
}

func TestTheClientSendsARequestToTheHostOfItsHeader(t *testing.T) {
	client := orbeltest.New(t, empty, func(cfg *orbel.Config) { cfg.Debug = true })

	if got := client.Delete("/docs", "Host", "example.com").Status; got != http.StatusMisdirectedRequest {
		t.Errorf("DELETE /docs of example.com = %d, want 421", got)
	}
}
