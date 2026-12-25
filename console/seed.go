package console

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/v3/internal/noun"
	"github.com/orbelhq/go-framework/v3/internal/strictlint"
)

const (
	// appFile declares what every domain shares, and the seeds.
	appFile = "bootstrap/app.go"
	// seeds is the folder of the seeds of a project, which is their package.
	seeds = "database/seeds"
)

// seeded is the result of orbel db seed: the rows of each table.
type seeded struct {
	Seeded map[string]int `json:"seeded"`
}

func (s seeded) text() string {
	if len(s.Seeded) == 0 {
		return lines("Nothing to seed: write a seed with orbel make seed users.")
	}

	var counts []string

	for _, table := range slices.Sorted(maps.Keys(s.Seeded)) {
		counts = append(counts, fmt.Sprintf("%s: %d rows", table, s.Seeded[table]))
	}

	return lines("Seeded " + strings.Join(counts, ", "))
}

func runSeed(ctx context.Context, c *cli) (result, error) {
	counts, err := c.app.Seed(ctx)
	if err != nil {
		return nil, err
	}

	return seeded{Seeded: counts}, nil
}

// seed is a seed to write: the name of its rows, order_lines, and its function, OrderLines.
type seed struct {
	Name     string
	Function string
}

// file is the file of the seed.
func (s seed) file() string {
	return path.Join(seeds, s.Name+".go")
}

// seedOf is the seed of a name. Go takes a file whose name ends with _test for a test.
func seedOf(name string) (seed, error) {
	if !noun.IsSnake(name) || strings.HasSuffix(name, "_test") || strictlint.IsVague(name) {
		return seed{}, usage("%q is no name of a seed: name its rows in snake_case. Usage: orbel make seed orders", name)
	}

	return seed{Name: name, Function: goName(name)}, nil
}

// runMakeSeed writes a seed, and the line of bootstrap/app.go that runs it after the others.
func runMakeSeed(_ context.Context, c *cli) (result, error) {
	wanted, err := seedOf(c.argument(""))
	if err != nil {
		return nil, err
	}

	files, err := c.project.planSeed(wanted)
	if err != nil {
		return nil, err
	}

	made := changed{Files: []string{wanted.file(), appFile}, Next: "Write its rows, then run orbel db seed."}

	return made, c.project.write(files)
}

// planSeed is the code of the file of a seed that the project does not have, then of bootstrap/app.go.
func (p project) planSeed(wanted seed) ([]change, error) {
	if present := p.present(wanted.file()); present != "" {
		return nil, fmt.Errorf("%s exists already: nothing was written", present)
	}

	module, err := p.module()
	if err != nil {
		return nil, err
	}

	app, err := p.seeded(module, "seeds."+wanted.Function)

	return []change{{file: wanted.file(), code: render("seed", wanted)}, app}, err
}

// seeded is bootstrap/app.go with one more seed.
func (p project) seeded(module, function string) (change, error) {
	source, err := p.readGo(appFile)
	if err != nil {
		return change{}, err
	}

	source.importPackage(module, seeds)

	if err := source.addSeed(function); err != nil {
		return change{}, err
	}

	return source.change()
}

// addSeed adds a seed at the end of app.Seeds(seeds.Users), or that call itself, first in the function API.
func (s *goSource) addSeed(function string) error {
	if calls := s.appCalls("Seeds", 0); len(calls) > 0 {
		return s.addArgument(calls[len(calls)-1], function)
	}

	declared := s.function("API")
	if declared == nil {
		return errors.New(appFile + " has no func API(app *orbel.App)")
	}

	s.insert(declared.Body.Lbrace+1, "\n\tapp.Seeds("+function+")\n")

	return nil
}
