package orbel_test

import (
	"math"
	"net/http"
	"testing"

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
