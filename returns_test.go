package orbel_test

import (
	"math"
	"strings"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/nullable"
	"github.com/orbelhq/go-framework/store"
)

func TestReturnsDocumentsTheResponse(t *testing.T) {
	holdsAll(
		t,
		documented(t, returnsRoutes),
		`"200":{"content":{"application/json":{"schema":{"properties":{"data":{"examples":[{"email":"ada@example.com",`+
			`"id":1,"name":"Ada"}],"properties":{"email":{"type":"string"},"id":{"type":"integer"},`+
			`"name":{"type":"string"}},"required":["id","email","name"],"type":"object"}},"type":"object"}}}`,
		`"data":{"items":{"examples":[{"email":"ada@example.com","id":1,"name":"Ada"}]`,
		`"meta":{"properties":{"last_page":{"type":"integer"},"page":{"type":"integer"},"per_page":{"type":"integer"},`+
			`"total":{"type":"integer"}},"required":["page","per_page","total","last_page"],"type":"object"}`,
		`"best":{"type":"boolean"},"note":{"type":"null"},"score":{"type":"number"},`+
			`"tags":{"items":{"type":"string"},"type":"array"}`,
		`"/v1/broken":{"get":{"responses":{"200":{"description":"Success, in the data envelope"}`,
	)
}

// returnsRoutes declare the responses of a user, of a page of users, of a JSON object and of a function.
func returnsRoutes(r *orbel.Router, _ *orbel.App) {
	ada := newResponse(User{ID: 1, Email: "ada@example.com", Name: "Ada"})
	orbel.Get(r, "/users/{id}", ok).Returns(ada)
	orbel.Get(r, "/users", listUsers).Returns([]UserResponse{ada})
	orbel.Post(r, "/scores", ok).Returns(orbel.JSON{"score": 9.5, "tags": []string{}, "best": true, "note": nil})
	orbel.Get(r, "/broken", ok).Returns(func() {})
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
	document := documented(t, func(r *orbel.Router, _ *orbel.App) {
		// An example with zero values: a nil pointer, an empty slice, a whole price.
		orbel.Get(r, "/events/{id}", ok).Returns(Event{Title: "Jazz", Price: 10, internal: 1})
	})

	holdsAll(t, document,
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
	)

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
	bare := `":{"get":{"responses":{"200":{"description":"Success, in the data envelope"},`

	// The ratio keeps its schema without example; the others have no schema.
	holdsAll(
		t,
		documented(t, unencodableRoutes),
		`"data":{"properties":{"ratio":{"type":"number"}},"type":"object"}`,
		`"/v1/callback`+bare,
		`"/v1/stream`+bare,
		`"/v1/feed`+bare,
	)
}

// unencodableRoutes declare responses whose examples JSON cannot encode.
func unencodableRoutes(r *orbel.Router, _ *orbel.App) {
	orbel.Get(r, "/ratio", ok).Returns(orbel.JSON{"ratio": math.Inf(1)})
	orbel.Get(r, "/callback", ok).Returns(orbel.JSON{"callback": func() {}})
	orbel.Get(r, "/stream", ok).Returns(Stream{})
	orbel.Get(r, "/feed", ok).Returns(Feed{})
}

// listUsers answers a page of users, for the schema of a page.
func listUsers(*orbel.Request, orbel.None) (store.Page[UserResponse], error) {
	return store.Page[UserResponse]{}, nil
}
