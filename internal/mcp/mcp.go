// Package mcp answers the JSON-RPC messages of the Model Context Protocol with a list of tools: the tools/list and
// tools/call of an AI agent, for orbel mcp and the /mcp endpoint of an API.
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
)

var protocolVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

// ErrUnknownTool is the error of Tools.Call for a tool it does not have, ErrInvalidArguments for arguments that the
// tool refuses before it runs. Both answer -32602.
var (
	ErrUnknownTool      = errors.New("mcp: unknown tool")
	ErrInvalidArguments = errors.New("mcp: invalid arguments")
)

// Tool describes a tool to the agent.
type Tool struct {
	Name        string         `json:"name"`
	Title       string         `json:"title,omitempty"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations,omitempty"`
}

// Content is one block of the content of a result: text.
type Content struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// Result is the result of a tool call, with its JSON as structuredContent when it is a JSON object.
type Result struct {
	Content           []Content `json:"content"`
	IsError           bool      `json:"isError"`
	StructuredContent any       `json:"structuredContent,omitzero"`
}

// Tools lists and calls the tools of a server. Call returns ErrUnknownTool for a tool it does not have.
type Tools interface {
	List() []Tool
	Call(ctx context.Context, name string, arguments map[string]any) (Result, error)
}

// Text is the result of a tool that answers text.
func Text(text string, isError bool) Result {
	return Result{Content: []Content{{Type: "text", Text: text}}, IsError: isError}
}

// Server answers the messages of an agent with its tools.
type Server struct {
	Version string
	Tools   Tools
}

type message struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id"`
	Method  string           `json:"method"`
	Params  struct {
		ProtocolVersion string         `json:"protocolVersion"`
		Name            string         `json:"name"`
		Arguments       map[string]any `json:"arguments"`
	} `json:"params"`
}

// Response is the JSON-RPC answer to a message: its result, or its error.
type Response struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id"`
	Result  any              `json:"result,omitzero"`
	Error   *Error           `json:"error,omitzero"`
}

// Error is the error of a JSON-RPC answer.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Respond answers one JSON-RPC message, or returns nil for a notification, which has no answer. Text that is not
// JSON is a parse error (-32700), a message without "jsonrpc": "2.0" and a method an invalid request (-32600).
func (s Server) Respond(ctx context.Context, content []byte) *Response {
	var request message

	err := json.Unmarshal(content, &request)
	if _, malformed := errors.AsType[*json.SyntaxError](err); malformed {
		return errorResponse(nil, -32700, "Parse error")
	}

	if err != nil || request.JSONRPC != "2.0" || request.Method == "" {
		return errorResponse(nil, -32600, "Invalid request")
	}

	if request.ID == nil {
		return nil
	}

	result, err := s.result(ctx, request)

	switch {
	case err == nil:
		return &Response{JSONRPC: "2.0", ID: request.ID, Result: result}
	case errors.Is(err, errMethodNotFound):
		return errorResponse(request.ID, -32601, "Method not found: "+request.Method)
	case errors.Is(err, ErrInvalidArguments):
		return errorResponse(request.ID, -32602, "Invalid arguments")
	default:
		return errorResponse(request.ID, -32602, "Unknown tool")
	}
}

// errMethodNotFound is the error of a method that the server does not answer.
var errMethodNotFound = errors.New("mcp: method not found")

func (s Server) result(ctx context.Context, request message) (any, error) {
	switch request.Method {
	case "initialize":
		return s.initialize(request.Params.ProtocolVersion), nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": s.Tools.List()}, nil
	case "tools/call":
		return s.Tools.Call(ctx, request.Params.Name, request.Params.Arguments)
	}

	return nil, errMethodNotFound
}

func (s Server) initialize(requested string) map[string]any {
	version := protocolVersions[0]

	if slices.Contains(protocolVersions, requested) {
		version = requested
	}

	return map[string]any{
		"protocolVersion": version,
		"capabilities":    map[string]any{"tools": map[string]any{}},
		"serverInfo":      map[string]string{"name": "orbel", "version": s.Version},
	}
}

func errorResponse(id *json.RawMessage, code int, text string) *Response {
	return &Response{JSONRPC: "2.0", ID: id, Error: &Error{Code: code, Message: text}}
}
