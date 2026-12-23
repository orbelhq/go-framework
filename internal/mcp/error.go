package mcp

import "net/http"

// The error codes of JSON-RPC 2.0, §5.1.
const (
	parseError     = -32700
	invalidRequest = -32600
	methodNotFound = -32601
	invalidParams  = -32602
)

// The error codes of the Model Context Protocol.
const (
	headerMismatch     = -32020
	unsupportedVersion = -32022
)

// Error is an error of the protocol, with its JSON-RPC code. An error of a tool is a result instead, which the agent
// reads.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	// Details are more for the client to act on.
	Details any `json:"data,omitzero"`
	status  int
}

func (e *Error) Error() string {
	return "mcp: " + e.Message
}

// ErrUnknownTool is the error of Tools.Call for a tool it does not have, ErrInvalidArguments for arguments that the
// tool refuses before it runs.
var (
	ErrUnknownTool      = &Error{Code: invalidParams, Message: "Unknown tool", status: http.StatusOK}
	ErrInvalidArguments = &Error{Code: invalidParams, Message: "Invalid arguments", status: http.StatusOK}
)

// refusal is an error that answers 400.
func refusal(code int, text string) *Error {
	return &Error{Code: code, Message: text, status: http.StatusBadRequest}
}
