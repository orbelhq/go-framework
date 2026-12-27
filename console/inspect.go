package console

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	orbel "github.com/orbelhq/go-framework/v3"
)

// listed is the result of orbel list.
type listed struct {
	Version  string      `json:"version"`
	Commands []described `json:"commands"`
}

type described struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (l listed) text() string {
	rows := make([][]string, len(l.Commands))

	for i, command := range l.Commands {
		rows[i] = []string{"  " + command.Name, command.Description}
	}

	return lines("Orbel "+l.Version, "") + table(rows)
}

func runList(context.Context, *cli) (result, error) {
	list := listed{Version: orbel.Version}

	for _, command := range commands() {
		list.Commands = append(list.Commands, described{Name: command.name, Description: command.description})
	}

	return list, nil
}

// routes is the result of orbel routes.
type routes struct {
	Routes []route `json:"routes"`
	// Pending are the entries of the domains whose version is not open.
	Pending []string `json:"pending"`
}

type route struct {
	Method  string `json:"method"`
	Path    string `json:"path"`
	Version *int   `json:"version"`
	Handler string `json:"handler"`
	Summary string `json:"summary"`
	Tool    bool   `json:"tool"`
	Input   any    `json:"input"`
}

// version is the version of the route, nothing for a route without one.
func (r route) version() string {
	if r.Version == nil {
		return ""
	}

	return strconv.Itoa(*r.Version)
}

func (r routes) text() string {
	rows := [][]string{{"METHOD", "PATH", "VERSION", "HANDLER", "SUMMARY"}}

	for _, route := range r.Routes {
		rows = append(rows, []string{route.Method, route.Path, route.version(), route.Handler, route.Summary})
	}

	var text strings.Builder

	text.WriteString(table(rows))

	for _, entry := range r.Pending {
		text.WriteString(lines("Not served, as its version is not open: " + entry))
	}

	return text.String()
}

func runRoutes(_ context.Context, c *cli) (result, error) {
	list := routes{Routes: []route{}, Pending: c.app.Pending()}

	for declared := range c.app.Endpoints() {
		described := route{
			Method: declared.Method, Path: declared.Path, Handler: declared.Handler, Summary: declared.Summary,
			Tool: declared.IsTool, Input: declared.Input,
		}

		if declared.Version > 0 {
			described.Version = &declared.Version
		}

		list.Routes = append(list.Routes, described)
	}

	return list, nil
}

// printedDocument is the OpenAPI document that orbel openapi prints.
type printedDocument struct {
	json.RawMessage
}

func (d printedDocument) text() string {
	return string(d.RawMessage) + "\n"
}

func runOpenAPI(_ context.Context, c *cli) (result, error) {
	// The document holds strings, booleans, maps, slices and finite numbers (rules refuse Inf and NaN): it encodes.
	content, _ := json.MarshalIndent(c.app.OpenAPI(), "", "    ")

	if c.output != "" {
		return c.writeOutput(c.output, append(content, '\n'))
	}

	return printedDocument{RawMessage: content}, nil
}

// written is the result of a command that writes one file.
type written struct {
	Written string `json:"written"`
}

func (w written) text() string {
	return lines("Written: " + w.Written)
}

func (c *cli) writeOutput(file string, content []byte) (result, error) {
	if err := c.project.root.WriteFile(file, content, sourceFile); err != nil {
		return nil, fmt.Errorf("cannot write %q: %w", file, err)
	}

	return written{Written: file}, nil
}
