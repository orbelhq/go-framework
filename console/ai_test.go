package console_test

import (
	"os"
	"strings"
	"testing"
)

func TestAIInstallCopiesTheSkills(t *testing.T) {
	t.Chdir(t.TempDir())

	if out, code := run(t, []string{"ai", "install"}, nil); code != 1 || out != "no .ai/skills folder in the project\n" {
		t.Errorf("without skills = %d %s", code, out)
	}

	if err := os.MkdirAll(".ai/skills/orbel-endpoint", 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(".ai/skills/orbel-endpoint/SKILL.md", []byte("# Endpoint\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if out, code := run(t, []string{"ai", "install"}, nil); code != 0 || !strings.HasPrefix(out, "Installed 2 skill files") {
		t.Errorf("ai:install = %d %s", code, out)
	}

	out, _ := run(t, []string{"ai", "install", "-json"}, nil)
	want := `{"files":[".claude/skills/orbel-endpoint/SKILL.md",".agents/skills/orbel-endpoint/SKILL.md"]}` + "\n"

	if content, err := os.ReadFile(".agents/skills/orbel-endpoint/SKILL.md"); out != want || err != nil || string(content) != "# Endpoint\n" {
		t.Errorf("ai:install --json = %s, %q, %v", out, content, err)
	}
}
