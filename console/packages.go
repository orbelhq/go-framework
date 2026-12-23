package console

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// projectPackages are the packages of the build of the project, tests included, as go list prints them.
type projectPackages struct {
	// root is the folder of the module of the project.
	root string
	// matched are the folders of the packages that ./... matches, which the other steps check.
	matched map[string]bool
	// unchecked are the lines of the packages that the build uses and ./... does not match: a package of the project
	// that ./... leaves out (testdata, a folder whose name starts with a dot or _, vendor/, an ignore of go.mod), a
	// module replaced by a folder, another module of a workspace. Only the standard library and the module cache,
	// whose checksums go verifies, are outside the project.
	unchecked []string
}

// listedFields are the fields of a package that is not of the standard library, on a line, for go list.
const listedFields = `{{if not .Standard}}{{.DepOnly}}{{"\t"}}{{.ImportPath}}{{"\t"}}{{.Dir}}{{"\t"}}` +
	`{{with .Module}}{{.Dir}}{{end}}{{"\n"}}{{end}}`

// listPackages lists the packages of the build of the project, apart from the standard library.
func listPackages(ctx context.Context) (projectPackages, error) {
	cache, cacheErr := goOutput(exec.CommandContext(ctx, "go", "env", "GOMODCACHE"))
	listed, listErr := goOutput(exec.CommandContext(ctx, "go", "list", "-deps", "-test", "-f", listedFields, "./..."))
	packages := projectPackages{matched: map[string]bool{}}

	for line := range strings.Lines(listed) {
		packages.add(strings.Split(strings.TrimSuffix(line, "\n"), "\t"), strings.TrimSpace(cache)+string(filepath.Separator))
	}

	return packages, errors.Join(cacheErr, listErr)
}

// goOutput is the standard output of the go command, or its error with its standard error.
func goOutput(process *exec.Cmd) (string, error) {
	var stderr strings.Builder

	process.Stderr = &stderr
	output, err := process.Output()

	if err != nil {
		return "", fmt.Errorf("%s: %w\n%s", strings.Join(process.Args, " "), err, stderr.String())
	}

	return string(output), nil
}

// add adds a listed package, its fields "false|true", import path, folder and folder of its module: a matched one, or
// one that the build uses outside the module cache.
func (p *projectPackages) add(fields []string, cache string) {
	depOnly, importPath, dir := fields[0] == "true", fields[1], fields[2]

	if !depOnly {
		p.matched[dir], p.root = true, fields[3]

		return
	}

	if !strings.HasPrefix(dir, cache) {
		p.unchecked = append(p.unchecked, importPath+": the build uses this package, which the other steps do not "+
			"check: move it into the packages of the project, or require a published module")
	}
}

// sourceFolders are the folders that hold the Go code of a project: its domains are in internal/, and what they share
// in bootstrap/, so that a folder such as config/ never comes beside them.
var sourceFolders = regexp.MustCompile(`^(?:bootstrap(?:/middleware)?|(?:cmd|database|internal|tests)(?:/.+)?)$`)

// misplaced are the lines of the packages of the project that are in another folder.
func (p projectPackages) misplaced() []string {
	var lines []string

	for _, dir := range slices.Sorted(maps.Keys(p.matched)) {
		folder := filepath.ToSlash(strings.TrimPrefix(strings.TrimPrefix(dir, p.root), string(filepath.Separator)))

		if !sourceFolders.MatchString(folder) {
			lines = append(lines, "./"+folder+": Go code lives in bootstrap/, bootstrap/middleware/, cmd/, database/, "+
				"internal/ or tests/: move this package")
		}
	}

	return lines
}
