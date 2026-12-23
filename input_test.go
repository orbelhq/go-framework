package orbel_test

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework/v2"
	"github.com/orbelhq/go-framework/v2/orbeltest"
)

// itsInput answers the input that the route read.
func itsInput[In any](_ *orbel.Request, in In) (In, error) { return in, nil }

// Label is an input whose only field is not required.
type Label struct {
	Name string `json:"name,omitempty"`
}

// Tag is the input of PUT /v1/posts/{post_id:int}/tags/{slug}: from the path, the query string and the body.
type Tag struct {
	PostID int    `path:"post_id"`
	Slug   string `path:"slug"`
	IsDry  bool   `query:"dry"`
	Name   string `json:"name" validate:"required"`
	Rank   int8   `json:"rank" validate:"max=5000"`
}

func TestAnInputComesFromThePathTheQueryAndTheBody(t *testing.T) {
	client := orbeltest.New(t, serving(orbel.Put("/posts/{post_id:int}/tags/{slug}", itsInput[Tag])))

	want(t, client.Put("/v1/posts/3/tags/go?dry=true", orbel.JSON{"name": "Go", "rank": 2}), status(http.StatusOK),
		body("data", orbel.JSON{"PostID": 3, "Slug": "go", "IsDry": true, "name": "Go", "rank": 2}))
	want(t, client.Put("/v1/posts/x/tags/go", orbel.JSON{"name": "Go"}), status(http.StatusNotFound))
	want(t, client.Put("/v1/posts/3/tags/go?dry=perhaps", orbel.JSON{}), status(http.StatusUnprocessableEntity),
		body("errors", orbel.JSON{
			"dry": []string{"The dry field must be a boolean."}, "name": []string{"The name field is required."},
		}))
	want(t, client.Put("/v1/posts/3/tags/go", orbel.JSON{"name": "Go", "rank": 300}),
		status(http.StatusUnprocessableEntity),
		body("errors.rank", []string{"The rank field holds a value of the wrong type."}))
}

// Order is an input that holds a list of structs.
type Order struct {
	Lines []struct {
		Quantity int `json:"quantity" validate:"required,min=1"`
	} `json:"lines" validate:"required"`
	PaidAt *time.Time `json:"paid_at"`
}

func TestAnInputHoldsStructsCheckedWithTheirPath(t *testing.T) {
	client := orbeltest.New(t, serving(orbel.Post("/orders", itsInput[Order])))
	lines := []orbel.JSON{{"quantity": 2}, {"quantity": 0}}

	want(t, client.Post("/v1/orders", orbel.JSON{"lines": lines}), status(http.StatusUnprocessableEntity),
		body("detail", "The request is invalid."), hasError("lines.1.quantity"))
	want(t, client.Post("/v1/orders", orbel.JSON{"lines": lines[:1], "paid_at": "2026-12-23T10:00:00Z"}),
		status(http.StatusOK),
		body("data", orbel.JSON{"lines": lines[:1], "paid_at": "2026-12-23T10:00:00Z"}))
}

// wrongInputs are handlers whose input New refuses, with a part of the reason.
var wrongInputs = map[string]orbel.Endpoint{
	"is a struct or orbel.None, not int": orbel.Post("/a", itsInput[int]),
	"Name does not say where":            orbel.Post("/a", itsInput[struct{ Name string }]),
	`a GET takes no body: tag "name"`:    orbel.Get("/a", itsInput[Label]),
	"the path has no {id} of the type":   orbel.Get("/a/{id}", itsInput[ShowParams]),
	`a query string cannot hold "at"`: orbel.Get("/a", itsInput[struct {
		At struct{ X int } `query:"at"`
	}]),
	"holds a file: give the file a field": orbel.Post("/a", itsInput[struct {
		F []*multipart.FileHeader `json:"f"`
	}]),
}

func TestAnInputThatNoRequestCanFillStopsTheStart(t *testing.T) {
	for reason, route := range wrongInputs {
		t.Run(reason, func(t *testing.T) { holdsAll(t, refusal(t, serving(route)), reason) })
	}
}

// Lists is an input of arrays in a query string.
type Lists struct {
	Tags []string `json:"tags"           query:"tags" validate:"max=2"`
	IDs  []int    `json:"ids,omitempty"  query:"ids"`
	Name string   `json:"name,omitempty" query:"name"`
}

// Upload is the form of a file with tags.
type Upload struct {
	File *multipart.FileHeader `json:"file" validate:"required"`
	Tags []string              `json:"tags"`
}

