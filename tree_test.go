package orbel_test

import (
	"net/http"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

// named answers with the name of the route and the value of its parameter, if any.
func named(name string) func(r *orbel.Request, _ orbel.None) (any, error) {
	return func(r *orbel.Request, _ orbel.None) (any, error) {
		return orbel.JSON{"route": name, "value": r.PathValue("value")}, nil
	}
}

// tags declares a text parameter before the fixed segments it shares a path with.
func tags(cfg orbel.Config) (*orbel.App, error) {
	app, err := orbel.New(cfg)

	if err != nil {
		return nil, err
	}

	app.Version(1, func(r *orbel.Router, _ *orbel.App) {
		orbel.Get(r, "/tags/{value}", named("slug")).MCP()
		orbel.Get(r, "/tags/me", named("me"))
		orbel.Get(r, "/tags/{value}/posts", named("posts"))
		orbel.Get(r, "/tags/me/followers", named("followers"))
		orbel.Get(r, "/items/{value}", named("text"))
		orbel.Get(r, "/items/{item_id}", named("integer")).MCP()
	})

	return app, nil
}

func TestAFixedSegmentWinsOverAParameterWhateverTheOrder(t *testing.T) {
	want(t, orbeltest.New(t, tags).Get("/v1/tags/me"), http.StatusOK, body("data.route", "me"))
}

func TestARouteIsFoundBackThroughAParameterAfterADeadEnd(t *testing.T) {
	want(t, orbeltest.New(t, tags).Get("/v1/tags/me/posts"), http.StatusOK, body("data.route", "posts"),
		body("data.value", "me"))
}

func TestAnIntegerParameterWinsOverATextOne(t *testing.T) {
	api := orbeltest.New(t, tags)

	want(t, api.Get("/v1/items/12"), http.StatusOK, body("data.route", "integer"))
	want(t, api.Get("/v1/items/twelve"), http.StatusOK, body("data.route", "text"))
}

func TestAnEmptySegmentMatchesNoParameter(t *testing.T) {
	want(t, orbeltest.New(t, tags).Get("/v1/tags//posts"), http.StatusNotFound)
}

func TestAPathWhereNoRouteEndsAnswers404(t *testing.T) {
	want(t, orbeltest.New(t, tags).Get("/v1/tags/"), http.StatusNotFound)
	want(t, orbeltest.New(t, tags).Get("/v1"), http.StatusNotFound, body("detail", `No route matches "/v1".`))
}

func TestAnUnversionedPathTakesTheVersionOfAcceptVersionOnlyWhenItIsANumber(t *testing.T) {
	api := orbeltest.New(t, tags)

	want(t, api.Get("/tags/me", "Accept-Version", "v1"), http.StatusOK)
	want(t, api.Get("/tags/me", "Accept-Version", "+1"), http.StatusNotFound)
}

func TestAToolWithoutItsPathArgumentIsRefused(t *testing.T) {
	want(t, callTool(orbeltest.New(t, tags), "get_v1_tags_value", orbel.JSON{}), http.StatusOK,
		body("error.code", -32602), body("error.message", "Invalid arguments"))
}

func TestAToolWhosePathArgumentLeadsToAnotherRouteIsRefused(t *testing.T) {
	api := orbeltest.New(t, tags)

	want(t, callTool(api, "get_v1_items_item_id", orbel.JSON{"item_id": "twelve"}), http.StatusOK,
		body("error.message", "Invalid arguments"))
	want(t, callTool(api, "get_v1_tags_value", orbel.JSON{"value": "a/posts"}), http.StatusOK,
		body("error.message", "Invalid arguments"))
}

func TestAToolPassesItsPathArgumentAsTheRouteReadsIt(t *testing.T) {
	want(t, callTool(orbeltest.New(t, tags), "get_v1_tags_value", orbel.JSON{"value": "a b%"}), http.StatusOK,
		body("result.structuredContent.data.value", "a b%"))
}
