package orbel_test

import (
	"slices"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

// messageHeaders are the headers of the /mcp request that describe its own message.
var messageHeaders = []string{
	"If-Match", "If-None-Match", "If-Modified-Since", "If-Unmodified-Since", "If-Range", "Range", "Accept",
	"Content-Encoding",
}

// echoing has tools that answer the headers they get, and that check If-Match.
var echoing = versioned(func(r *orbel.Router, _ *orbel.App) {
	orbel.Get(r, "/echo", func(r *orbel.Request, _ orbel.None) (orbel.JSON, error) {
		got := slices.DeleteFunc(slices.Clone(messageHeaders), func(name string) bool { return r.Header.Get(name) == "" })

		return orbel.JSON{"tenant": r.Header.Get("X-Tenant"), "message": got, "length": r.Header.Get("Content-Length")},
			nil
	}).MCP()
	orbel.Put(r, "/notes/{id}", func(r *orbel.Request, _ orbel.None) (orbel.JSON, error) {
		return orbel.JSON{"id": r.ID()}, r.CheckPrecondition(orbel.JSON{"id": r.ID()})
	}).MCP()
})

func TestAToolGetsTheHeadersOfTheMCPRequestButThoseOfItsMessage(t *testing.T) {
	client := orbeltest.New(t, echoing)
	sent := []string{"X-Tenant", "acme", "Content-Length", "500"}

	for _, name := range messageHeaders {
		sent = append(sent, name, `"stale"`)
	}

	call := rpc("tools/call", orbel.JSON{"name": "get_v1_echo"})

	want(t, client.Post("/mcp", call, sent...), 0, body("result.structuredContent.data", orbel.JSON{
		"tenant": "acme", "message": []string{}, "length": "",
	}))
	want(t, client.Post("/mcp", call, "If-None-Match", "*"), 0, body("result.isError", false),
		body("result.structuredContent.data.tenant", ""))
	want(t, client.Post("/mcp", rpc("tools/call", orbel.JSON{"name": "put_v1_notes_id", "arguments": orbel.JSON{
		"id": 1,
	}}), "If-Match", `"stale"`), 0, body("result.isError", false), body("result.structuredContent.data.id", 1))
}
