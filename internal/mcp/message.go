package mcp

import (
	"encoding/json"
	"errors"
	"regexp"

	"github.com/orbelhq/go-framework/v3/internal/validation"
)

// message is a JSON-RPC 2.0 request of a client: {"jsonrpc": "2.0", "id": 1, "method": "..."}. Without an id, it is a
// notification, which gets no answer.
type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  any             `json:"params"`
}

// parse reads a message, or gives the error that answers it.
func parse(content []byte) (message, error) {
	if !validation.IsJSONText(content) {
		return message{}, refusal(parseError, "Parse error")
	}

	var request message

	if err := json.Unmarshal(content, &request); err != nil {
		return message{}, decodeError(err)
	}

	if !request.isValid() {
		return message{}, refusal(invalidRequest, "Invalid request")
	}

	return request, nil
}

// isID tells whether the id of a message is one of the protocol, a string or an integer, or is missing.
func isID(id json.RawMessage) bool {
	return len(id) == 0 || id[0] == '"' || integerPattern.Match(id)
}

// integerPattern is an integer as JSON writes it.
var integerPattern = regexp.MustCompile(`^-?[0-9]+$`)

// isValid tells whether the fields of the message are those of JSON-RPC.
func (m message) isValid() bool {
	return m.JSONRPC == "2.0" && m.Method != "" && isID(m.ID)
}

// decodeError is the parse error of text that is not JSON, the invalid request of JSON that is not a message.
func decodeError(err error) error {
	if _, malformed := errors.AsType[*json.SyntaxError](err); malformed {
		return refusal(parseError, "Parse error")
	}

	return refusal(invalidRequest, "Invalid request")
}

// param is a parameter of the request, nil when the client left it out.
func (m message) param(name string) any {
	return object(m.Params)[name]
}

// meta is a field that the protocol defines in the _meta of the parameters, nil when the client left it out.
func (m message) meta(name string) any {
	return object(m.param("_meta"))[metaPrefix+name]
}

// metaPrefix starts the names that the protocol defines in _meta.
const metaPrefix = "io.modelcontextprotocol/"

// object is a JSON object, nil for any other value.
func object(value any) map[string]any {
	fields, _ := value.(map[string]any)

	return fields
}

// text is a JSON string, empty for any other value.
func text(value any) string {
	content, _ := value.(string)

	return content
}
