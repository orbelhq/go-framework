package orbel_test

import (
	"slices"
	"testing"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/orbeltest"
)

// messageHeaders are the headers of the /mcp request that describe its own message.
var messageHeaders = []string{
	"If-Match", "If-None-Match", "If-Modified-Since", "If-Unmodified-Since", "If-Range", "Range", "Accept",
	"Content-Encoding",
}

// echo answers the headers that the route gets.
func echo(r *orbel.Request, _ orbel.None) (orbel.JSON, error) {
	got := slices.DeleteFunc(slices.Clone(messageHeaders), func(name string) bool { return r.Header.Get(name) == "" })

	return orbel.JSON{
		"tenant": r.Header.Get("X-Tenant"), "message": got, "length": r.Header.Get("Content-Length"),
	}, nil
}

func TestAToolGetsTheHeadersOfTheMCPRequestButThoseOfItsMessage(t *testing.T) {
	client := orbeltest.New(t, serving(orbel.Get("/echo", echo).MCP()))
	sent := []string{"X-Tenant", "acme", "Content-Length", "500"}

	for _, name := range messageHeaders {
		sent = append(sent, name, `"stale"`)
	}

	call := rpc("tools/call", orbel.JSON{"name": "get_v1_echo"})

	want(t, client.Post("/mcp", call, sent...), body("result.structuredContent.data", orbel.JSON{
		"tenant": "acme", "message": []string{}, "length": "",
	}))
	want(t, client.Post("/mcp", call, "If-None-Match", "*"), body("result.isError", false),
		body("result.structuredContent.data.tenant", ""))
}
