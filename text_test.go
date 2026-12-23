package orbel_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/orbeltest"
)

// unclean is the message of a text that is not UTF-8 or holds a NUL character.
const unclean = "must be UTF-8 text without a NUL character."

func TestATextOfTheBodyOrTheQueryWithANulOrNotUTF8IsRejectedWith422(t *testing.T) {
	client := orbeltest.New(t, api)
	refused := body("errors.name", []string{"The name field " + unclean})

	want(t, client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "A\u0000da"}),
		status(http.StatusUnprocessableEntity), refused)
	want(t, client.Get("/v1/users?name=A%00da"), status(http.StatusUnprocessableEntity), refused)
	want(t, client.Get("/v1/users?name=A%FFda"), status(http.StatusUnprocessableEntity), refused)
}

func TestATextOfAFormOrTheNameOfAnUploadWithANulOrNotUTF8IsRejectedWith422(t *testing.T) {
	client := orbeltest.New(t, avatars)
	refused := body("errors.name", []string{"The name field " + unclean})
	image := orbeltest.File("ada.png", png)

	want(t, client.PostForm("/v1/avatars", orbeltest.Form{"name": "A\x00da", "avatar": image}),
		status(http.StatusUnprocessableEntity), refused)
	want(t, client.PostForm("/v1/avatars", orbeltest.Form{"name": "Ad\xffa", "avatar": image}),
		status(http.StatusUnprocessableEntity), refused)
	want(t, avatar(client, orbeltest.File("ad\xffa.png", png)), status(http.StatusUnprocessableEntity),
		body("errors.avatar", []string{"The avatar field must have a name of UTF-8 text without a NUL character."}))
}

func TestAnUploadNamedWithANulIsRejectedWith422(t *testing.T) {
	// Go reads a NUL in a file name only from its RFC 2231 form, filename*=.
	content := "--b\r\nContent-Disposition: form-data; name=\"name\"\r\n\r\nAda\r\n" +
		"--b\r\nContent-Disposition: form-data; name=\"avatar\"; filename*=utf-8''ad%00a.png\r\n\r\n" +
		string(png) + "\r\n--b--\r\n"
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/avatars", strings.NewReader(content))
	request.Header.Set("Content-Type", "multipart/form-data; boundary=b")
	recorder := httptest.NewRecorder()

	built(t, avatars).ServeHTTP(recorder, request)

	if got := recorder.Body.String(); recorder.Code != http.StatusUnprocessableEntity || !strings.Contains(got, "a name") {
		t.Errorf("upload named with a NUL = %d %s, want 422 on its name", recorder.Code, got)
	}
}

func TestAnEmptyTextIsAValueInABodyAndNothingInAQueryString(t *testing.T) {
	type filter struct {
		Email *string `json:"email" query:"email" validate:"email"`
	}

	type change struct {
		Email *string `json:"email" validate:"email"`
	}

	client := orbeltest.New(t, serving(orbel.Get("/a", itsInput[filter]), orbel.Patch("/a", itsInput[change])))

	want(t, client.Get("/v1/a?email="), status(http.StatusOK), body("data", orbel.JSON{"email": nil}))
	want(t, client.Patch("/v1/a", orbel.JSON{"email": ""}), status(http.StatusUnprocessableEntity),
		body("errors.email", []string{"The email field must be a valid email address."}))
	want(t, client.Patch("/v1/a", orbel.JSON{"email": nil}), status(http.StatusUnprocessableEntity),
		body("errors.email", []string{"The email field must not be null."}))
}

func TestABodyHoldsWholeCharacters(t *testing.T) {
	client := orbeltest.New(t, api)

	for _, name := range []string{"\xff", `\ud800`, `\udc00\ud800`, `\\\ud800`} {
		want(t, client.Send(rawJSON(t, "/v1/users", `{"name":"`+name+`"}`)), status(http.StatusBadRequest),
			body("detail", "The request body is not valid JSON."))
	}
}

func TestAPairOfHalvesIsACharacter(t *testing.T) {
	sent := rawJSON(t, "/v1/users", `{"email":"ada@example.com","name":"\ud83d\ude00 \\ud800"}`)

	want(t, orbeltest.New(t, api).Send(sent), status(http.StatusCreated), body("data.name", "\U0001f600 \\ud800"))
}
