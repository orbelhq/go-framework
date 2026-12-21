package orbel_test

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
	"github.com/orbelhq/go-framework/problem"
)

// Code is a text that reads only in lower case: its UnmarshalJSON refuses the rest.
type Code string

func (c *Code) UnmarshalJSON(content []byte) error {
	if !bytes.Equal(bytes.ToLower(content), content) {
		return errors.New("a code is written in lower case")
	}

	*c = Code(strings.Trim(string(content), `"`))

	return nil
}

// Coupon is the input of POST /v1/coupons.
type Coupon struct {
	Code Code `json:"code" validate:"required"`
}

// edges is an API whose routes return what cannot be encoded, fail behind If-Match or read a dated input.
func edges() (*orbel.App, error) {
	app, err := orbel.New()
	if err != nil {
		return nil, err
	}

	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		r.Get("/infinite", func(*orbel.Request) (any, error) { return orbel.JSON{"ratio": math.Inf(1)}, nil })
		r.Get("/infinite-problem", func(*orbel.Request) (any, error) {
			taken := problem.New(http.StatusConflict, "Taken.")
			taken.Extensions = map[string]any{"ratio": math.Inf(1)}

			return nil, taken
		})
		r.Get("/broken", func(*orbel.Request) (any, error) { return nil, errors.New("disk failure") })
		r.Patch("/broken", func(*orbel.Request) (any, error) { return orbel.JSON{}, nil })
		r.Delete("/sessions/current", func(*orbel.Request) (any, error) { return nil, nil })
		r.Post("/coupons", func(r *orbel.Request) (any, error) {
			return orbel.JSON{"code": orbel.Input[Coupon](r).Code}, nil
		}).Input(Coupon{})
	})

	return app, nil
}

const internalError = `{"title":"Internal Server Error","status":500}` + "\n"

func TestABodyThatJSONCannotEncodeAnswersAPlain500(t *testing.T) {
	client := orbeltest.New(t, edges)

	for _, path := range []string{"/v1/infinite", "/v1/infinite-problem"} {
		if res := client.Get(path); res.Status != http.StatusInternalServerError || string(res.Body) != internalError {
			t.Errorf("GET %s = %d %s, want a plain 500", path, res.Status, res.Body)
		}
	}
}

func TestIfMatchNeedsAResourceToCompare(t *testing.T) {
	client := orbeltest.New(t, edges)

	want(
		t,
		client.Delete("/v1/sessions/current", "If-Match", "*"),
		http.StatusPreconditionFailed,
		body(
			"detail",
			"If-Match does not name the current version of the resource: read it again, then send its ETag.",
		),
	)
	want(t, client.Patch("/v1/broken", orbel.JSON{}, "If-Match", `"v1"`), http.StatusInternalServerError)
}

func TestAnAcceptVersionThatIsNotANumberIsIgnored(t *testing.T) {
	client := orbeltest.New(t, api)
	client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Ada"})

	want(t, client.Get("/users/1", "Accept-Version", "v1"), http.StatusOK)
	want(t, client.Get("/users/1", "Accept-Version", "latest"), http.StatusNotFound)
}

func TestABodyAboveItsLimitAnswers413(t *testing.T) {
	client := orbeltest.New(t, api)
	large := orbel.JSON{"name": strings.Repeat("a", 1<<20)}

	want(t, client.Post("/v1/users", large), http.StatusRequestEntityTooLarge,
		body("title", "Content Too Large"), body("detail", "The request body is larger than 1 MB."))

	form := orbeltest.Form{"avatar": orbeltest.File("ada.png", bytes.Repeat([]byte{1}, 11<<20))}

	want(t, orbeltest.New(t, avatars).PostForm("/v1/avatars", form), http.StatusRequestEntityTooLarge,
		body("detail", "The request body is larger than 10 MB."))
}

func TestABodyThatIsNotJSONAnswers400(t *testing.T) {
	app := built(t, api)
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/users", strings.NewReader(`{"name":`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	app.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "is not valid JSON.") {
		t.Errorf("POST invalid JSON = %d %s, want 400", recorder.Code, recorder.Body)
	}
}

