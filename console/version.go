package console

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

// apiFile is the file of the project that registers each version of the routes.
const apiFile = "routes/api.go"

var (
	versionFile = regexp.MustCompile(`^v([0-9]+)\.go$`)
	sunsetDate  = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
)

// changed is the result of a command that changes the code of the project: the files it wrote, the first created
// ones then the updated ones, and what to do next.
type changed struct {
	Files   []string `json:"files"`
	Next    string   `json:"next"`
	created int
}

func (c changed) text() string {
	var text []string

	for i, file := range c.Files {
		if i < c.created {
			text = append(text, "Created: "+file)
		} else {
			text = append(text, "Updated: "+file)
		}
	}

	return lines(append(text, c.Next)...)
}

func runVersionNew(_ context.Context, c *cli) (result, error) {
	last := c.project.lastVersion()

	if last == 0 {
		return nil, errors.New("no routes/v1.go: there is no version to start from")
	}

	file, err := c.project.copyVersion(last)
	if err != nil {
		return nil, err
	}

	next := fmt.Sprintf("Change in %s only what breaks clients; v%d keeps working.", file, last)

	return changed{Files: []string{file, apiFile}, Next: next, created: 1}, nil
}

// lastVersion is the highest N of the files routes/vN.go, or 0 when there is none.
func (p project) lastVersion() int {
	files, _ := fs.Glob(p.root.FS(), "routes/v*.go")
	last := 0

	for _, file := range files {
		if info, err := fs.Stat(p.root.FS(), file); err != nil || !info.Mode().IsRegular() {
			continue
		}

		if match := versionFile.FindStringSubmatch(filepath.Base(file)); match != nil {
			n, _ := strconv.Atoi(match[1])
			last = max(last, n)
		}
	}

	return last
}

// copyVersion writes routes/vN+1.go from routes/vN.go, with its function VN renamed VN+1 and its documentation
// following, and registers it in routes/api.go.
func (p project) copyVersion(last int) (string, error) {
	from := fmt.Sprintf("routes/v%d.go", last)

	source, err := p.readSource(from)
	if err != nil {
		return "", err
	}

	function := source.function(fmt.Sprintf("V%d", last))

	if function == nil {
		return "", fmt.Errorf("%s has no func V%d", from, last)
	}

	renameVersion(source, function, last)
	file := fmt.Sprintf("routes/v%d.go", last+1)

	if err := p.writeSource(file, source); err != nil {
		return "", err
	}

	return file, p.registerVersion(last + 1)
}

// renameVersion renames the function VN and every use of it VN+1, and in its documentation the words VN,
// version N and /vN.
func renameVersion(source *goSource, function *ast.FuncDecl, last int) {
	name, next := function.Name.Name, fmt.Sprintf("V%d", last+1)

	ast.Inspect(source.file, func(node ast.Node) bool {
		if ident, ok := node.(*ast.Ident); ok && ident.Name == name {
			source.replace(ident, next)
		}

		return true
	})

	if function.Doc == nil {
		return
	}

	words := regexp.MustCompile(fmt.Sprintf(`(\bV|\bversion |/v)%d\b`, last))

	for _, comment := range function.Doc.List {
		source.replace(comment, words.ReplaceAllString(comment.Text, fmt.Sprintf("${1}%d", last+1)))
	}
}

// registerVersion adds app.Version(n, Vn) to routes/api.go, after the last version.
func (p project) registerVersion(version int) error {
	source, err := p.readSource(apiFile)
	if err != nil {
		return err
	}

	versions := source.appCalls("Version", 0)

	if len(versions) == 0 {
		return errors.New("routes/api.go has no app.Version(...) line")
	}

	source.insert(versions[len(versions)-1].End(), fmt.Sprintf("\n\tapp.Version(%d, V%d)", version, version))

	return p.writeSource(apiFile, source)
}

// readSource reads and parses a Go file of the project.
func (p project) readSource(file string) (*goSource, error) {
	code, err := p.root.ReadFile(file)
	if err != nil {
		return nil, err
	}

	return parseGo(file, code)
}

func runVersionDeprecate(_ context.Context, c *cli) (result, error) {
	version, err := strconv.Atoi(c.argument(0, ""))
	if err != nil {
		return nil, usage("give the version to deprecate: orbel version deprecate -sunset=2027-07-01 1")
	}

	sunset, err := c.deprecate(version)
	if err != nil {
		return nil, err
	}

	next := fmt.Sprintf("Every v%d response now carries the Deprecation header", version)

	if !sunset.IsZero() {
		next += " and Sunset " + sunset.Format(time.DateOnly)
	}

	return changed{Files: []string{apiFile}, Next: next + "."}, nil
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

// writeDeprecation writes app.Deprecate(n, since, sunset) in routes/api.go, after app.Version(n, ...), in place of an
// earlier one, and imports time.
func (p project) writeDeprecation(version int, since, sunset time.Time) error {
	source, err := p.readSource(apiFile)
	if err != nil {
		return err
	}

	versions := source.appCalls("Version", version)

	if len(versions) == 0 {
		return fmt.Errorf("routes/api.go has no app.Version(%d, ...) line: give a version of the API", version)
	}

	for _, earlier := range source.appCalls("Deprecate", version) {
		source.removeLine(earlier)
	}

	line := fmt.Sprintf("\n\tapp.Deprecate(%d, %s, %s)", version, dateCode(since), dateCode(sunset))
	source.insert(versions[0].End(), line)
	source.addImport("time")

	return p.writeSource(apiFile, source)
}

// dateCode is the Go code of a date: time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC), or time.Time{} for none.
func dateCode(date time.Time) string {
	if date.IsZero() {
		return "time.Time{}"
	}

	return fmt.Sprintf("time.Date(%d, %d, %d, 0, 0, 0, 0, time.UTC)", date.Year(), date.Month(), date.Day())
}
