package orbel_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
)

// FuzzABodyNeverAnswers500 sends any body to a route with an input: the API answers it, or refuses it with a 4xx,
// and never fails.
func FuzzABodyNeverAnswers500(f *testing.F) {
	for _, seed := range []string{`{"name":"Ada","email":"ada@example.com"}`, `{"name":1e999}`, `null`, `[]`, `{"a":`,
		`{"name":"` + strings.Repeat("a", 300) + `"}`, `{"email":{"$ne":null}}`, "\x00", `{"name":"Ada","name":2}`} {
		f.Add(seed)
	}

	app := isolated(f)

	f.Fuzz(func(t *testing.T, body string) {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/users", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		app.ServeHTTP(recorder, request)

		if recorder.Code >= http.StatusInternalServerError {
			t.Errorf("POST %q = %d %s", body, recorder.Code, recorder.Body)
		}
	})
}

// FuzzConditionalHeadersNeverAnswer500 sends any If-Match and If-None-Match: the API compares them as entity tags,
// and never fails.
func FuzzConditionalHeadersNeverAnswer500(f *testing.F) {
	for _, seed := range [][2]string{{`*`, ``}, {``, `*`}, {`W/"x"`, `"a", "b"`}, {`"`, `,,`}, {`"x`, `W/`}} {
		f.Add(seed[0], seed[1])
	}

	app := isolated(f)

	f.Fuzz(func(t *testing.T, ifMatch, ifNoneMatch string) {
		for _, method := range []string{http.MethodGet, http.MethodPatch} {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequestWithContext(t.Context(), method, "/v1/users/1", strings.NewReader(`{"name":"Ada"}`))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("If-Match", ifMatch)
			request.Header.Set("If-None-Match", ifNoneMatch)
			app.ServeHTTP(recorder, request)

			if recorder.Code >= http.StatusInternalServerError {
				t.Errorf("%s with %q, %q = %d %s", method, ifMatch, ifNoneMatch, recorder.Code, recorder.Body)
			}
		}
	})
}

// isolated is the API of the tests, with its tables, uploads and cache in folders of the fuzz test.
func isolated(f *testing.F) *orbel.App {
	f.Helper()

	for _, name := range []string{"STORAGE_PATH", "UPLOAD_PATH", "CACHE_PATH"} {
		f.Setenv(name, f.TempDir())
	}

	return built(f, api)
}
