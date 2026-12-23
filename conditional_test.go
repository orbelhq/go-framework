package orbel_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"math"
	"net/http"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/domain"
	"github.com/orbelhq/go-framework/v3/orbeltest"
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
}

func TestAWriteAnswersTheETagOfTheNextGet(t *testing.T) {
	client, _ := withAda(t)
	created := client.Post("/v1/users", CreateParams{Email: "bob@example.com", Name: "Bob"})
	want(t, created, status(http.StatusCreated), header("ETag", client.Get("/v1/users/2").Header.Get("ETag")))

	changed := client.Patch("/v1/users/2", UpdateParams{Name: new("Rob")}, "If-Match", created.Header.Get("ETag"))
	want(t, changed, status(http.StatusOK), header("ETag", client.Get("/v1/users/2").Header.Get("ETag")))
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

	// The DELETE checks no precondition: it refuses any If-Match, so that it tells nothing of the GET that is guarded.
	refused := body("detail", "This route does not check If-Match: send the request without it.")
	want(t, client.Delete("/v1/vault", "If-Match", guessed), status(http.StatusPreconditionFailed), refused)
	want(t, client.Delete("/v1/vault", "If-Match", `"wrong"`), status(http.StatusPreconditionFailed), refused)
	want(t, client.Delete("/v1/vault"), status(http.StatusNoContent), header("ETag", ""))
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
			}).Precondition(),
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

// Purchase is an aggregate, whose response names its version.
type Purchase struct {
	ID      int    `json:"id"`
	Status  string `json:"status"`
	Version string `json:"-"`
}

func (order Purchase) ResourceVersion() string { return order.Version }

// ordersAt is an API of one order at this version, whose payment needs If-Match.
func ordersAt(version string) func(app *orbel.App) {
	show := answering(Purchase{ID: 7, Status: "placed", Version: version})

	return serving(
		orbel.Get("/orders/{id:int}", show),
		orbel.Put("/orders/{id:int}", show),
		orbel.Put("/orders/{id:int}/note", show),
		orbel.Post("/orders/{id:int}/pay", func(r *orbel.Request, _ orbel.None) (Purchase, error) {
			return Purchase{ID: 7, Status: "paid", Version: "4"}, orbel.VersionPrecondition[string](r)(version)
		}).RequirePrecondition(),
		orbel.Post("/orders/{id:int}/cancel", func(r *orbel.Request, _ orbel.None) (Purchase, error) {
			return Purchase{ID: 7}, orbel.VersionPrecondition[int](r)(3)
		}),
	)
}

func TestAVersionedResponseIsTaggedByItsVersion(t *testing.T) {
	client := orbeltest.New(t, ordersAt("3"))

	want(t, client.Get("/v1/orders/7"), status(http.StatusOK), header("ETag", `"3"`))
	want(t, client.Get("/v1/orders/7", "If-None-Match", `W/"3"`), status(http.StatusNotModified))
	want(t, client.Put("/v1/orders/7", nil), status(http.StatusOK), header("ETag", `"3"`))
	// What no GET shows is no version of a resource.
	want(t, client.Put("/v1/orders/7/note", nil), status(http.StatusOK), header("ETag", ""))
}

func TestAnActionAnswersTheETagOfTheVersionThatItNames(t *testing.T) {
	order := Purchase{ID: 7, Status: "paid", Version: "4"}
	client := orbeltest.New(t, serving(
		orbel.Post("/orders/{id:int}/pay", answering(order)),
		orbel.Post("/orders/{id:int}/ship", answering(orbel.Response[*Purchase]{Body: &order})),
		orbel.Post("/orders/{id:int}/draft", answering(Purchase{ID: 7})),
		orbel.Post("/orders/{id:int}/forget", answering((*Purchase)(nil))),
		orbel.Post("/orders/{id:int}/export", answering(orbel.Accepted[Purchase]{Body: order})),
		orbel.Delete("/orders/{id:int}", answering(order)),
		orbel.Get("/users/{id:int}", answering(User{ID: 1})), orbel.Post("/users/{id:int}/greet", answering(User{ID: 1})),
	))

	paid := client.Post("/v1/orders/7/pay", nil, "If-None-Match", `"4"`)
	want(t, paid, status(http.StatusOK), header("ETag", `"4"`), body("data.status", "paid"))
	want(t, client.Post("/v1/orders/7/ship", nil), status(http.StatusOK), header("ETag", `"4"`))
	want(t, client.Post("/v1/orders/7/draft", nil), status(http.StatusOK), header("ETag", ""))
	want(t, client.Post("/v1/orders/7/forget", nil), status(http.StatusOK), header("ETag", ""))
	// The hash of the JSON of an action may not be that of the GET: no tag rather than a wrong 412.
	want(t, client.Post("/v1/users/1/greet", nil), status(http.StatusOK), header("ETag", ""))
	want(t, client.Post("/v1/orders/7/export", nil), status(http.StatusAccepted), header("ETag", ""))
	want(t, client.Delete("/v1/orders/7"), status(http.StatusOK), header("ETag", ""))
}

