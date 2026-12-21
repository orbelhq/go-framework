package console

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// apiFile is the file of the project that registers each version of the routes.
const apiFile = "routes/api.go"

var (
	versionFile = regexp.MustCompile(`^v([0-9]+)\.go$`)
	sunsetDate  = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
)

func runVersionNew(_ context.Context, c *cli) int {
	last := c.project.lastVersion()

	if last == 0 {
		c.line("No routes/v1.go: there is no version to start from.")

		return 1
	}

	file, err := c.project.copyVersion(last)
	if err != nil {
		c.line("%v", err)

		return 1
	}

	next := fmt.Sprintf("Change in %s only what breaks clients; v%d keeps working.", file, last)

	if c.json {
		return c.print(map[string]any{"files": []string{file, apiFile}, "next": next})
	}

	c.line("Created: %s\nUpdated: %s\n%s", file, apiFile, next)

	return 0
}

// lastVersion is the highest N of the files routes/vN.go, or 0 when there is none.
func (p project) lastVersion() int {
	files, _ := fs.Glob(p.root.FS(), "routes/v*.go")
	last := 0

	for _, file := range files {
		if match := versionFile.FindStringSubmatch(filepath.Base(file)); match != nil {
			n, _ := strconv.Atoi(match[1])
			last = max(last, n)
		}
	}

	return last
}

// copyVersion writes routes/vN+1.go from routes/vN.go, with its function VN+1, and registers it in routes/api.go.
func (p project) copyVersion(last int) (string, error) {
	code, err := p.root.ReadFile(fmt.Sprintf("routes/v%d.go", last))
	if err != nil {
		return "", err
	}

	next := last + 1
	file := fmt.Sprintf("routes/v%d.go", next)

	for _, pattern := range []string{`\bV%d\b`, `\bversion %d\b`, `/v%d\b`} {
		name := regexp.MustCompile(fmt.Sprintf(pattern, last))
		code = name.ReplaceAll(code, []byte(strings.ReplaceAll(fmt.Sprintf(pattern, next), `\b`, "")))
	}

	if err := p.writeGo(file, code); err != nil {
		return "", err
	}

	return file, p.registerVersion(next)
}

// registerVersion adds app.Version(n, Vn) to routes/api.go, after the last version.
func (p project) registerVersion(version int) error {
	api, err := p.root.ReadFile(apiFile)
	if err != nil {
		return err
	}

	last := bytes.LastIndex(api, []byte("app.Version("))

	if last < 0 {
		return errors.New("routes/api.go has no app.Version(...) line")
	}

	end := last + bytes.IndexByte(api[last:], '\n') + 1
	line := fmt.Sprintf("\tapp.Version(%d, V%d)\n", version, version)

	return p.writeGo(apiFile, slices.Concat(api[:end], []byte(line), api[end:]))
}

func runVersionDeprecate(_ context.Context, c *cli) int {
	version, err := strconv.Atoi(c.argument(0, ""))
	if err != nil {
		c.line("Give the version to deprecate: orbel version deprecate -sunset=2027-07-01 1.")

		return 2
	}

	sunset, err := c.deprecate(version)
	if err != nil {
		c.line("%v", err)

		return 1
	}

	return c.deprecated(version, sunset)
}

// deprecate deprecates the version from today until the date of -sunset, and returns that date.
func (c *cli) deprecate(version int) (time.Time, error) {
	sunset, err := c.sunsetDate()
	if err != nil {
		return sunset, err
	}

	return sunset, c.project.writeDeprecation(version, time.Now().UTC(), sunset)
}

// sunsetDate is the date of -sunset=YYYY-MM-DD, or zero without it.
func (c *cli) sunsetDate() (time.Time, error) {
	if c.sunset == "" {
		return time.Time{}, nil
	}

	if !sunsetDate.MatchString(c.sunset) {
		return time.Time{}, errors.New("give the sunset date as YYYY-MM-DD: -sunset=2027-07-01")
	}

	return time.Parse(time.DateOnly, c.sunset)
}

func (c *cli) deprecated(version int, sunset time.Time) int {
	next := fmt.Sprintf("Every v%d response now carries the Deprecation header", version)

	if !sunset.IsZero() {
		next += " and Sunset " + sunset.Format(time.DateOnly)
	}

	if c.json {
		return c.print(map[string]any{"files": []string{apiFile}, "next": next + "."})
	}

	c.line("Updated: %s\n%s.", apiFile, next)

	return 0
}

// writeDeprecation writes app.Deprecate(n, since, sunset) in routes/api.go, after app.Version(n, ...), in place of an
// earlier one.
func (p project) writeDeprecation(version int, since, sunset time.Time) error {
	api, err := p.root.ReadFile(apiFile)
	if err != nil {
		return err
	}

	earlier := regexp.MustCompile(fmt.Sprintf(`(?m)^[ \t]*app\.Deprecate\(%d,.*\n`, version))
	api = earlier.ReplaceAll(api, nil)
	at := regexp.MustCompile(fmt.Sprintf(`(?m)^[ \t]*app\.Version\(%d,.*\n`, version)).FindIndex(api)

	if at == nil {
		return fmt.Errorf("routes/api.go has no app.Version(%d, ...) line: give a version of the API", version)
	}

	line := fmt.Sprintf("\tapp.Deprecate(%d, %s, %s)\n", version, dateCode(since), dateCode(sunset))

	if api, err = withTimeImport(slices.Concat(api[:at[1]], []byte(line), api[at[1]:])); err != nil {
		return err
	}

	return p.writeGo(apiFile, api)
}

// dateCode is the Go code of a date: time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC), or time.Time{} for none.
func dateCode(date time.Time) string {
	if date.IsZero() {
		return "time.Time{}"
	}

	return fmt.Sprintf("time.Date(%d, %d, %d, 0, 0, 0, 0, time.UTC)", date.Year(), date.Month(), date.Day())
}

// withTimeImport adds "time" to the imports of the code when it has none: in the import block, or in an import
// of its own after the package clause.
func withTimeImport(code []byte) ([]byte, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, apiFile, code, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}

	for _, spec := range file.Imports {
		if spec.Path.Value == `"time"` {
			return code, nil
		}
	}

	at, text := files.Position(file.Name.End()).Offset, "\n\nimport \"time\""

	if block := importBlock(file.Decls); block != nil {
		at, text = files.Position(block.Lparen).Offset+1, "\n\t\"time\""
	}

	return slices.Concat(code[:at], []byte(text), code[at:]), nil
}

// importBlock is the first import ( ... ) of the declarations, or nil.
func importBlock(decls []ast.Decl) *ast.GenDecl {
	for _, decl := range decls {
		if block, ok := decl.(*ast.GenDecl); ok && block.Lparen.IsValid() {
			return block
		}
	}

	return nil
}
