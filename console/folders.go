package console

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// leftOutFiles are the lines of the Go files that ./... leaves out and a build can still compile, such as a main
// package that a Dockerfile builds: those under a folder whose name starts with a dot or _, under vendor/, or in a
// module of its own below the project, and a main package under testdata. No step checks them.
func leftOutFiles() ([]string, error) {
	walk := folderWalk{packages: token.NewFileSet()}
	err := filepath.WalkDir(".", walk.visit)

	return walk.found, err
}

// folderWalk collects the Go files of a walk of the project that ./... leaves out.
type folderWalk struct {
	packages *token.FileSet
	found    []string
}

func (w *folderWalk) visit(path string, entry fs.DirEntry, err error) error {
	if err != nil {
		return err
	}

	w.found = append(w.found, w.leftOutLines(path, entry)...)

	return nil
}

// leftOutLines is the line of a Go file that ./... leaves out, none for any other entry.
func (w *folderWalk) leftOutLines(path string, entry fs.DirEntry) []string {
	if !isGoFile(path, entry) || !w.leftOut(path) {
		return nil
	}

	return []string{path + ": ./... leaves this file out, unchecked: move it into a package of the project"}
}

func isGoFile(path string, entry fs.DirEntry) bool {
	return !entry.IsDir() && strings.HasSuffix(path, ".go")
}

// leftOut tells whether ./... leaves the Go file out while a build can still compile it.
func (w *folderWalk) leftOut(path string) bool {
	folders := strings.Split(filepath.Dir(path), string(filepath.Separator))

	return inIgnoredFolder(folders) || slices.Contains(folders, "testdata") && w.isMain(path)
}

// inIgnoredFolder tells whether ./... leaves out a folder of the path, whose packages a build still compiles: by its
// name, or because it holds a module of its own.
func inIgnoredFolder(folders []string) bool {
	return slices.ContainsFunc(folders, ignoredName) || slices.ContainsFunc(prefixes(folders), holdsModule)
}

// ignoredName tells whether ./... leaves out a folder of this name.
func ignoredName(name string) bool {
	return hidden(name) || strings.HasPrefix(name, "_") || name == "vendor"
}

// hidden tells whether the name starts with a dot, and is not the project itself.
func hidden(name string) bool {
	return strings.HasPrefix(name, ".") && name != "."
}

// prefixes are the folders of a path from the outermost: a, a/b, a/b/c.
func prefixes(folders []string) []string {
	paths := make([]string, len(folders))

	for i := range folders {
		paths[i] = filepath.Join(folders[:i+1]...)
	}

	return paths
}

// holdsModule tells whether a folder below the project holds a go.mod.
func holdsModule(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "go.mod"))

	return dir != "." && err == nil
}

// isMain tells whether the file is of a main package, which a build compiles though ./... skips its folder.
func (w *folderWalk) isMain(path string) bool {
	file, err := parser.ParseFile(w.packages, path, nil, parser.PackageClauseOnly)

	return err == nil && file.Name.Name == "main"
}
