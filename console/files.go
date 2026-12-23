package console

import (
	"cmp"
	"errors"
	"fmt"
	"go/format"
	"path"
	"slices"
	"strings"
)

// formatted are the files with their code as gofmt writes it.
func formatted(files []change) ([]change, error) {
	written := make([]change, len(files))
	errs := make([]error, len(files))

	for i, file := range files {
		written[i], errs[i] = file.formatted()
	}

	return written, cmp.Or(errs...)
}

func (c change) formatted() (change, error) {
	code, err := format.Source(c.code)
	if err != nil {
		return change{}, fmt.Errorf("%s: %w", c.file, err)
	}

	return change{file: c.file, code: code}, nil
}

// write writes each file, in the folder that it makes, up to the first that fails.
func (p project) write(files []change) error {
	var err error

	for i := 0; err == nil && i < len(files); i++ {
		err = errors.Join(
			p.root.MkdirAll(path.Dir(files[i].file), sourceFolder),
			p.root.WriteFile(files[i].file, files[i].code, sourceFile),
		)
	}

	return err
}

// exists tells whether the file, folder or link is in the project.
func (p project) exists(file string) bool {
	_, err := p.root.Lstat(file)

	return err == nil
}

// present is the first of the files that the project has already, "" when it has none.
func (p project) present(files ...string) string {
	i := slices.IndexFunc(files, p.exists)
	if i < 0 {
		return ""
	}

	return files[i]
}

// module is the path of the Go module of the project, read from its go.mod.
func (p project) module() (string, error) {
	content, err := p.root.ReadFile("go.mod")
	if err != nil {
		return "", err
	}

	for line := range strings.Lines(string(content)) {
		if name, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			name, _, _ = strings.Cut(name, "//")

			return strings.Trim(strings.TrimSpace(name), `"`), nil
		}
	}

	return "", errors.New("go.mod names no module")
}
