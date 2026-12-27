// Command domains writes bootstrap/domains_gen.go, the domains that the API of a project serves: go generate ./... runs
// it. It reads the source of the project, so it repairs one that no longer compiles once a domain is deleted.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/orbelhq/go-framework/v3/internal/domains"
)

func main() { os.Exit(run(os.Args[1:], os.Stderr)) }

// run writes the file in the project of the folder given, or of the current one, and returns the exit code.
func run(args []string, errs io.Writer) int {
	folder := "."
	if len(args) > 0 {
		folder = args[0]
	}

	if err := generate(folder); err != nil {
		_, _ = fmt.Fprintln(errs, "orbel:", err)

		return 1
	}

	return 0
}

// generate writes the file in the project of the folder.
func generate(folder string) error {
	project, err := os.OpenRoot(folder)
	if err != nil {
		return err
	}

	defer func() { _ = project.Close() }()

	code, err := domains.Code(project.FS())
	if err != nil {
		return err
	}

	return project.WriteFile(domains.File, code, 0o666)
}
