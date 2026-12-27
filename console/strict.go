package console

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/v3/internal/domains"
	"github.com/orbelhq/go-framework/v3/internal/strictlint"
)

// strictFindings checks the project against the rules of AGENTS.md that golangci-lint does not have: blocks nested
// twice at most, 20 lines and 3 parameters at most, no vague name, no linter directive, no generated file, no file
// that the build leaves out, no main package that ./... leaves out, no package that the build uses outside the
// packages that the other steps check, no package out of the folders of a project, no table outside the service, and
// no file of the domains that is out of date. Each finding is a line; any fails the step.
func strictFindings(ctx context.Context) (string, int) {
	lines, err := strictLines(ctx)
	if err != nil {
		return err.Error(), 1
	}

	return strings.Join(lines, "\n"), min(len(lines), 1)
}

// strictLines are the findings of the strict step, a line each.
func strictLines(ctx context.Context) ([]string, error) {
	findings, err := strictlint.CheckDir(".")
	tables, tablesErr := strictlint.CheckTables(ctx, ".")
	packages, listErr := listPackages(ctx)
	files, walkErr := leftOutMains(packages.matched)
	stale, staleErr := staleDomains(os.DirFS("."))
	lines := slices.Concat(stale, files, packages.unchecked, packages.misplaced())

	for _, finding := range slices.Concat(findings, tables) {
		lines = append(lines, finding.String())
	}

	return lines, errors.Join(err, listErr, walkErr, tablesErr, staleErr)
}

// staleDomains is the finding of a bootstrap/domains_gen.go that is not the one of the folders of internal/.
func staleDomains(project fs.FS) ([]string, error) {
	isStale, err := domains.IsStale(project)
	if err != nil || !isStale {
		return nil, err
	}

	return []string{domains.File + ": not up to date with the folders of internal/: run go generate ./..."}, nil
}
