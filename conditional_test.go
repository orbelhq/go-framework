package orbel_test

import (
	"net/http"
	"testing"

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
		body("detail", "The resource changed since its ETag was read: read it again, then send its new ETag in If-Match."))
	want(t, client.Delete("/v1/users/1", "If-Match", tag), http.StatusPreconditionFailed)

	current := client.Get("/v1/users/1").Header.Get("ETag")

	want(t, client.Delete("/v1/users/1", "If-Match", `"other", `+current), http.StatusNoContent)
	want(t, client.Delete("/v1/users/1", "If-Match", "*"), http.StatusPreconditionFailed,
		body("detail", "The resource of If-Match does not exist."))
	want(t, client.Patch("/v1/users/1", UpdateParams{Name: &name}), http.StatusNotFound)
}
