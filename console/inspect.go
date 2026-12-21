package console

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	orbel "github.com/orbelhq/go-framework"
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
	sorted := slices.SortedFunc(slices.Values(commands()), func(a, b command) int {
		return strings.Compare(a.name, b.name)
	})

	list := listed{Version: orbel.Version}

	for _, command := range sorted {
		list.Commands = append(list.Commands, described{Name: command.name, Description: command.description})
	}

	return list, nil
}

// routes is the result of orbel routes.
type routes struct {
	Routes []route `json:"routes"`
}

type route struct {
	Method  string `json:"method"`
	Path    string `json:"path"`
	Version int    `json:"version"`
	Handler string `json:"handler"`
	Summary string `json:"summary"`
	Rules   any    `json:"rules"`
}

func (r routes) text() string {
	rows := [][]string{{"METHOD", "PATH", "VERSION", "HANDLER", "SUMMARY"}}

	for _, route := range r.Routes {
		rows = append(rows, []string{route.Method, route.Path, strconv.Itoa(route.Version), route.Handler, route.Summary})
	}

	return table(rows)
}

func runRoutes(_ context.Context, c *cli) (result, error) {
	var list routes

	for declared := range c.app.Routes() {
		description := declared.Describe()
		list.Routes = append(list.Routes, route{
			Method: declared.Method, Path: declared.Path, Version: declared.Version,
			Handler: description.Handler, Summary: description.Summary, Rules: description.Rules,
		})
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
	if err := c.project.root.WriteFile(file, content, 0o600); err != nil {
		return nil, fmt.Errorf("cannot write %q: %w", file, err)
	}

	return written{Written: file}, nil
}