// listing answers the arrays that a query string or a form gave.
var listing = serving(
	orbel.Get("/lists", itsInput[Lists]).MCP(),
	orbel.Post("/uploads", func(_ *orbel.Request, in Upload) (orbel.JSON, error) {
		return orbel.JSON{"tags": in.Tags}, nil
	}),
)

func TestAQueryStringGivesAnArrayAValuePerKey(t *testing.T) {
	client := orbeltest.New(t, listing)

	want(t, client.Get("/v1/lists?tags=a&tags=b,c&ids=1&ids=&ids=2&name=y&name="), status(http.StatusOK),
		body("data.tags", []string{"a", "b,c"}), body("data.ids", []int{1, 2}), body("data.name", "y"))
	want(t, client.Get("/v1/lists?name=%zz;a&&"), status(http.StatusOK), body("data.name", "%zz;a"))
	want(t, client.Get("/v1/lists?tags="), status(http.StatusOK), body("data.tags", []string{}))
	want(t, client.Get("/v1/lists?ids=1&ids=x"), status(http.StatusUnprocessableEntity))
	want(t, client.Get("/v1/lists?tags=a&tags=b&tags=c"), status(http.StatusUnprocessableEntity))
}

// taggedUpload is a multipart form with a file and the field tags twice, which orbeltest.Form cannot repeat.
func taggedUpload() (*bytes.Buffer, string) {
	var content bytes.Buffer

	form := multipart.NewWriter(&content)
	_ = form.WriteField("tags", "a")
	_ = form.WriteField("tags", "b")
	part, _ := form.CreateFormFile("file", "notes.txt")
	_, _ = part.Write([]byte("notes"))
	_ = form.Close()

	return &content, form.FormDataContentType()
}

func TestAFormGivesAnArrayAValuePerField(t *testing.T) {
	content, contentType := taggedUpload()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/uploads", content)

	want(t, orbeltest.New(t, listing).Send(request, "Content-Type", contentType), status(http.StatusOK),
		body("data.tags", []string{"a", "b"}))
}

func TestAToolGivesAnArrayAValuePerElement(t *testing.T) {
	client := orbeltest.New(t, listing)

	for _, call := range []struct {
		sent, read orbel.JSON
	}{
		{orbel.JSON{"tags": []string{"a", "b"}, "ids": []int{1, 2}, "name": nil},
			orbel.JSON{"tags": []string{"a", "b"}, "ids": []int{1, 2}}},
		{orbel.JSON{"tags": []any{nil}}, orbel.JSON{"tags": []string{}}},
		{orbel.JSON{"tags": nil}, orbel.JSON{"tags": nil}},
		{orbel.JSON{"name": []string{"a", "b"}}, orbel.JSON{"tags": nil, "name": `["a","b"]`}},
	} {
		want(t, callTool(client, "get_v1_lists", call.sent), body("result.structuredContent.data", call.read))
	}

	want(t, callTool(client, "get_v1_lists", orbel.JSON{"ids": []any{1, "x"}}), body("result.isError", true),
		body("result.structuredContent.status", 422))
}

func TestAPageTakesTheLargestSizeAndNumber(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Get("/v1/users?per_page=100"), status(http.StatusOK), body("meta.per_page", 100))
	want(t, client.Get("/v1/users?per_page=100&page=1000000000"), status(http.StatusOK), body("data", []any{}))
	want(t, client.Get("/v1/users?page=1000000001"), status(http.StatusBadRequest))
}

func TestAPageThatIsNotAWholeNumberAnswers400(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Get("/v1/users?page=two"), status(http.StatusBadRequest))
	want(t, client.Get("/v1/users?page=99999999999999999999"), status(http.StatusBadRequest))
	want(t, client.Get("/v1/users?page=%2B1"), status(http.StatusBadRequest))
}

// Code is a text that reads only in lower case: its UnmarshalJSON refuses the rest.
type Code string

func (c *Code) UnmarshalJSON(content []byte) error {
	if !bytes.Equal(bytes.ToLower(content), content) {
		return errors.New("a code is written in lower case")
	}

	*c = Code(strings.Trim(string(content), `"`))

	return nil
}

func TestAValueThatItsOwnTypeRefusesIsRefusedOnItsField(t *testing.T) {
	type Coupon struct {
		Code Code `json:"code" validate:"required"`
	}

	client := orbeltest.New(t, serving(orbel.Post("/coupons", itsInput[Coupon])))

	want(t, client.Post("/v1/coupons", orbel.JSON{"code": "winter"}), status(http.StatusOK), body("data.code", "winter"))
	want(t, client.Post("/v1/coupons", orbel.JSON{"code": "WINTER"}), status(http.StatusUnprocessableEntity),
		body("errors.code", []string{"The code field holds a value of the wrong type."}))
}

