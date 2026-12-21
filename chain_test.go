package orbel_test

import (
	"net/http"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

// counted is a middleware that counts how many times it is built.
func counted(builds *int) orbel.Middleware {
	return func(next http.Handler) http.Handler {
		*builds++

		return next
	}
}

func TestAMiddlewareOfTheAppIsBuiltOnceWhateverTheCallsOfUse(t *testing.T) {
	builds := 0
	client := orbeltest.New(t, withMiddlewares(counted(&builds)))
	client.App().Use(counted(new(int)))

	client.Get("/v1/users")
	client.Get("/v1/users")

	if builds != 1 {
		t.Errorf("the first middleware was built %d times, want 1", builds)
	}
}

func TestUseAfterTheFirstRequestPanics(t *testing.T) {
	client := orbeltest.New(t, api)
	client.Get("/v1/users")

	defer func() {
		if recover() == nil {
			t.Error("app.Use after the first request did not panic")
		}
	}()

	client.App().Use(counted(new(int)))
}
