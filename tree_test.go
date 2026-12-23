package orbel_test

import (
	"net/http"
	"testing"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/orbeltest"
)

// named answers with the name of the route and the value of its parameter, if any.
func named(name string) orbel.HandlerFunc[orbel.None, orbel.JSON] {
	return func(r *orbel.Request, _ orbel.None) (orbel.JSON, error) {
		return orbel.JSON{"route": name, "value": r.PathValue("value")}, nil
	}
}

// tags declares a text parameter before the literals it shares a place with.
var tags = serving(
	orbel.Get("/tags/{value}", named("slug")).MCP(),
	orbel.Get("/tags/me", named("me")),
	orbel.Get("/tags/{value}/posts", named("posts")),
	orbel.Get("/tags/me/followers", named("followers")),
	orbel.Get("/items/{item_id:int}", named("integer")).MCP(),
	orbel.Get("/keys/{value:uuid}", named("uuid")),
)

func TestALiteralWinsOverAParameterWhateverTheOrder(t *testing.T) {
	want(t, orbeltest.New(t, tags).Get("/v1/tags/me"), status(http.StatusOK), body("data.route", "me"))
}

func TestARouteIsFoundBackThroughAParameterAfterADeadEnd(t *testing.T) {
	want(t, orbeltest.New(t, tags).Get("/v1/tags/me/posts"), status(http.StatusOK), body("data.route", "posts"),
		body("data.value", "me"))
}

func TestAParameterTakesItsTypeOnly(t *testing.T) {
	client := orbeltest.New(t, tags)

	want(t, client.Get("/v1/items/12"), status(http.StatusOK), body("data.route", "integer"))
	want(t, client.Get("/v1/items/twelve"), status(http.StatusNotFound))
	want(t, client.Get("/v1/keys/7b2c9d1e-0f3a-4c5b-8d6e-9f0a1b2c3d4e"), status(http.StatusOK), body("data.route", "uuid"))
	want(t, client.Get("/v1/keys/7"), status(http.StatusNotFound))
}

func TestASegmentThatIsNoNameMatchesNoParameter(t *testing.T) {
	client := orbeltest.New(t, tags)

	for _, segment := range []string{"", "..", "%2E%2E", "a%2Fb", "..%5C..", "a%00b", "a%FFb", "a%0Ab"} {
		want(t, client.Get("/v1/tags/"+segment+"/posts"), status(http.StatusNotFound))
	}
}

func TestAPathWhereNoRouteEndsAnswers404(t *testing.T) {
	client := orbeltest.New(t, tags)

	want(t, client.Get("/v1/tags/"), status(http.StatusNotFound))
	want(t, client.Get("/v1"), status(http.StatusNotFound), body("detail", `No route matches "/v1".`))
	want(t, client.Get("/"), status(http.StatusNotFound))
}

func TestTheVersionOfAcceptVersionIsANumber(t *testing.T) {
	client := orbeltest.New(t, tags)

	want(t, client.Get("/tags/me", "Accept-Version", "v1"), status(http.StatusOK))
	want(t, client.Get("/tags/me", "Accept-Version", "+1"), status(http.StatusNotFound))
	want(t, client.Get("/tags/me", "Accept-Version", "latest"), status(http.StatusNotFound))
	want(t, client.Get("/v1/tags/me", "Accept-Version", "2"), status(http.StatusOK))
}

// refusedPath is the answer to a tool call whose path argument is wrong: a result, which the agent reads.
var refusedPath = []check{
	status(http.StatusOK), body("result.isError", true),
	body("result.content.0.text", "Send a valid value for each parameter of the path."),
}

func TestAToolWithoutItsPathArgumentIsRefused(t *testing.T) {
	want(t, callTool(orbeltest.New(t, tags), "get_v1_tags_value", orbel.JSON{}), refusedPath...)
}

func TestAToolWhosePathArgumentLeadsToAnotherRouteIsRefused(t *testing.T) {
	client := orbeltest.New(t, tags)

	want(t, callTool(client, "get_v1_items_item_id", orbel.JSON{"item_id": "twelve"}), refusedPath...)
	want(t, callTool(client, "get_v1_tags_value", orbel.JSON{"value": "a/posts"}), refusedPath...)
	want(t, callTool(client, "get_v1_tags_value", orbel.JSON{"value": "a\u0000b"}), refusedPath...)
}

func TestAToolPassesItsPathArgumentAsTheRouteReadsIt(t *testing.T) {
	want(t, callTool(orbeltest.New(t, tags), "get_v1_tags_value", orbel.JSON{"value": "a b%"}), status(http.StatusOK),
		body("result.structuredContent.data.value", "a b%"))
}
