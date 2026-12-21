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
)

// changed is the result of a command that changes the code of the project: the files it wrote, the first created
// ones then the updated ones, and what to do next.
type changed struct {
	Files   []string `json:"files"`
	Next    string   `json:"next"`
	created int
}

func (c changed) text() string {
	text := make([]string, len(c.Files))

	for i, file := range c.Files {
		text[i] = c.verb(i) + ": " + file
	}

	return lines(append(text, c.Next)...)
}

// verb tells what the command did to the file at index i.
func (c changed) verb(i int) string {
	if i < c.created {
		return "Created"
	}

	return "Updated"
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
		last = max(last, p.versionOf(file))
	}

	return last
}

// versionOf is the N of a regular file routes/vN.go, 0 for another file.
func (p project) versionOf(file string) int {
	match := versionFile.FindStringSubmatch(filepath.Base(file))
	if match == nil || !p.isRegular(file) {
		return 0
	}

	n, _ := strconv.Atoi(match[1])

	return n
}

// isRegular tells whether the file of the project is a regular file.
func (p project) isRegular(file string) bool {
	info, err := fs.Stat(p.root.FS(), file)

	return err == nil && info.Mode().IsRegular()
}

// copyVersion writes routes/vN+1.go from routes/vN.go, with its function VN renamed VN+1 and its documentation
// following, and registers it in routes/api.go.
func (p project) copyVersion(last int) (string, error) {
	source, err := p.nextVersionSource(last)
	if err != nil {
		return "", err
	}

	file := fmt.Sprintf("routes/v%d.go", last+1)

	if err := p.writeSource(file, source); err != nil {
		return "", err
	}

	return file, p.registerVersion(last + 1)
}

// nextVersionSource is the code of routes/vN.go renamed for version N+1.
func (p project) nextVersionSource(last int) (*goSource, error) {
	source, err := p.readSource(fmt.Sprintf("routes/v%d.go", last))
	if err != nil {
		return nil, err
	}

	return source, source.renameVersion(last)
}

// renameVersion renames the function VN and every use of it VN+1, and in its documentation the words VN,
// version N and /vN.
func (s *goSource) renameVersion(last int) error {
	function := s.function(fmt.Sprintf("V%d", last))
	if function == nil {
		return fmt.Errorf("%s has no func V%d", s.name, last)
	}

	s.renameAll(function.Name.Name, fmt.Sprintf("V%d", last+1))
	s.renameDoc(function.Doc, last)

	return nil
}

// renameAll renames every identifier name of the file.
func (s *goSource) renameAll(name, next string) {
	ast.Inspect(s.file, func(node ast.Node) bool { return s.rename(node, name, next) })
}

// rename renames the node when it is the identifier name; ast.Inspect goes on in every case.
func (s *goSource) rename(node ast.Node, name, next string) bool {
	if identifier, ok := node.(*ast.Ident); ok && identifier.Name == name {
		s.replace(identifier, next)
	}

	return true
}

// renameDoc moves the version of the documentation from last to the next.
func (s *goSource) renameDoc(doc *ast.CommentGroup, last int) {
	if doc == nil {
		return
	}

	words := regexp.MustCompile(fmt.Sprintf(`(\bV|\bversion |/v)%d\b`, last))

	for _, comment := range doc.List {
		s.replace(comment, words.ReplaceAllString(comment.Text, fmt.Sprintf("${1}%d", last+1)))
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

	return changed{Files: []string{apiFile}, Next: deprecationNext(version, sunset)}, nil
}

// deprecationNext tells what the deprecation changes for the clients.
func deprecationNext(version int, sunset time.Time) string {
	next := fmt.Sprintf("Every v%d response now carries the Deprecation header", version)

	if !sunset.IsZero() {
		next += " and Sunset " + sunset.Format(time.DateOnly)
	}

	return next + "."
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

	sunset, err := time.Parse(time.DateOnly, c.sunset)
	if err != nil {
		return time.Time{}, fmt.Errorf("give the sunset date as YYYY-MM-DD: -sunset=2027-07-01 (%w)", err)
	}

	return sunset, nil
}

// writeDeprecation writes app.Deprecate(n, since, sunset) in routes/api.go, after app.Version(n, ...), in place of an
// earlier one, and imports time.
func (p project) writeDeprecation(version int, since, sunset time.Time) error {
	source, err := p.readSource(apiFile)
	if err != nil {
		return err
	}

	if err := source.deprecate(version, since, sunset); err != nil {
		return err
	}

	return p.writeSource(apiFile, source)
}

// deprecate writes app.Deprecate(n, since, sunset) after app.Version(n, ...), in place of an earlier one.
func (s *goSource) deprecate(version int, since, sunset time.Time) error {
	versions := s.appCalls("Version", version)
	if len(versions) == 0 {
		return fmt.Errorf("routes/api.go has no app.Version(%d, ...) line: give a version of the API", version)
	}

	for _, earlier := range s.appCalls("Deprecate", version) {
		s.removeLine(earlier)
	}

	s.insert(versions[0].End(), fmt.Sprintf("\n\tapp.Deprecate(%d, %s, %s)", version, dateCode(since), dateCode(sunset)))
	s.addImport("time")

	return nil
}

// dateCode is the Go code of a date: time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC), or time.Time{} for none.
func dateCode(date time.Time) string {
	if date.IsZero() {
		return "time.Time{}"
	}

	return fmt.Sprintf("time.Date(%d, %d, %d, 0, 0, 0, 0, time.UTC)", date.Year(), date.Month(), date.Day())
}
