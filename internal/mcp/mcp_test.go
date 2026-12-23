package mcp_test

import (
	"encoding/json"
	"testing"

	"github.com/orbelhq/go-framework/v3/internal/mcp"
)

func TestARequestWithoutHTTPSaysItsVersionInItsBody(t *testing.T) {
	message := `{"jsonrpc":"2.0","id":1,"method":"ping","params":{"_meta":{` +
		`"io.modelcontextprotocol/protocolVersion":"1999-01-01"}}}`
	response := mcp.Server{}.Respond(t.Context(), []byte(message), nil)

	want := `{"code":-32022,"message":"Unsupported protocol version","data":{"requested":"1999-01-01",` +
		`"supported":["2026-07-28","2025-11-25","2025-06-18","2025-03-26","2024-11-05"]}}`
	if got, err := json.Marshal(response.Error); err != nil || string(got) != want {
		t.Errorf("error = %s, %v, want %s", got, err, want)
	}
}

func TestAnErrorOfTheProtocolTellsWhatItIs(t *testing.T) {
	if got := mcp.ErrUnknownTool.Error(); got != "mcp: Unknown tool" {
		t.Errorf("Error() = %s", got)
	}
}
