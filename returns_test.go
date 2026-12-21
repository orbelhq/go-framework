package orbel_test

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/nullable"
)

func TestReturnsDocumentsTheResponse(t *testing.T) {
	ada := newResponse(User{ID: 1, Email: "ada@example.com", Name: "Ada"})
	app := built(t, orbel.New)
	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		r.Get("/users/{id}", nil).Returns(ada)
		r.Get("/users", nil).Paginated().Returns([]UserResponse{ada})
		r.Post("/scores", nil).Returns(orbel.JSON{"score": 9.5, "tags": []string{}, "best": true, "note": nil})
		r.Get("/broken", nil).Returns(func() {})
	})

	encoded, _ := json.Marshal(app.OpenAPI())
	document := string(encoded)

	for _, want := range []string{
		`"200":{"content":{"application/json":{"schema":{"properties":{"data":{"examples":[{"email":"ada@example.com",` +
			`"id":1,"name":"Ada"}],"properties":{"email":{"type":"string"},"id":{"type":"integer"},` +
			`"name":{"type":"string"}},"required":["id","email","name"],"type":"object"}},"type":"object"}}}`,
		`"data":{"items":{"examples":[{"email":"ada@example.com","id":1,"name":"Ada"}]`,
		`"meta":{"properties":{"last_page":{"type":"integer"},"page":{"type":"integer"},"per_page":{"type":"integer"},` +
			`"total":{"type":"integer"}},"required":["page","per_page","total","last_page"],"type":"object"}`,
		`"best":{"type":"boolean"},"note":{"type":"null"},"score":{"type":"number"},` +
			`"tags":{"items":{"type":"string"},"type":"array"}`,
		`"/v1/broken":{"get":{"responses":{"200":{"description":"Success, in the data envelope"}`,
	} {
		if !strings.Contains(document, want) {
			t.Errorf("the document has no %s\n%s", want, document)
		}
	}
}

// Event is a response whose schema comes from its types, whatever its example holds.
type Event struct {
	Base

	Title    string                 `json:"title"`
	Price    float64                `json:"price"`
	Seat     *int                   `json:"seat"`
	Note     nullable.Value[string] `json:"note,omitzero"`
	Tags     []string               `json:"tags"`
	Counts   map[string]int         `json:"counts,omitempty"`
	At       time.Time              `json:"at"`
	Cover    []byte                 `json:"cover,omitempty"`
	Next     *Event                 `json:"next,omitempty"`
	internal int
}

// Base is embedded in Event: its fields are those of Event.
type Base struct {
	ID int `json:"id"`
}

func TestTheSchemaOfAResponseComesFromItsTypes(t *testing.T) {
	app := built(t, orbel.New)
	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		// An example with zero values: a nil pointer, an empty slice, a whole price.
		r.Get("/events/{id}", nil).Returns(Event{Title: "Jazz", Price: 10, internal: 1})
	})

	encoded, _ := json.Marshal(app.OpenAPI())
	document := string(encoded)

	for _, want := range []string{
		`"at":{"format":"date-time","type":"string"}`,
		`"counts":{"additionalProperties":{"type":"integer"},"type":"object"}`,
		`"cover":{"contentEncoding":"base64","type":"string"}`,
		`"id":{"type":"integer"}`,
		`"next":{}`,
		`"note":{"type":["string","null"]}`,
		`"price":{"type":"number"}`,
		`"seat":{"type":["integer","null"]}`,
		`"tags":{"items":{"type":"string"},"type":"array"}`,
		`"required":["id","title","price","seat","tags","at"]`,
	} {
		if !strings.Contains(document, want) {
			t.Errorf("the document has no %s\n%s", want, document)
		}
	}

	if strings.Contains(document, "internal") {
		t.Errorf("the document shows an unexported field: %s", document)
	}
}

// Stream holds a channel, which JSON cannot encode; Feed embeds it.
type (
	Stream struct {
		Events chan int `json:"events"`
	}
	Feed struct {
		Stream
	}
)

func TestAnExampleJSONCannotEncodeHasNoSchemaOrNoExample(t *testing.T) {
	app := built(t, orbel.New)
	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		r.Get("/ratio", nil).Returns(orbel.JSON{"ratio": math.Inf(1)})
		r.Get("/callback", nil).Returns(orbel.JSON{"callback": func() {}})
		r.Get("/stream", nil).Returns(Stream{})
		r.Get("/feed", nil).Returns(Feed{})
	})

	encoded, _ := json.Marshal(app.OpenAPI())
	document := string(encoded)

	if !strings.Contains(document, `"data":{"properties":{"ratio":{"type":"number"}},"type":"object"}`) {
		t.Errorf("the ratio has no schema without example: %s", document)
	}

	for _, path := range []string{"/v1/callback", "/v1/stream", "/v1/feed"} {
		bare := `"` + path + `":{"get":{"responses":{"200":{"description":"Success, in the data envelope"},`

		if !strings.Contains(document, bare) {
			t.Errorf("%s has a schema: %s", path, document)
		}
	}
}
