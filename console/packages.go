package console

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// uncheckedPackages are the lines of the packages that the build of the project, tests included, uses and that the
// steps of ./... do not check: a package of the project that ./... leaves out (testdata, a folder whose name starts
// with a dot or _, vendor/, an ignore of go.mod), a module replaced by a folder, another module of a workspace. Only
// the standard library and the module cache, whose checksums go verifies, are outside the project.
func uncheckedPackages(ctx context.Context) ([]string, error) {
	cache, cacheErr := goOutput(exec.CommandContext(ctx, "go", "env", "GOMODCACHE"))
	listed, listErr := goOutput(exec.CommandContext(ctx, "go", "list", "-deps", "-test", "-f",
		`{{if and .DepOnly (not .Standard)}}{{.ImportPath}}{{"\t"}}{{.Dir}}{{"\n"}}{{end}}`, "./..."))

	return outsideCache(listed, strings.TrimSpace(cache)+string(filepath.Separator)), errors.Join(cacheErr, listErr)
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

// outsideCache are the lines of the listed packages, an import path and a folder each, whose folder is not in the
// module cache.
func outsideCache(listed, cache string) []string {
	var found []string

	for line := range strings.Lines(listed) {
		found = append(found, uncheckedLine(strings.TrimSpace(line), cache)...)
	}

	return found
}

// uncheckedLine is the line of a listed package whose folder is not in the module cache, none otherwise.
func uncheckedLine(listed, cache string) []string {
	importPath, dir, _ := strings.Cut(listed, "\t")
	if strings.HasPrefix(dir, cache) {
		return nil
	}

	return []string{importPath + ": the build uses this package, which the other steps do not check: move it " +
		"into the packages of the project, or require a published module"}
}