func TestARequiredPreconditionAnswers428WithoutIfMatch(t *testing.T) {
	client := orbeltest.New(t, ordersAt("3"))

	want(t, client.Post("/v1/orders/7/pay", nil), status(http.StatusPreconditionRequired),
		body("detail", "Send If-Match with the ETag that a GET of the resource gives."))
	want(t, client.Post("/v1/orders/7/pay", nil, "If-Match", `W/"3"`), status(http.StatusPreconditionFailed))
	want(t, client.Post("/v1/orders/7/pay", nil, "If-Match", `"3"`), status(http.StatusOK), header("ETag", `"4"`))
}

func TestAMistakeOfAPreconditionIsAnErrorOfTheServer(t *testing.T) {
	broken := orbeltest.New(t, ordersAt("a b"), inDebug)
	detail := `orbel: the version "a b" holds a space, a quote or no ASCII, or ends with -gzip`

	want(t, broken.Get("/v1/orders/7"), status(http.StatusInternalServerError), body("detail", detail))
	want(t, orbeltest.New(t, ordersAt("a-gzip"), inDebug).Get("/v1/orders/7"),
		body("detail", `orbel: the version "a-gzip" holds a space, a quote or no ASCII, or ends with -gzip`))
	want(t, broken.Post("/v1/orders/7/pay", nil, "If-Match", `"3"`), body("detail", detail))
	want(t, broken.Post("/v1/orders/7/cancel", nil), body("detail",
		"orbel: POST /v1/orders/{id:int}/cancel checks If-Match: declare it with .Precondition()"))
}

func TestAHandlerThatForgetsItsPreconditionIsAnErrorOfTheServer(t *testing.T) {
	var log bytes.Buffer

	client := orbeltest.New(t, serving(
		orbel.Patch("/a", ok).Precondition(), orbel.Put("/a", ok).RequirePrecondition(),
		orbel.Delete("/a", failing(domain.NotFound("Nothing is here."))).Precondition(),
	), logging(&log))

	for method, answer := range map[string]int{http.MethodPatch: 500, http.MethodPut: 500, http.MethodDelete: 404} {
		want(t, client.Send(bare(t, method, "/v1/a"), "If-Match", `"3"`), status(answer))
	}

	want(t, client.Patch("/v1/a", nil), status(http.StatusOK))
	holdsAll(t, log.String(), "orbel: PATCH /v1/a declares Precondition() but never compared If-Match")
}

func TestAPreconditionThatNoRequestCouldMeetStopsTheStart(t *testing.T) {
	holdsAll(t, refusal(t, serving(orbel.Get("/a", ok).Precondition())), "GET /v1/a: only a write checks If-Match")
	holdsAll(t, refusal(t, serving(orbel.Post("/a", ok).RequirePrecondition().MCP())),
		"POST /v1/a: an AI agent sends no If-Match")
}

// expecting is an API whose use case compares the version that the client saw with 3, or "a" for a text.
func expecting(app *orbel.App) {
	app.Problems(orbel.ProblemIs(errStale, http.StatusPreconditionFailed))
	app.Routes(orbel.Routes{
		orbel.Patch("/numbers", expectVersion(3)).Precondition(), orbel.Patch("/texts", expectVersion("a")).Precondition(),
		orbel.Patch("/undeclared", expectVersion(3)),
	})
}

// expectVersion is a handler whose use case refuses another version than the current one.
func expectVersion[Version int | string](current Version) orbel.HandlerFunc[orbel.None, orbel.JSON] {
	return func(r *orbel.Request, _ orbel.None) (orbel.JSON, error) {
		seen, sent, err := orbel.IfMatchVersion[Version](r)
		if err == nil && sent && seen != current {
			err = fmt.Errorf("pay: %w", errStale)
		}

		return orbel.JSON{"sent": sent}, err
	}
}

func TestAUseCaseComparesTheVersionOfIfMatchItself(t *testing.T) {
	client := orbeltest.New(t, expecting)

	want(t, client.Patch("/numbers", nil, "If-Match", `"3"`), status(http.StatusOK), body("data.sent", true))
	want(t, client.Patch("/numbers", nil, "If-Match", `"3-gzip"`), status(http.StatusOK), body("data.sent", true))
	want(t, client.Patch("/numbers", nil, "If-Match", "*"), status(http.StatusOK), body("data.sent", false))
	want(t, client.Patch("/numbers", nil), status(http.StatusOK), body("data.sent", false))
	want(t, client.Patch("/numbers", nil, "If-Match", `"2"`), status(http.StatusPreconditionFailed),
		body("detail", "the order has changed"))
	want(t, client.Patch("/texts", nil, "If-Match", `"a"`), status(http.StatusOK), body("data.sent", true))
	want(t, client.Patch("/texts", nil, "If-Match", `"b"`), status(http.StatusPreconditionFailed))
}

func TestAnIfMatchThatNamesNoVersionIsRefused(t *testing.T) {
	client := orbeltest.New(t, expecting, inDebug)

	for _, tag := range []string{`"x"`, `"03"`, `W/"3"`, "3"} {
		want(t, client.Patch("/numbers", nil, "If-Match", tag), status(http.StatusPreconditionFailed),
			body("detail", "If-Match does not name the current version of the resource: read it again, then retry."))
	}

	want(t, client.Patch("/numbers", nil, "If-Match", `"2", "3"`), status(http.StatusBadRequest),
		body("detail", "Send one ETag in If-Match: this route compares one version."))
	want(t, client.Patch("/undeclared", nil), status(http.StatusInternalServerError),
		body("detail", "orbel: PATCH /undeclared checks If-Match: declare it with .Precondition()"))
}
