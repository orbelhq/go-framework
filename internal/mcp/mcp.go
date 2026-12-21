// Package mcp answers the JSON-RPC messages of the Model Context Protocol with a list of tools: the tools/list and
// tools/call of an AI agent, for orbel mcp and the /mcp endpoint of an API.
package mcp

import (
	"context"
	"encoding/json"
)

var protocolVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

// Tool describes a tool to the agent.
type Tool struct {
	Name        string         `json:"name"`
	Title       string         `json:"title,omitempty"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations,omitempty"`
}

// Result is the result of a tool call: Text(...), with structuredContent when it is JSON.
type Result = map[string]any

// Tools lists and calls the tools of a server. Call returns false for an unknown tool.
type Tools interface {
	List() []Tool
	Call(ctx context.Context, name string, arguments map[string]any) (Result, bool)
}

// Text is the result of a tool that answers text.
func Text(text string, isError bool) Result {
	return Result{"content": []map[string]string{{"type": "text", "text": text}}, "isError": isError}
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

// Respond answers one JSON-RPC message, or returns nil for a notification, which has no answer. Text that is not
// JSON is a parse error (-32700), a message without "jsonrpc": "2.0" and a method an invalid request (-32600).
func (s Server) Respond(ctx context.Context, content []byte) map[string]any {
	var request message

	if !json.Valid(content) {
		return failure(nil, -32700, "Parse error")
	}

	if err := json.Unmarshal(content, &request); err != nil || request.JSONRPC != "2.0" || request.Method == "" {
		return failure(nil, -32600, "Invalid request")
	}

	if request.ID == nil {
		return nil
	}

	result, ok := s.result(ctx, request)

	switch {
	case ok:
		return map[string]any{"jsonrpc": "2.0", "id": request.ID, "result": result}
	case request.Method == "tools/call":
		return failure(request.ID, -32602, "Unknown tool")
	default:
		return failure(request.ID, -32601, "Method not found: "+request.Method)
	}
}

func (s Server) result(ctx context.Context, request message) (any, bool) {
	switch request.Method {
	case "initialize":
		return s.initialize(request.Params.ProtocolVersion), true
	case "ping":
		return map[string]any{}, true
	case "tools/list":
		return map[string]any{"tools": s.Tools.List()}, true
	case "tools/call":
		return s.Tools.Call(ctx, request.Params.Name, request.Params.Arguments)
	}

	return nil, false
}

func (s Server) initialize(requested string) map[string]any {
	version := protocolVersions[0]

	for _, supported := range protocolVersions {
		if supported == requested {
			version = requested
		}
	}

	return map[string]any{
		"protocolVersion": version,
		"capabilities":    map[string]any{"tools": map[string]any{}},
		"serverInfo":      map[string]string{"name": "orbel", "version": s.Version},
	}
}

func failure(id *json.RawMessage, code int, text string) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": text}}
}