func TestANumberTooLargeForAFloatIsRefusedOnItsField(t *testing.T) {
	request := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/v1/numbers",
		strings.NewReader(`{"price":1e999,"tags":[1e999]}`),
	)
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()

	built(t, numbers).ServeHTTP(recorder, request)

	if want := `"errors":{"price":["The price field must be a number."]}`; recorder.Code != 422 ||
		!strings.Contains(recorder.Body.String(), want) {
		t.Errorf("POST 1e999 = %d %s, want 422 with %s", recorder.Code, recorder.Body, want)
	}

	request = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/numbers", strings.NewReader(`null`))
	request.Header.Set("Content-Type", "application/json")
	recorder = httptest.NewRecorder()

	built(t, numbers).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "must be a JSON object") {
		t.Errorf("POST null = %d %s, want 400", recorder.Code, recorder.Body)
	}
}

func numbers() (*orbel.App, error) {
	app, err := orbel.New()
	if err != nil {
		return nil, err
	}

	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		r.Post("/numbers", func(r *orbel.Request) (any, error) { return orbel.Input[Price](r), nil }).Input(Price{})
	})

	return app, nil
}

// Price is the body of POST /v1/numbers.
type Price struct {
	Price float64 `json:"price"`
	Tags  []any   `json:"tags"`
}

func TestAnInputThatItsOwnTypeRefusesIsAnInternalError(t *testing.T) {
	client := orbeltest.New(t, edges)

	want(t, client.Post("/v1/coupons", orbel.JSON{"code": "winter"}), http.StatusCreated, body("data.code", "winter"))
	want(t, client.Post("/v1/coupons", orbel.JSON{"code": "WINTER"}), http.StatusInternalServerError)
}

func TestALargeProblemOrDocumentIsGzipped(t *testing.T) {
	t.Setenv("APP_DEBUG", "true")
	t.Setenv("APP_ENV", "local")
	res := orbeltest.New(t, api).Get("/openapi.json", "Accept-Encoding", "gzip")

	if res.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", res.Header.Get("Content-Encoding"))
	}

	reader, err := gzip.NewReader(bytes.NewReader(res.Body))
	if err != nil {
		t.Fatalf("the body is not gzip: %v", err)
	}

	if _, err := io.ReadAll(reader); err != nil {
		t.Errorf("the body is not gzip: %v", err)
	}
}

func TestAMiddlewareCanFlushInDebug(t *testing.T) {
	t.Setenv("APP_DEBUG", "true")
	t.Setenv("APP_ENV", "local")
	app := built(t, api)
	app.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r)

			if err := http.NewResponseController(w).Flush(); err != nil {
				t.Errorf("Flush() = %v", err)
			}
		})
	})
	recorder := httptest.NewRecorder()

	app.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/v1/users", nil))

	if !recorder.Flushed {
		t.Error("the response was not flushed")
	}
}

func TestAnEnvFileOutsideTheFolderIsRefused(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secrets.env")

	if err := os.WriteFile(outside, []byte("APP_KEY=x\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(outside, filepath.Join(dir, ".env")); err != nil {
		t.Fatal(err)
	}

	t.Chdir(dir)

	if _, err := orbel.New(); err == nil || !strings.Contains(err.Error(), "cannot read .env") {
		t.Errorf("New() = %v, want the error of .env", err)
	}
}

func TestOnlyAJSONMediaTypeIsRead(t *testing.T) {
	client := orbeltest.New(t, api)
	ada := orbel.JSON{"name": "Ada", "email": "ada@example.com"}

	for _, media := range []string{"text/json", "application/xjson", "text/plain"} {
		want(t, client.Post("/v1/users", ada, "Content-Type", media), http.StatusUnsupportedMediaType)
	}

	want(t, client.Post("/v1/users", ada, "Content-Type", "application/merge-patch+json"), http.StatusCreated)
	grace := orbel.JSON{"name": "Grace", "email": "grace@example.com"}
	want(t, client.Post("/v1/users", grace, "Content-Type", "application/json; charset=utf-8"), http.StatusCreated)
}

func TestAJSONResponseEscapesHTML(t *testing.T) {
	created := orbeltest.New(t, api).Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "<b>Ada & co</b>"})

	if !strings.Contains(string(created.Body), `"\u003cb\u003eAda \u0026 co\u003c/b\u003e"`) {
		t.Errorf("body = %s, want <, > and & escaped", created.Body)
	}
}
