package orbel_test

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

func TestAGetAnswersAnETagAnd304WhenItIsUnchanged(t *testing.T) {
	client := orbeltest.New(t, api)
	client.Post("/v1/users", CreateParams{Email: "ada@example.com", Name: "Ada"})

	first := client.Get("/v1/users/1")
	tag := first.Header.Get("ETag")

	if len(tag) != 24 || tag[0] != '"' {
		t.Fatalf("ETag = %q, want a strong tag", tag)
	}

	unchanged := client.Get("/v1/users/1", "If-None-Match", tag)

	if unchanged.Status != http.StatusNotModified || len(unchanged.Body) != 0 {
		t.Errorf("GET with If-None-Match = %d, %q, want 304 without a body", unchanged.Status, unchanged.Body)
	}

	want(t, client.Get("/v1/users/1", "If-None-Match", `"other", W/`+tag), http.StatusNotModified, header("ETag", tag))
	want(t, client.Get("/v1/users/1", "If-None-Match", `"other"`), http.StatusOK, header("ETag", tag))
	want(t, client.Request(http.MethodHead, "/v1/users/1", nil), http.StatusOK, header("ETag", tag))
	want(t, client.Post("/v1/users", CreateParams{Email: "bob@example.com", Name: "Bob"}), http.StatusCreated,
		header("ETag", ""))
}

func TestIfMatchAnswers412WhenTheResourceChanged(t *testing.T) {
	client := orbeltest.New(t, api)
	client.Post("/v1/users", CreateParams{Email: "ada@example.com", Name: "Ada"})

	tag := client.Get("/v1/users/1").Header.Get("ETag")
	name := "Ada L."

	want(t, client.Patch("/v1/users/1", UpdateParams{Name: &name}, "If-Match", tag), http.StatusOK)
	want(t, client.Patch("/v1/users/1", UpdateParams{Name: &name}, "If-Match", tag), http.StatusPreconditionFailed,
		body("detail", "If-Match does not name the current version of the resource: read it again, then send its ETag."))
	want(t, client.Delete("/v1/users/1", "If-Match", tag), http.StatusPreconditionFailed)

	current := client.Get("/v1/users/1").Header.Get("ETag")

	want(t, client.Delete("/v1/users/1", "If-Match", `"other", `+current), http.StatusNoContent)
	// A resource that is gone answers 404, as it would without If-Match (RFC 9110 §13.2.1).
	want(t, client.Delete("/v1/users/1", "If-Match", "*"), http.StatusNotFound)
	want(t, client.Patch("/v1/users/1", UpdateParams{Name: &name}), http.StatusNotFound)
}

// vault has a GET that requires a session beside a DELETE that does not, and a PUT that checks no precondition.
func vault(cfg orbel.Config) (*orbel.App, error) {
	app, err := orbel.New(cfg)
	if err != nil {
		return nil, err
	}

	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		orbel.Get(r, "/vault/{id}", func(*orbel.Request, orbel.None) (any, error) {
			return orbel.JSON{"pin": "4242"}, nil
		}).RequireSession()
		orbel.Delete(r, "/vault/{id}", func(*orbel.Request, orbel.None) (any, error) { return nil, nil })
		orbel.Put(r, "/notes", func(*orbel.Request, orbel.None) (any, error) { return nil, nil })
	})

	return app, nil
}

func TestAWriteNeverRunsTheGetRouteOfItsPath(t *testing.T) {
	client := orbeltest.New(t, vault)
	guessed := `"` + base64.RawURLEncoding.EncodeToString(sha(`{"data":{"pin":"4242"}}`)[:16]) + `"`

	// The DELETE checks no precondition: it ignores If-Match, and the ETag of the GET it guards tells nothing.
	want(t, client.Delete("/v1/vault/1", "If-Match", guessed), http.StatusNoContent)
	want(t, client.Delete("/v1/vault/1", "If-Match", `"wrong"`), http.StatusNoContent)
	want(t, client.Put("/notes", nil, "Accept-Version", "1", "If-Match", `"wrong"`), http.StatusNoContent)
}

func sha(text string) []byte {
	sum := sha256.Sum256([]byte(text))

	return sum[:]
}

func TestIfNoneMatchStopsAWriteThatWouldReplaceTheResource(t *testing.T) {
	client := orbeltest.New(t, api)
	client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Ada"})
	tag := client.Get("/v1/users/1").Header.Get("ETag")
	name := "Ada L."

	want(t, client.Patch("/v1/users/1", UpdateParams{Name: &name}, "If-None-Match", "*"), http.StatusPreconditionFailed,
		body("detail", "If-None-Match matches the current resource: it was not changed."))
	want(t, client.Delete("/v1/users/1", "If-None-Match", "W/"+tag), http.StatusPreconditionFailed)
	want(t, client.Patch("/v1/users/1", UpdateParams{Name: &name}, "If-None-Match", `"other"`), http.StatusOK)
	want(t, client.Patch("/v1/users/9", UpdateParams{Name: &name}, "If-None-Match", "*"), http.StatusNotFound)
	want(t, client.Get("/v1/users/1"), 0, body("data.name", "Ada L."))
}

func TestAResourceThatJSONCannotEncodeHasNoETagToCompare(t *testing.T) {
	client := orbeltest.New(t, responses)

	want(t, client.Patch("/v1/ratio", nil, "If-Match", `"v1"`), http.StatusInternalServerError)
	want(t, client.Patch("/v1/ratio", nil), http.StatusNoContent)
}
