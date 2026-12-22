package console

import (
	"cmp"
	"context"
	"fmt"
	"go/ast"
	"strconv"
	"time"
)

// apiFile is the file of the project that registers each version of the routes.
const apiFile = "routes/api.go"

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
	api, err := c.project.readSource(apiFile)
	if err != nil {
		return nil, err
	}

	if last := api.lastVersion(); c.project.exists(versionRoutesFile(last)) {
		return c.project.copyVersion(api, last)
	}

	return c.project.copyList(api)
}

// lastVersion is the highest n of the app.Version(n, ...) of routes/api.go, or 0 when there is none.
func (s *goSource) lastVersion() int {
	last := 0

	for _, version := range s.appCalls("Version", 0) {
		last = max(last, versionOf(version))
	}

	return last
}

// versionOf is the n of the statement app.Version(n, ...), 0 when it is no literal.
func versionOf(statement *ast.ExprStmt) int {
	call, _ := statement.X.(*ast.CallExpr)

	literal, ok := call.Args[0].(*ast.BasicLit)
	if !ok {
		return 0
	}

	n, _ := strconv.Atoi(literal.Value)

	return n
}

// copyList adds version N+1 to routes/api.go with a copy of the list of the domains of version N.
func (p project) copyList(api *goSource) (result, error) {
	last := api.lastVersion()

	if err := api.copyListOf(last); err != nil {
		return nil, err
	}

	next := fmt.Sprintf("In the list v%d, replace only the routes of the domains that break clients; v%d keeps working.",
		last+1, last)

	return changed{Files: []string{apiFile}, Next: next}, p.writeSource(apiFile, api)
}

// copyListOf adds the version after this one, the last, with a copy of its list.
func (s *goSource) copyListOf(last int) error {
	list := s.list(versionList(last))
	if list == nil {
		return fmt.Errorf("routes/api.go has no list v%d: there is no version to start from", max(last, 1))
	}

	return s.addVersion(last+1, string(s.code[s.offset(list.Lbrace)+1:s.offset(list.Rbrace)]))
}

// copyVersion registers version N+1 in routes/api.go, then writes routes/vN+1.go with the function VN of routes/vN.go
// and its list vNRoutes, renamed VN+1 and vN+1Routes; both are made before either is written.
func (p project) copyVersion(api *goSource, last int) (result, error) {
	changes, err := p.nextVersionChanges(api, last)
	if err != nil {
		return nil, err
	}

	file := versionRoutesFile(last + 1)
	next := fmt.Sprintf("Change in %s only what breaks clients; v%d keeps working.", file, last)

	return changed{Files: []string{file, apiFile}, Next: next, created: 1}, p.writeChanges(changes)
}

// nextVersionChanges are the code of routes/api.go with version N+1, then the code of its file.
func (p project) nextVersionChanges(api *goSource, last int) ([]change, error) {
	code, err := p.nextVersionCode(last)
	if err != nil {
		return nil, err
	}

	registered, err := api.withVersion(last + 1)

	return []change{{apiFile, registered}, {versionRoutesFile(last + 1), code}}, err
}

// withVersion is the code of routes/api.go with app.Version(n, Vn) added after the last version.
func (s *goSource) withVersion(version int) ([]byte, error) {
	err := s.declareVersion(version, versionFunction(version))
	code, formatErr := s.source()

	return code, cmp.Or(err, formatErr)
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
