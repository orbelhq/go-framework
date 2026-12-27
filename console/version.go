package console

import (
	"cmp"
	"context"
	"fmt"
	"strconv"
	"time"
)

func runVersionNew(_ context.Context, c *cli) (result, error) {
	app, err := c.project.readApp()
	if err != nil {
		return nil, err
	}

	last, err := app.lastVersion()
	if err := cmp.Or(err, app.openVersions(last+1)); err != nil {
		return nil, err
	}

	next := fmt.Sprintf("v%[1]d answers as v%[2]d: write func RoutesV%[1]d in a domain that changes, then run go "+
		"generate ./... v%[2]d keeps working.", last+1, last)

	return c.project.updated(app, next)
}

// updated writes bootstrap/app.go with its edits.
func (p project) updated(app *goSource, next string) (result, error) {
	edited, err := app.change()
	if err != nil {
		return nil, err
	}

	return changed{Files: []string{appFile}, Next: next}, p.write([]change{edited})
}

func runVersionDeprecate(_ context.Context, c *cli) (result, error) {
	version, err := strconv.Atoi(c.argument(""))
	if err != nil {
		return nil, usage("give the version to deprecate: orbel version deprecate 1 --sunset=2027-07-01")
	}

	sunset, err := readDate(c.sunset)
	if err != nil {
		return nil, err
	}

	app, err := c.project.readApp()
	if err != nil {
		return nil, err
	}

	if err := app.deprecate(version, sunset); err != nil {
		return nil, err
	}

	return c.project.updated(app, deprecationNext(version, sunset))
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

// deprecate writes app.Deprecate(n, since, sunset) after app.Versions(last), from today. A version deprecated already
// keeps the date it was deprecated on: only its sunset changes.
func (s *goSource) deprecate(version int, sunset time.Time) error {
	last, err := s.lastVersion()
	if err != nil {
		return err
	}

	if version < 1 || version > last {
		return fmt.Errorf("the last version is %d: give a version of the API", last)
	}

	s.importStandard("time")

	if earlier := s.appCalls("Deprecate", version); len(earlier) > 0 {
		s.replace(earlier[0].Args[len(earlier[0].Args)-1], dateCode(sunset))

		return nil
	}

	return s.addDeprecation(last, fmt.Sprintf("app.Deprecate(%d, %s, %s)", version, dateCode(time.Now().UTC()),
		dateCode(sunset)))
}

// addDeprecation adds the call after app.Versions(last), that it adds too when the project has none: a version is open
// before a line names it.
func (s *goSource) addDeprecation(last int, call string) error {
	if opening := s.appCalls("Versions", last); len(opening) > 0 {
		s.insert(opening[0].End(), "\n\t"+call)

		return nil
	}

	return s.addFirst(fmt.Sprintf("app.Versions(%d)\n\t%s", last, call))
}

// dateCode is the Go code of a date: time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC), or time.Time{} for none.
func dateCode(date time.Time) string {
	if date.IsZero() {
		return "time.Time{}"
	}

	return fmt.Sprintf("time.Date(%d, %d, %d, 0, 0, 0, 0, time.UTC)", date.Year(), date.Month(), date.Day())
}
