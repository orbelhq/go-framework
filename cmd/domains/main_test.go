package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// project is a folder with a go.mod, a domain that no longer compiles and bootstrap/.
func project(t *testing.T) string {
	t.Helper()

	folder := t.TempDir()
	for name, code := range map[string]string{
		"go.mod": "module shop\n", "bootstrap/app.go": "package bootstrap\n",
		"internal/users/routes.go": "package users\n\nimport \"shop/internal/gone\"\n\nfunc Routes() {}\n",
	} {
		file := filepath.Join(folder, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(file, []byte(code), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return folder
}

func TestTheCommandWritesTheFileOfAProjectThatDoesNotCompile(t *testing.T) {
	folder := project(t)
	t.Chdir(filepath.Join(folder, "bootstrap"))

	var errs bytes.Buffer
	if code := run([]string{".."}, &errs); code != 0 {
		t.Fatalf("run() = %d with %s", code, &errs)
	}

	written, err := os.ReadFile("domains_gen.go")
	if err != nil || !strings.Contains(string(written), `"users": {1: users.Routes},`) {
		t.Errorf("the file is %s, with %v", written, err)
	}
}

func TestTheCommandNamesWhatItCannotRead(t *testing.T) {
	t.Chdir(t.TempDir())

	for want, args := range map[string][]string{"orbel: openat go.mod": nil, "orbel: open gone": {"gone"}} {
		var errs bytes.Buffer
		if code := run(args, &errs); code != 1 || !strings.HasPrefix(errs.String(), want) {
			t.Errorf("run(%q) = %d with %s, want 1 with %s", args, code, &errs, want)
		}
	}
}

// The code of main is the one of run: in a test, os.Exit(0) is a panic.
func TestTheProgramExitsWithTheCodeOfTheCommand(t *testing.T) {
	folder, args := project(t), os.Args
	os.Args = []string{"domains", folder}

	defer func() {
		os.Args = args

		if recover() == nil {
			t.Error("main() did not exit with 0")
		}
	}()

	main()
}
