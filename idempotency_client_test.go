package orbel_test

import (
	"mime/multipart"
	"net/http"
	"testing"

	orbel "github.com/orbelhq/go-framework/v2"
	"github.com/orbelhq/go-framework/v2/orbeltest"
)

// counted answers how many times its handler ran, for a route that keeps its answers.
func counted[In any](path string) *orbel.Route {
	calls := 0

	return orbel.Post(path, func(*orbel.Request, In) (int, error) {
		calls++

		return calls, nil
	}).Idempotent()
}

// keeping is an API of these routes, with the table of the keys.
func keeping(t *testing.T, routes ...orbel.Endpoint) *orbeltest.Client {
	t.Helper()

	client := orbeltest.New(t, func(app *orbel.App) { app.Routes(routes) })
	execute(t, client, createKeys)

	return client
}

// naming is a middleware that signs clients in by a header of its own.
func naming(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(orbel.WithActor(r.Context(), r.Header.Get("X-Client"))))
	})
}

func TestAKeyBelongsToTheClientThatSentIt(t *testing.T) {
	client := keeping(t, counted[orbel.None]("/named").Use(naming), counted[orbel.None]("/me").RequireSession())

	for path, clients := range map[string][2][2]string{
		"/named": {{"X-Client", "ada"}, {"X-Client", "alan"}},
		"/me":    {{"Authorization", bearer(t, client, "7")}, {"Authorization", bearer(t, client, "8")}},
	} {
		for i, expected := range []int{1, 1, 2} {
			who := clients[i/2]
			want(t, client.Post(path, nil, append(firstKey, who[0], who[1])...), body("data", expected))
		}
	}

	want(t, client.Post("/me", nil, firstKey...), status(http.StatusUnauthorized))
}

// bearer is the Authorization of a new session of the account.
func bearer(t *testing.T, client *orbeltest.Client, account string) string {
	t.Helper()

	session, err := client.App().Sessions().Start(t.Context(), account, nil)
	if err != nil {
		t.Fatal(err)
	}

	return "Bearer " + session.Token()
}

type photoParams struct {
	Title string                `json:"title"`
	Image *multipart.FileHeader `json:"image"`
}

// photo sends a form with a title and a file.
func photo(client *orbeltest.Client, title, content string) *orbeltest.Response {
	image := orbeltest.File("a.txt", []byte(content))

	return client.PostForm("/photos", orbeltest.Form{"title": title, "image": image}, firstKey...)
}

func TestAFormIsTheSameWhateverItsBoundary(t *testing.T) {
	client := keeping(t, counted[photoParams]("/photos"))

	want(t, photo(client, "a", "image"), body("data", 1))
	want(t, photo(client, "a", "image"), body("data", 1))
	want(t, photo(client, "b", "image"), status(http.StatusUnprocessableEntity))
	want(t, photo(client, "a", "other"), status(http.StatusUnprocessableEntity))
}

func TestAFormWhoseFileIsGoneIsAnError(t *testing.T) {
	lost := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.MultipartForm = &multipart.Form{File: map[string][]*multipart.FileHeader{"gone": {{}}}}
			next.ServeHTTP(w, r)
		})
	}
	client := keeping(t, counted[photoParams]("/photos").Use(lost))

	want(t, photo(client, "a", "image"), status(http.StatusInternalServerError))
}
