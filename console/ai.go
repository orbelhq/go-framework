package console

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"strings"
)

// skillTargets are the folders where the agents read the skills of .ai/skills.
var skillTargets = []string{".claude/skills", ".agents/skills"}

func runAIInstall(_ context.Context, c *Console) int {
	files, err := installSkills(".ai/skills")

	if err != nil {
		c.line("%v", err)

		return 1
	}

	if c.json {
		return c.print(map[string][]string{"files": files})
	}

	c.line("Installed %d skill files in %s.", len(files), strings.Join(skillTargets, " and "))

	return 0
}

// installSkills copies every file of source to each target, replacing the older copies.
func installSkills(source string) ([]string, error) {
	if info, err := os.Stat(source); err != nil || !info.IsDir() {
		return nil, errors.New("no .ai/skills folder in the project")
	}

	skills := os.DirFS(source)
	files := []string{}

	for _, target := range skillTargets {
		err := fs.WalkDir(skills, ".", func(name string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}

			file := path.Join(target, name)
			files = append(files, file)

			return copySkill(skills, name, file)
		})

		if err != nil {
			return files, err
		}
	}

	return files, nil
}

func copySkill(skills fs.FS, name, file string) error {
	content, err := fs.ReadFile(skills, name)

	if err == nil {
		err = os.MkdirAll(path.Dir(file), 0o750)
	}

	if err == nil {
		err = os.WriteFile(file, content, 0o600)
	}

	return err
}
