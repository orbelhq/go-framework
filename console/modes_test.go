package console_test

import (
	"io/fs"
	"os"
	"testing"
)

// generated is a command that writes sources in a new project, and the folders and files it creates.
type generated struct {
	name    string
	run     func(t *testing.T)
	folders []string
	files   []string
}

func TestTheCommandsCreateSourcesWithTheModesOfAnEditor(t *testing.T) {
	for _, command := range []generated{
		{name: "make migration", run: makeMigration, folders: []string{"database/migrations"},
			files: []string{"database/migrations/0001_create_posts.sql"}},
		{name: "make api", run: apiProject, folders: []string{"internal/products/interfaces"},
			files: []string{"internal/products/application/params.go", "internal/products/interfaces/routes.go"}},
		{name: "make resource", run: makeResource, folders: []string{"internal/tags/interfaces"},
			files: []string{"internal/tags/domain/tag.go"}},
		{name: "version new", run: newVersion, files: []string{"routes/v2.go"}},
		{name: "ai install", run: aiInstall, folders: []string{".claude/skills/orbel-endpoint"},
			files: []string{".claude/skills/orbel-endpoint/SKILL.md"}},
		{name: "openapi -output", run: writeOpenAPI, files: []string{"openapi.json"}},
	} {
		t.Run(command.name, command.hasEditorModes)
	}
}

// hasEditorModes runs the command and compares the modes of what it created with those of a folder and a file
// that a developer creates.
func (command generated) hasEditorModes(t *testing.T) {
	command.run(t)

	root := projectRoot(t)
	folder, file := editorModes(t, root)

	for _, name := range command.folders {
		wantMode(t, root, name, folder)
	}

	for _, name := range command.files {
		wantMode(t, root, name, file)
	}
}

func makeMigration(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	expect(t, []string{"make", "migration", "create_posts"}, nil, 0)
}

func makeResource(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	project(t)
	expect(t, []string{"make", "resource", "Tag", "name:string"}, nil, 0)
}

func newVersion(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	project(t)
	file(t, "routes/v1.go", "package routes\n\nfunc V1(r *orbel.Router, app *orbel.App) {\n}\n")
	expect(t, []string{"version", "new"}, nil, 0)
}

func aiInstall(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	file(t, ".ai/skills/orbel-endpoint/SKILL.md", "# Endpoint\n")
	expect(t, []string{"ai", "install"}, nil, 0)
}

func writeOpenAPI(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	expect(t, []string{"openapi", "-output=openapi.json"}, nil, 0)
}

// projectRoot is the current folder, as a root closed at the end of the test.
func projectRoot(t *testing.T) *os.Root {
	t.Helper()

	root, err := os.OpenRoot(".")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = root.Close() })

	return root
}

// editorModes are the modes of a folder and a file created with the modes that an editor asks for, 0777 and 0666
// less the umask. A umask that leaves 0600 to a file or 0750 to a folder, the old modes, would prove nothing.
func editorModes(t *testing.T, root *os.Root) (folder, file fs.FileMode) {
	t.Helper()
	createEditorFile(t, root)

	folder, file = modeOf(t, root, "editor"), modeOf(t, root, "editor/file")
	if file == 0o600 || folder == 0o750 {
		t.Fatal("the umask leaves 0600 to a new file: run the tests with a umask such as 022")
	}

	return folder, file
}

// createEditorFile creates editor/file in the root, with the modes that an editor asks for.
func createEditorFile(t *testing.T, root *os.Root) {
	t.Helper()

	if err := root.Mkdir("editor", 0o777); err != nil {
		t.Fatal(err)
	}

	if err := root.WriteFile("editor/file", nil, 0o666); err != nil {
		t.Fatal(err)
	}
}

// wantMode fails the test unless the file of the root has the mode.
func wantMode(t *testing.T, root *os.Root, name string, mode fs.FileMode) {
	t.Helper()

	if got := modeOf(t, root, name); got != mode {
		t.Errorf("mode of %s = %v, want %v", name, got, mode)
	}
}

// modeOf is the permission bits of a file of the root.
func modeOf(t *testing.T, root *os.Root, name string) fs.FileMode {
	t.Helper()

	info, err := root.Stat(name)
	if err != nil {
		t.Fatal(err)
	}

	return info.Mode().Perm()
}
