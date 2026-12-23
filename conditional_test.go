package orbel_test

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"math"
	"net/http"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework/v2"
	"github.com/orbelhq/go-framework/v2/orbeltest"
)

func TestAGetAnswersAnETagAnd304WhenItIsUnchanged(t *testing.T) {
	client, tag := withAda(t)

	if len(tag) != 24 || !strings.HasPrefix(tag, `"`) {
		t.Fatalf("ETag = %q, want a strong tag", tag)
	}

	want(t, client.Get("/v1/users/1", "If-None-Match", tag), status(http.StatusNotModified), emptyBody)
	want(t, client.Get("/v1/users/1", "If-None-Match", `"other", W/`+tag), status(http.StatusNotModified),
		header("ETag", tag))
	want(t, client.Get("/v1/users/1", "If-None-Match", `"other"`), status(http.StatusOK), header("ETag", tag))
	want(t, client.Send(bare(t, http.MethodHead, "/v1/users/1")), status(http.StatusOK), header("ETag", tag))
	want(t, client.Post("/v1/users", CreateParams{Email: "bob@example.com", Name: "Bob"}), status(http.StatusCreated),
		header("ETag", ""))
}

func TestIfMatchAnswers412WhenTheResourceChanged(t *testing.T) {
	client, tag := withAda(t)
	renamed := UpdateParams{Name: new("Ada L.")}

	want(t, client.Patch("/v1/users/1", renamed, "If-Match", tag), status(http.StatusOK))
	want(t, client.Patch("/v1/users/1", renamed, "If-Match", tag), status(http.StatusPreconditionFailed),
		body("detail", "If-Match does not name the current version of the resource: read it again, then retry."))
	want(t, client.Delete("/v1/users/1", "If-Match", tag), status(http.StatusPreconditionFailed))
	want(t, client.Delete("/v1/users/1", "If-Match", `"other", `+client.Get("/v1/users/1").Header.Get("ETag")),
		status(http.StatusNoContent))
	// A resource that is gone answers 404, as it would without If-Match (RFC 9110 §13.2.1).
	want(t, client.Delete("/v1/users/1", "If-Match", "*"), status(http.StatusNotFound))
	want(t, client.Patch("/v1/users/1", renamed), status(http.StatusNotFound))
}

// vault has a GET that requires a session beside a DELETE that does not and that checks no precondition.
var vault = serving(
	orbel.Get("/vault", answering(orbel.JSON{"pin": "4242"})).RequireSession(),
	orbel.Delete("/vault", answering(orbel.None{})),
)

func TestAWriteNeverRunsTheGetRouteOfItsPath(t *testing.T) {
	client := orbeltest.New(t, vault)
	guessed := `"` + base64.RawURLEncoding.EncodeToString(sha(`{"data":{"pin":"4242"}}`)[:16]) + `"`

	// The DELETE checks no precondition: it ignores If-Match, and the ETag of the GET it guards tells nothing.
	want(t, client.Delete("/v1/vault", "If-Match", guessed), status(http.StatusNoContent))
	want(t, client.Delete("/v1/vault", "If-Match", `"wrong"`), status(http.StatusNoContent))
}

func sha(text string) []byte {
	sum := sha256.Sum256([]byte(text))

	return sum[:]
}

func TestIfNoneMatchStopsAWriteThatWouldReplaceTheResource(t *testing.T) {
	client, tag := withAda(t)
	renamed := UpdateParams{Name: new("Ada L.")}

	want(t, client.Patch("/v1/users/1", renamed, "If-None-Match", "*"), status(http.StatusPreconditionFailed),
		body("detail", "If-None-Match names the current version of the resource: it was not changed."))
	want(t, client.Delete("/v1/users/1", "If-None-Match", "W/"+tag), status(http.StatusPreconditionFailed))
	want(t, client.Patch("/v1/users/1", renamed, "If-None-Match", `"other"`), status(http.StatusOK))
	want(t, client.Patch("/v1/users/9", renamed, "If-None-Match", "*"), status(http.StatusNotFound))
	want(t, client.Get("/v1/users/1"), body("data.name", "Ada L."))
}

func TestAResourceThatJSONCannotEncodeHasNoETagToCompare(t *testing.T) {
	client := orbeltest.New(t, func(app *orbel.App) {
		users := usersTable(app)
		app.Version(1, orbel.Routes{
			orbel.Post("/users", userHandler{users}.create),
			orbel.Patch("/ratios/{id:int}", func(r *orbel.Request, in UpdateParams) (User, error) {
				return users.Update(r.Context(), in.ID, in, orbel.Precondition(r, infinite))
			}),
		})
	})
	want(t, client.Post("/v1/users", CreateParams{Email: "ada@example.com", Name: "Ada"}), status(http.StatusCreated))

	want(t, client.Patch("/v1/ratios/1", nil, "If-Match", `"v1"`), status(http.StatusInternalServerError))
	want(t, client.Patch("/v1/ratios/1", nil), status(http.StatusOK))
}

// infinite is a view that JSON cannot encode.
func infinite(User) float64 { return math.Inf(1) }

// paths are ways to ask for user 1.
var paths = [][]string{{"/v1/users/1"}, {"/v1/users/1/"}, {"/users/1", "Accept-Version", "1"}}

func TestManyWritesWithOneETagAtOnceChangeTheResourceOnce(t *testing.T) {
	client, tag := withAda(t)

	var renames race

	renames.run(10, func(number int) *orbeltest.Response {
		path := paths[number%len(paths)]
		renamed := orbel.JSON{"name": fmt.Sprint("Ada ", number)}

		return client.Patch(path[0], renamed, append([]string{"If-Match", tag}, path[1:]...)...)
	})

	if renames.counts[http.StatusOK] != 1 || renames.counts[http.StatusPreconditionFailed] != 9 {
		t.Errorf("answers by status = %v, want one 200 and nine 412", renames.counts)
	}
}
