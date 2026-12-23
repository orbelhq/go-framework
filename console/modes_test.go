package console_test

import (
	"io/fs"
	"os"
	"testing"
)

// The commands create the sources of a project with the modes that an editor asks for: the umask of the developer
// decides.
func TestTheCommandsCreateSourcesWithTheModesOfAnEditor(t *testing.T) {
	inShop(t, one)
	file(t, ".ai/skills/orbel-endpoint/SKILL.md", "# Endpoint\n")
	command("make resource Tag name:string").passes(t)
	command("ai install").passes(t)
	command("openapi --output=openapi.json").passes(t)

	root := projectRoot(t)
	folder, file := editorModes(t, root)

	for name, want := range map[string]fs.FileMode{
		"internal/tags": folder, "tests/feature/tags": folder, "database/migrations": folder,
		".claude/skills/orbel-endpoint": folder, "internal/tags/tag.go": file, "openapi.json": file,
		"database/migrations/0001_create_tags.sql": file, ".claude/skills/orbel-endpoint/SKILL.md": file,
	} {
		if got := modeOf(t, root, name); got != want {
			t.Errorf("mode of %s = %v, want %v", name, got, want)
		}
	}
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

// modeOf is the permission bits of a file of the root.
func modeOf(t *testing.T, root *os.Root, name string) fs.FileMode {
	t.Helper()

	info, err := root.Stat(name)
	if err != nil {
		t.Fatal(err)
	}

	return info.Mode().Perm()
}
