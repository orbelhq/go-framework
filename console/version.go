package console

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func runVersionNew(_ context.Context, c *cli) (result, error) {
	api, err := c.project.readRoutes()
	if err != nil {
		return nil, err
	}

	last := api.lastVersion()
	if err := api.copyVersion(last); err != nil {
		return nil, err
	}

	next := fmt.Sprintf("In version %d, replace only the domains that break clients; version %d keeps working.", last+1,
		last)

	return c.project.updated(api, next)
}

// copyVersion adds the version after the last one, with the same domains.
func (s *goSource) copyVersion(last int) error {
	domains := ""

	for _, call := range s.appCalls("Version", last) {
		domains = strings.TrimLeft(s.text(call.Args[0].End(), call.Rparen), ", ")
	}

	return s.addVersion(last+1, domains)
}

// updated writes routes/api.go with its edits.
func (p project) updated(api *goSource, next string) (result, error) {
	routes, err := api.change()
	if err != nil {
		return nil, err
	}

	return changed{Created: []string{}, Updated: []string{apiFile}, Next: next}, p.write([]change{routes})
}

func runVersionDeprecate(_ context.Context, c *cli) (result, error) {
	version, err := strconv.Atoi(c.argument(0, ""))
	if err != nil {
		return nil, usage("give the version to deprecate: orbel version deprecate 1 --sunset=2027-07-01")
	}

	sunset, err := readDate(c.sunset)
	if err != nil {
		return nil, err
	}

	api, err := c.project.readRoutes()
	if err != nil {
		return nil, err
	}

	if err := api.deprecate(version, sunset); err != nil {
		return nil, err
	}

	return c.project.updated(api, deprecationNext(version, sunset))
}

// readDate is the date of --sunset=YYYY-MM-DD, zero without it.
func readDate(text string) (time.Time, error) {
	if text == "" {
		return time.Time{}, nil
	}

	date, err := time.Parse(time.DateOnly, text)
	if err != nil {
		return time.Time{}, usage("give the date the version stops answering as YYYY-MM-DD: --sunset=2027-07-01")
	}

	return date, nil
}

// deprecationNext tells what the deprecation changes for the clients.
func deprecationNext(version int, sunset time.Time) string {
	next := fmt.Sprintf("Every v%d response now carries the Deprecation header", version)

	if !sunset.IsZero() {
		next += " and Sunset " + sunset.Format(time.DateOnly)
	}

	return next + "."
}

// deprecate writes app.Deprecate(n, since, sunset) after app.Version(n, ...), from today. A version deprecated already
// keeps the date it was deprecated on: only its sunset changes.
func (s *goSource) deprecate(version int, sunset time.Time) error {
	versions := s.appCalls("Version", version)
	if version < 1 || len(versions) == 0 {
		return fmt.Errorf("%s has no app.Version(%d, ...) line: give a version of the API", apiFile, version)
	}

	s.importStandard("time")

	earlier := s.appCalls("Deprecate", version)
	if len(earlier) == 0 {
		s.insert(versions[0].End(), fmt.Sprintf("\n\tapp.Deprecate(%d, %s, %s)", version, dateCode(time.Now().UTC()),
			dateCode(sunset)))

		return nil
	}

	s.replace(earlier[0].Args[len(earlier[0].Args)-1], dateCode(sunset))

	return nil
}

// dateCode is the Go code of a date: time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC), or time.Time{} for none.
func dateCode(date time.Time) string {
	if date.IsZero() {
		return "time.Time{}"
	}

	return fmt.Sprintf("time.Date(%d, %d, %d, 0, 0, 0, 0, time.UTC)", date.Year(), date.Month(), date.Day())
}
