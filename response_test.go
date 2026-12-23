package orbel_test

import (
	"math"
	"net/http"
	"strconv"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework/v2"
	"github.com/orbelhq/go-framework/v2/orbeltest"
)

// Note is a resource that a Created can answer.
type Note struct {
	ID    string  `json:"id"`
	Ratio float64 `json:"ratio"`
}

// cookieOf is a cookie of a response.
func cookieOf(name string) *http.Cookie {
	return &http.Cookie{
		Name: name, Value: "1", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	}
}

// responses answers with each shape of a response.
var responses = serving(
	orbel.Post("/notes", answering(orbel.Created[Note]{Body: Note{ID: "a b/c"}})),
	orbel.Post("/ratios", answering(orbel.Created[Note]{Body: Note{Ratio: math.Inf(1)}})),
	orbel.Post("/jobs", answering(orbel.Response[orbel.JSON]{Status: http.StatusAccepted,
		Body: orbel.JSON{"queued": true}})),
	orbel.Post("/logout", answering(orbel.Response[orbel.None]{}.WithCookie(cookieOf("seen")))),
	orbel.Get("/me", answering[*Note](nil)),
	orbel.Get("/nothing", answering[any](nil)),
)

func TestCreatedAnswers201WithItsLocation(t *testing.T) {
	client := orbeltest.New(t, responses)

	want(t, client.Post("/v1/notes", nil), status(http.StatusCreated), header("Location", "/v1/notes/a%20b%2Fc"),
		body("data.id", "a b/c"))
	// The version chosen by Accept-Version is in the Location too.
	want(t, client.Post("/notes/", nil, "Accept-Version", "1"), status(http.StatusCreated),
		header("Location", "/v1/notes/a%20b%2Fc"))
}

func TestAResponseChoosesItsStatusAndHeaders(t *testing.T) {
	client := orbeltest.New(t, responses)

	want(t, client.Post("/v1/jobs", nil), status(http.StatusAccepted), body("data.queued", true), header("Location", ""))
	want(t, client.Post("/v1/logout", nil), status(http.StatusNoContent), emptyBody,
		header("Set-Cookie", "seen=1; Path=/; HttpOnly; Secure; SameSite=Lax"), header("Cache-Control", "no-store"))
}

func TestANilValueIsNull(t *testing.T) {
	client := orbeltest.New(t, responses)

	for _, path := range []string{"/v1/me", "/v1/nothing"} {
		if res := client.Get(path); res.Status != http.StatusOK || string(res.Body) != `{"data":null}` {
			t.Errorf("GET %s = %d %s, want data null", path, res.Status, res.Body)
		}
	}
}

func TestACreatedThatJSONCannotEncodeSetsNoneOfItsHeaders(t *testing.T) {
	want(t, orbeltest.New(t, responses).Post("/v1/ratios", nil), status(http.StatusInternalServerError),
		header("Location", ""),
		header("Content-Type", "application/problem+json"))
}

func TestAnOutputThatCannotBeAnsweredStopsTheStart(t *testing.T) {
	for reason, route := range map[string]orbel.Endpoint{
		`map[string]interface {} has no field json:"id"`: orbel.Post("/a", answering(orbel.Created[orbel.JSON]{})),
		`orbel_test.Label has no field json:"id"`:        orbel.Post("/a", answering(orbel.Created[Label]{})),
		"holds a chan int, which JSON cannot encode": orbel.Get("/a", answering(struct {
			Events chan int `json:"events"`
		}{})),
	} {
		t.Run(reason, func(t *testing.T) { holdsAll(t, refusal(t, serving(route)), reason) })
	}
}

func TestACreatedMayBeAnywhere(t *testing.T) {
	client := orbeltest.New(t, serving(
		orbel.Post("/orders/{id:int}/invoice", func(*orbel.Request, idParams) (orbel.Created[Note], error) {
			return orbel.Created[Note]{Body: Note{ID: "9"}, Location: "/v1/invoices/9"}, nil
		}),
	))

	want(t, client.Post("/v1/orders/7/invoice", nil), status(http.StatusCreated), header("Location", "/v1/invoices/9"))
}

// idParams are the id of a path.
type idParams struct {
	ID int `path:"id"`
}

func TestAcceptedTellsWhereToFollowTheWork(t *testing.T) {
	export := Note{ID: "9"}
	routes := orbel.Routes{
		orbel.Post("/exports", answering(orbel.Accepted[Note]{
			Body: export, Location: "/v1/exports/9", RetryAfter: 1500 * time.Millisecond,
		})),
		orbel.Post("/mails", answering(orbel.Accepted[orbel.None]{})),
		orbel.Post("/signed", answering(orbel.Accepted[orbel.Response[Note]]{
			Body: orbel.Response[Note]{Body: export}.WithCookie(cookieOf("seen")),
		})),
	}
	client := orbeltest.New(t, serving(routes...))

	want(t, client.Post("/v1/exports", nil), status(http.StatusAccepted), body("data.id", "9"),
		header("Location", "/v1/exports/9"), header("Retry-After", "2"), header("ETag", ""))
	want(t, client.Post("/v1/mails", nil), status(http.StatusAccepted), emptyBody, values("Location"),
		values("Retry-After"))
	want(t, client.Post("/v1/signed", nil), status(http.StatusAccepted), header("Cache-Control", "no-store"))
	holdsAll(t, documented(t, routes...), `"202":{"content"`, `"202":{"description":"Accepted"`, `"Retry-After":{`)
}

func TestAHeadTellsTheLengthOfTheBody(t *testing.T) {
	client, _ := withAda(t)

	for _, path := range []string{"/v1/users/1", "/health", "/v1/nothing"} {
		want(t, client.Send(bare(t, http.MethodHead, path)), emptyBody,
			header("Content-Length", strconv.Itoa(len(client.Get(path).Body))))
	}
}
