package console_test

import (
	"os"
	"testing"
)

func TestAIInstallCopiesTheSkills(t *testing.T) {
	emptyFolder(t)
	command("ai install").fails(t, 1, "no .ai/skills folder in the project: ")
	file(t, ".ai/skills/orbel-endpoint/SKILL.md", "# Endpoint\n")
	command("ai install").passes(t, "Installed 2 skill files")
	command("ai install --json").passes(t,
		`^{"files":[".claude/skills/orbel-endpoint/SKILL.md",".agents/skills/orbel-endpoint/SKILL.md"]}`+"\n$")

	if content := read(t, ".agents/skills/orbel-endpoint/SKILL.md"); content != "# Endpoint\n" {
		t.Errorf("skill copied = %q", content)
	}
}

func TestAIInstallReportsASkillItCannotRead(t *testing.T) {
	emptyFolder(t)
	file(t, ".ai/skills/orbel-endpoint/SKILL.md", "# Endpoint\n")

	// A link that leaves the skills folder: the folder refuses to read through it.
	if err := os.Symlink("../../../go.mod", ".ai/skills/orbel-endpoint/notes.md"); err != nil {
		t.Fatal(err)
	}

	command("ai install").fails(t, 1, "notes.md")
}

func TestAIInstallReportsATargetItCannotWrite(t *testing.T) {
	emptyFolder(t)
	file(t, ".ai/skills/orbel-endpoint/SKILL.md", "# Endpoint\n")
	file(t, ".claude", "")
	command("ai install").fails(t, 1, ".claude")
}
