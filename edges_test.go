package orbel_test

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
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
func edges(cfg orbel.Config) (*orbel.App, error) {
	app, err := orbel.New(cfg)
	if err != nil {
		return nil, err
	}

	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		orbel.Get(r, "/infinite", func(*orbel.Request, orbel.None) (any, error) {
			return orbel.JSON{"ratio": math.Inf(1)}, nil
		})
		orbel.Get(r, "/infinite-problem", func(*orbel.Request, orbel.None) (any, error) {
			taken := problem.New(http.StatusConflict, "Taken.")
			taken.Extensions = map[string]any{"ratio": math.Inf(1)}

			return nil, taken
		})
		orbel.Delete(r, "/sessions/current", func(r *orbel.Request, _ orbel.None) (any, error) {
			return nil, r.CheckPrecondition(nil)
		})
		orbel.Post(r, "/coupons", func(r *orbel.Request, in Coupon) (any, error) {
			return orbel.JSON{"code": in.Code}, nil
		})
	})

	return app, nil
}

func TestABodyThatJSONCannotEncodeIsALoggedInternalError(t *testing.T) {
	var log bytes.Buffer

	client := orbeltest.New(t, configured(edges, func(cfg *orbel.Config) {
		cfg.Logger = slog.New(slog.NewTextHandler(&log, nil))
	}))

	for _, path := range []string{"/v1/infinite", "/v1/infinite-problem"} {
		want(t, client.Get(path), http.StatusInternalServerError,
			header("Content-Type", "application/problem+json"), body("title", "Internal Server Error"))
	}

	if logged := log.String(); !strings.Contains(logged, "msg=\"internal error\"") ||
		!strings.Contains(logged, "msg=\"unencodable response\"") {
		t.Errorf("log = %s, want both errors", logged)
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

func numbers(cfg orbel.Config) (*orbel.App, error) {
	app, err := orbel.New(cfg)
	if err != nil {
		return nil, err
	}

	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		orbel.Post(r, "/numbers", func(r *orbel.Request, in Price) (any, error) { return in, nil })
	})

	return app, nil
}

// Price is the body of POST /v1/numbers.
type Price struct {
	Price float64 `json:"price"`
	Tags  []any   `json:"tags"`
	Count int64   `json:"count"`
}

func TestAnIntegerPastTheExactFloatsIsReadExactly(t *testing.T) {
	for body, want := range map[string]string{
		`{"count":9007199254740993}`: `"count":9007199254740993`,
		`{"count":36.0}`:             `"errors":{"count":["The count field must be an integer."]}`,
	} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/numbers", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()

		built(t, numbers).ServeHTTP(recorder, request)

		if !strings.Contains(recorder.Body.String(), want) {
			t.Errorf("POST %s = %d %s, want %s", body, recorder.Code, recorder.Body, want)
		}
	}
}

func TestAnInputThatItsOwnTypeRefusesIsAnInternalError(t *testing.T) {
	client := orbeltest.New(t, edges)

	want(t, client.Post("/v1/coupons", orbel.JSON{"code": "winter"}), http.StatusOK, body("data.code", "winter"))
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

func TestAMiddlewareCanFlushThroughTheAccessLog(t *testing.T) {
	app := built(t, configured(api, func(cfg *orbel.Config) {
		cfg.Logger = slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelDebug}))
	}))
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
