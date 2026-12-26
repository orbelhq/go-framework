package console

import (
	"cmp"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// leftOutMains are the lines of the Go files of main packages whose folder ./... does not match, given the folders
// that it matches: a build still compiles them, as a Dockerfile does, while no step checks them. The walk starts at the
// path of the folder, as macOS still reads a working folder that was removed, as an empty one.
func leftOutMains(matched map[string]bool) ([]string, error) {
	root, err := os.Getwd()
	walk := folderWalk{root: root, matched: matched, files: token.NewFileSet()}
	walkErr := fs.WalkDir(os.DirFS(root), ".", walk.visit)

	return walk.found, cmp.Or(err, walkErr)
}

// folderWalk collects the Go files of main packages that a walk of the project finds outside the folders that ./...
// matches.
type folderWalk struct {
	root    string
	matched map[string]bool
	files   *token.FileSet
	found   []string
}

func (w *folderWalk) visit(path string, entry fs.DirEntry, err error) error {
	if err != nil {
		return err
	}

	w.found = append(w.found, w.leftOutLines(path, entry)...)

	return nil
}

// leftOutLines is the line of a Go file of a main package that ./... leaves out, none for any other entry.
func (w *folderWalk) leftOutLines(path string, entry fs.DirEntry) []string {
	if !isGoFile(path, entry) || !w.leftOut(path) {
		return nil
	}

	return []string{path + ": ./... leaves this file out, unchecked: move it into a package of the project"}
}

func isGoFile(path string, entry fs.DirEntry) bool {
	return !entry.IsDir() && strings.HasSuffix(path, ".go")
}

// leftOut tells whether the Go file is of a main package in a folder that ./... does not match.
func (w *folderWalk) leftOut(path string) bool {
	return !w.matched[filepath.Join(w.root, filepath.Dir(path))] && w.isMain(path)
}

// isMain tells whether the file is of a main package: a file that cannot be read is no package at all.
func (w *folderWalk) isMain(path string) bool {
	file, err := parser.ParseFile(w.files, path, nil, parser.PackageClauseOnly)

	return err == nil && file.Name.Name == "main"
}
