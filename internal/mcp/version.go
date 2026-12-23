package mcp

import (
	"encoding/base64"
	"net/http"
	"slices"
	"strings"
)

// current is the version whose requests each carry their own version, in the _meta of their parameters.
const current = "2026-07-28"

// versionHeader is the HTTP header that names the version of a request.
const versionHeader = "MCP-Protocol-Version"

var (
	// handshakes are the versions of the clients that agree on theirs with initialize, the latest one first.
	handshakes = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}
	// versions are those that the server speaks, the latest one first.
	versions = append([]string{current}, handshakes...)
)

// agreedOn is the version that answers initialize: the one asked for, or the latest one that has this handshake.
func agreedOn(requested string) string {
	if slices.Contains(handshakes, requested) {
		return requested
	}

	return handshakes[0]
}

// checkVersion checks what a request says of itself. One of an older version says nothing, once initialize answered it.
func checkVersion(request message) error {
	requested := request.meta("protocolVersion")
	if requested == nil {
		return checkDiscovery(request)
	}

	if err := checkSupported(requested); err != nil {
		return err
	}

	if request.meta("clientCapabilities") == nil {
		return missing("clientCapabilities")
	}

	return nil
}

// checkDiscovery refuses server/discover without a version: the versions before it have no such request.
func checkDiscovery(request message) error {
	if request.Method == "server/discover" {
		return missing("protocolVersion")
	}

	return nil
}

// checkHeaders checks that the headers of a request say what its body does: a proxy may have trusted them.
func checkHeaders(request message, header http.Header) error {
	requested := request.meta("protocolVersion")
	if requested == nil {
		return checkHandshakeClient(header)
	}

	if err := checkHeader(header, versionHeader, requested); err != nil {
		return err
	}

	if err := checkSupported(requested); err != nil {
		return err
	}

	return checkNames(request, header)
}

// checkNames checks the headers that name the method of the request, and its tool.
func checkNames(request message, header http.Header) error {
	err := checkHeader(header, "Mcp-Method", request.Method)
	if err != nil || request.Method != "tools/call" {
		return err
	}

	return checkHeader(header, "Mcp-Name", request.param("name"))
}

// checkHandshakeClient checks a client of an older version, which repeats in a header the version that it agreed on, if
// it sends one.
func checkHandshakeClient(header http.Header) error {
	sent := header.Values(versionHeader)
	if len(sent) == 0 {
		return nil
	}

	if err := checkSupported(sent[0]); err != nil {
		return err
	}

	if sent[0] == current {
		return missing("protocolVersion")
	}

	return nil
}

func checkHeader(header http.Header, name string, expected any) error {
	sent := header.Values(name)
	if len(sent) != 1 || decoded(sent[0]) != expected {
		return refusal(headerMismatch, name+" is missing or does not match the body.")
	}

	return nil
}

// decoded is the text of a header: =?base64? and ?= stand around one that it cannot hold as it is.
func decoded(header string) any {
	encoded, starts := strings.CutPrefix(header, "=?base64?")
	encoded, ends := strings.CutSuffix(encoded, "?=")

	if !starts || !ends {
		return header
	}

	content, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil
	}

	return string(content)
}

func checkSupported(requested any) error {
	if slices.Contains(versions, text(requested)) {
		return nil
	}

	unsupported := refusal(unsupportedVersion, "Unsupported protocol version")
	unsupported.Details = map[string]any{"supported": versions, "requested": requested}

	return unsupported
}

func missing(name string) error {
	return refusal(invalidParams, "_meta must hold "+metaPrefix+name+".")
}
