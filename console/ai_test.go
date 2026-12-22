package console_test

import (
	"os"
	"testing"
)

func TestAIInstallCopiesTheSkills(t *testing.T) {
	t.Chdir(t.TempDir())
	expect(t, []string{"ai", "install"}, nil, 1, "^no .ai/skills folder in the project: ")
	file(t, ".ai/skills/orbel-endpoint/SKILL.md", "# Endpoint\n")
	expect(t, []string{"ai", "install"}, nil, 0, "^Installed 2 skill files")
	expectOutput(t, []string{"ai", "install", "-json"}, 0,
		`{"files":[".claude/skills/orbel-endpoint/SKILL.md",".agents/skills/orbel-endpoint/SKILL.md"]}`+"\n")

	if content := read(t, ".agents/skills/orbel-endpoint/SKILL.md"); content != "# Endpoint\n" {
		t.Errorf("skill copied = %q", content)
	}
}

func TestAIInstallReportsASkillItCannotRead(t *testing.T) {
	t.Chdir(t.TempDir())
	file(t, ".ai/skills/orbel-endpoint/SKILL.md", "# Endpoint\n")

	// A link that leaves the skills folder: the folder refuses to read through it.
	if err := os.Symlink("../../../go.mod", ".ai/skills/orbel-endpoint/notes.md"); err != nil {
		t.Fatal(err)
	}

	expect(t, []string{"ai", "install"}, nil, 1, "notes.md")
}
