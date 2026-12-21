package orbel_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

func typed(cfg orbel.Config) (*orbel.App, error) {
	app, err := orbel.New(cfg)
	if err != nil {
		return nil, err
	}

	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		orbel.Get(r, "/me", func(*orbel.Request, orbel.None) (*UserResponse, error) { return nil, nil })
		orbel.Get(r, "/profile", func(*orbel.Request, orbel.None) (UserResponse, error) {
			return UserResponse{ID: 1, Name: "Ada"}, nil
		})
		orbel.Get(r, "/tags", ok).Returns([]any{"jazz"})
	})

	return app, nil
}

func TestANilPointerAnswers204(t *testing.T) {
	want(t, orbeltest.New(t, typed).Get("/v1/me"), http.StatusNoContent)
	want(t, orbeltest.New(t, typed).Get("/v1/profile"), http.StatusOK, body("data.name", "Ada"))
}

func TestTheSchemaOfAResponseComesFromTheOutputOfItsHandler(t *testing.T) {
	encoded, _ := json.Marshal(built(t, typed).OpenAPI())
	document := string(encoded)

	for _, want := range []string{
		`"/v1/profile":{"get":{"responses":{"200":{"content":{"application/json":{"schema":{"properties":{"data":` +
			`{"properties":{"email":{"type":"string"},"id":{"type":"integer"},"name":{"type":"string"}}`,
		`"items":{"examples":["jazz"],"type":"string"}`,
	} {
		if !strings.Contains(document, want) {
			t.Errorf("the document has no %s\n%s", want, document)
		}
	}
}

func TestAnInputThatIsNotAStructPanicsWhenDeclared(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("an int input did not panic")
		}
	}()

	app := built(t, orbel.New)
	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		orbel.Post(r, "/count", func(*orbel.Request, int) (any, error) { return nil, nil })
	})
}
