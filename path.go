package orbel

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/orbelhq/go-framework/v2/internal/validation"
)

// segment is one part of the path of a route: a literal, or a parameter with its name and its type.
type segment struct {
	literal string
	name    string
	kind    string
}

// parameterKind is what a parameter of a type takes, as the segment of a request and as a field of an input.
type parameterKind struct {
	takes  func(text string) bool
	field  validation.Kind
	schema JSON
}

// parameterKinds are the types that a path writes after the name of a parameter; none is a text.
var parameterKinds = map[string]parameterKind{
	"": {takes: func(string) bool { return true }, field: validation.String, schema: JSON{"type": "string"}},
	"int": {
		takes: isInteger, field: validation.Integer, schema: JSON{"type": "integer", "minimum": 0},
	},
	"uuid": {
		takes: validation.UUID.Matches, field: validation.String, schema: JSON{"type": "string", "format": "uuid"},
	},
}

var (
	// parameterPattern is a parameter of a path: {name} or {id:int}.
	parameterPattern = regexp.MustCompile(`^\{([a-z][a-z0-9_]*)(?::(int|uuid))?\}$`)
	// integerPattern is an integer from 0 written in one way only: 007 is another path than 7.
	integerPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)$`)
)

// readPath splits the path of a route, "/v1/users/{id:int}", into its segments.
func readPath(path string) ([]segment, error) {
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	segments := make([]segment, len(parts))

	for i, part := range parts {
		read, isWritten := readSegment(part)
		if !isWritten || !strings.HasPrefix(path, "/") {
			return nil, fmt.Errorf("the path %q is not written as /users/{id:int}, with int, uuid or no type", path)
		}

		segments[i] = read
	}

	return segments, checkNames(segments)
}

// readSegment reads one part of the path of a route, and tells whether it is well written.
func readSegment(part string) (segment, bool) {
	if match := parameterPattern.FindStringSubmatch(part); match != nil {
		return segment{name: match[1], kind: match[2]}, true
	}

	return segment{literal: part}, part != "" && !strings.ContainsAny(part, "{}")
}

// checkNames refuses a path that names two parameters alike.
func checkNames(segments []segment) error {
	names := map[string]bool{}

	for _, parameter := range parametersOf(segments) {
		if names[parameter.name] {
			return fmt.Errorf("the path names {%s} twice", parameter.name)
		}

		names[parameter.name] = true
	}

	return nil
}

// parametersOf are the parameters among the segments, in their order.
func parametersOf(segments []segment) []segment {
	return slices.DeleteFunc(slices.Clone(segments), func(s segment) bool { return s.name == "" })
}

// publicPath is the path as the OpenAPI document writes it: /v1/users/{id}.
func publicPath(segments []segment) string {
	return pathOf(segments, func(name string) string { return "{" + name + "}" })
}

// pathOf is the path of the segments with the value of each parameter.
func pathOf(segments []segment, value func(name string) string) string {
	var path strings.Builder

	for _, segment := range segments {
		path.WriteString("/" + segment.literal)

		if segment.name != "" {
			path.WriteString(value(segment.name))
		}
	}

	return path.String()
}

// splitPath are the decoded segments of the path of a request, given as it was sent; false when a segment decodes to
// what no route takes.
func splitPath(escaped string) ([]string, bool) {
	parts := strings.Split(strings.TrimPrefix(escaped, "/"), "/")

	for i, part := range parts {
		decoded, err := url.PathUnescape(part)
		if err != nil || !isSegment(decoded) {
			return nil, false
		}

		parts[i] = decoded
	}

	return parts, true
}

// isSegment tells whether a decoded segment is one name: neither empty, nor a way to another folder, without a slash
// nor a control character.
func isSegment(text string) bool {
	if slices.Contains([]string{"", ".", ".."}, text) || !validation.IsText(text) {
		return false
	}

	return !strings.ContainsFunc(text, func(char rune) bool { return char == '/' || unicode.IsControl(char) })
}

// isInteger tells whether a segment is an integer from 0 that an int holds.
func isInteger(text string) bool {
	_, err := strconv.Atoi(text)

	return err == nil && integerPattern.MatchString(text)
}
