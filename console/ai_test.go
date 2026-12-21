package console_test

import (
	"os"
	"strings"
	"testing"
)

func TestAIInstallCopiesTheSkills(t *testing.T) {
	t.Chdir(t.TempDir())

	if out, code := run(t, []string{"ai", "install"}, nil); code != 1 ||
		!strings.HasPrefix(out, "no .ai/skills folder in the project: ") {
		t.Errorf("without skills = %d %s", code, out)
	}

	file(t, ".ai/skills/orbel-endpoint/SKILL.md", "# Endpoint\n")

	if out, code := run(t, []string{"ai", "install"}, nil); code != 0 ||
		!strings.HasPrefix(out, "Installed 2 skill files") {
		t.Errorf("ai install = %d %s", code, out)
	}

	out, _ := run(t, []string{"ai", "install", "-json"}, nil)
	want := `{"files":[".claude/skills/orbel-endpoint/SKILL.md",".agents/skills/orbel-endpoint/SKILL.md"]}` + "\n"

	if content := read(t, ".agents/skills/orbel-endpoint/SKILL.md"); out != want || content != "# Endpoint\n" {
		t.Errorf("ai install -json = %s, %q", out, content)
	}
}

func TestAIInstallReportsASkillItCannotRead(t *testing.T) {
	t.Chdir(t.TempDir())
	file(t, ".ai/skills/orbel-endpoint/SKILL.md", "# Endpoint\n")

	// A link that leaves the skills folder: the folder refuses to read through it.
	if err := os.Symlink("../../../go.mod", ".ai/skills/orbel-endpoint/notes.md"); err != nil {
		t.Fatal(err)
	}

	if out, code := run(t, []string{"ai", "install"}, nil); code != 1 || !strings.Contains(out, "notes.md") {
		t.Errorf("ai install with a link outside = %d %s", code, out)
	}
}