// numbers is an API that answers the numbers it reads.
var numbers = serving(orbel.Post("/numbers", itsInput[struct {
	Price float64 `json:"price"`
	Tags  []any   `json:"tags"`
	Count int64   `json:"count"`
}]))

func TestANumberIsReadAsItsFieldIs(t *testing.T) {
	client := orbeltest.New(t, numbers)

	for content, answer := range map[string]string{
		`{"count":9007199254740993}`: `"count":9007199254740993`,
		`{"count":36.5}`:             `"errors":{"count":["The count field must be an integer."]}`,
		`{"price":1e999}`:            `"errors":{"price":["The price field must be a number."]}`,
		`null`:                       "must be a JSON object",
	} {
		holdsAll(t, string(client.Send(rawJSON(t, "/v1/numbers", content)).Body), answer)
	}
}

func TestTheBodyMustBeOneJSONObject(t *testing.T) {
	client := orbeltest.New(t, api)

	for _, content := range []string{`{} {}`, `{"name":"Ada"} x`, `[1]`, `null`, `"text"`, `{"name":`} {
		want(t, client.Send(rawJSON(t, "/v1/users", content)), status(http.StatusBadRequest))
	}
}

// failingReader fails as a client that cuts its connection in the middle of the body.
type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("connection reset by peer") }

func TestABodyThatCannotBeReadAnswers400(t *testing.T) {
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/users", failingReader{})

	want(t, orbeltest.New(t, api).Send(request, "Content-Type", "application/json"), status(http.StatusBadRequest),
		body("detail", "The request body could not be read."))
}

func TestOnlyAJSONMediaTypeIsRead(t *testing.T) {
	client := orbeltest.New(t, api)
	ada := CreateParams{Name: "Ada", Email: "ada@example.com"}

	for _, media := range []string{
		"text/json", "application/xjson", "text/plain", "application/merge-patch+json", "application/json-patch+json",
	} {
		want(t, client.Post("/v1/users", ada, "Content-Type", media), status(http.StatusUnsupportedMediaType))
	}

	want(t, client.Post("/v1/users", ada, "Content-Type", "application/vnd.api+json"), status(http.StatusCreated))
	grace := CreateParams{Name: "Grace", Email: "grace@example.com"}
	want(t, client.Post("/v1/users", grace, "Content-Type", "application/json; charset=utf-8"), status(http.StatusCreated))
	want(t, client.Post("/v1/users", ada, "Content-Type", ""), status(http.StatusUnsupportedMediaType))
	want(t, client.Send(bare(t, http.MethodPost, "/v1/users")), status(http.StatusUnprocessableEntity))
}

// sized takes a body, up to 200,000 bytes on one of its routes.
var sized = serving(
	orbel.Post("/labels", itsInput[Label]),
	orbel.Post("/notes", itsInput[Label]).MaxBody(200_000),
	orbel.Post("/pings", ok),
	orbel.Get("/text/{size:int}", func(r *orbel.Request, _ orbel.None) (string, error) {
		size, err := strconv.Atoi(r.PathValue("size"))

		return strings.Repeat("a", size), err
	}),
)

func TestAJSONBodyHas128KiBUnlessItsRouteTakesMore(t *testing.T) {
	client := orbeltest.New(t, sized)
	large := Label{Name: strings.Repeat("a", 128<<10)}

	want(t, client.Post("/v1/labels", large), status(http.StatusRequestEntityTooLarge), body("title", "Content Too Large"),
		body("detail", "The request body is larger than 131072 bytes."))
	want(t, client.Post("/v1/notes", large), status(http.StatusOK))
	want(t, client.Post("/v1/notes", Label{Name: strings.Repeat("a", 200_000)}), status(http.StatusRequestEntityTooLarge),
		body("detail", "The request body is larger than 200000 bytes."))
}

// nested is a value inside that many arrays, next to a text full of brackets and escaped quotes.
func nested(levels int) []any {
	value := []any{`{[\"{[` + strings.Repeat("[", 40)}

	for range levels - 1 {
		value = []any{value}
	}

	return value
}

func TestAJSONBodyNests32Levels(t *testing.T) {
	client := orbeltest.New(t, sized)
	detail := body("detail", "The request body nests more than 32 arrays or objects.")

	want(t, client.Post("/v1/pings", orbel.JSON{"deep": nested(31)}), status(http.StatusOK))
	want(t, client.Post("/v1/pings", orbel.JSON{"deep": nested(32)}), status(http.StatusBadRequest), detail)
}
