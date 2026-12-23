package strictlint_test

import (
	"strings"
	"testing"
)

// sourceOf is a file that imports the core under a name, with a function whose body is the lines.
func sourceOf(name string, lines ...string) string {
	return "package p\n\nimport " + name + " \"github.com/orbelhq/go-framework/v3\"\n\nfunc f() orbel.Routes {\n" +
		strings.Join(lines, "\n") + "\n}\n"
}

// repeated is the line n times.
func repeated(n int, line string) string {
	return strings.TrimSuffix(strings.Repeat(line+"\n", n), "\n")
}

const tooLong = "source.go:5:1: f has 21 lines, the limit is 20 (length)"

func TestAFunctionHasTwentyLinesAtMostWithoutItsComments(t *testing.T) {
	assertFindings(t, sourceOf("", repeated(20, "g()"), repeated(5, "// why")))
	assertFindings(t, sourceOf("", repeated(21, "g()"), repeated(5, "// why")), tooLong)
	assertFindings(t, "package p\n\nfunc f() {}\n\nfunc g()\n")
}

func TestTheLinesOfAListOfRoutesDoNotCount(t *testing.T) {
	list := "return orbel.Routes{\n// The users.\n" + repeated(40, "h.List,") + "\n}"

	assertFindings(t, sourceOf("", repeated(18, "g()"), list))
	assertFindings(t, sourceOf("orbel", repeated(19, "g()"), list), tooLong)
}

func TestAListThatIsNotOfRoutesOrThatHoldsCodeCounts(t *testing.T) {
	lines := repeated(19, "h.List,")

	for name, list := range map[string]string{
		"another type":        "return orbel.Names{\n" + lines + "\n}",
		"a type of the file":  "return Routes{\n" + lines + "\n}",
		"another package":     "return other.Routes{\n" + lines + "\n}",
		"a value":             "return h.routes.Routes{\n" + lines + "\n}",
		"a function literal":  "return orbel.Routes{\n" + repeated(18, "h.List,") + "\nfunc() {},\n}",
		"a list not returned": "routes := orbel.Routes{\n" + lines + "\n}",
		"two results":         "return orbel.Routes{\n" + lines + "\n}, nil",
	} {
		t.Run(name, func(t *testing.T) { assertFindings(t, sourceOf("", list), tooLong) })
	}
}
