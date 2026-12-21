package console

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"strings"
)

// skillTargets are the folders where the agents read the skills of .ai/skills.
var skillTargets = []string{".claude/skills", ".agents/skills"}

// installed is the result of orbel ai install.
type installed struct {
	Files []string `json:"files"`
}

func (i installed) text() string {
	return lines(fmt.Sprintf("Installed %d skill files in %s.", len(i.Files), strings.Join(skillTargets, " and ")))
}

func runAIInstall(_ context.Context, c *cli) (result, error) {
	files, err := c.project.installSkills(".ai/skills")
	if err != nil {
		return nil, err
	}

	return installed{Files: files}, nil
}

// installSkills copies every file of source to each target, replacing the older copies.
func (p project) installSkills(source string) ([]string, error) {
	folder, err := p.root.OpenRoot(source)
	if err != nil {
		return nil, fmt.Errorf("no %s folder in the project: %w", source, err)
	}

	defer func() { _ = folder.Close() }()

	skills := folder.FS()
	files := []string{}

	for _, target := range skillTargets {
		err := fs.WalkDir(skills, ".", func(name string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}

			file := path.Join(target, name)
			files = append(files, file)

			return p.copySkill(skills, name, file)
		})

		if err != nil {
			return files, err
		}
	}

	return files, nil
}

func (p project) copySkill(skills fs.FS, name, file string) error {
	content, err := fs.ReadFile(skills, name)
	if err != nil {
		return err
	}

	if err := p.root.MkdirAll(path.Dir(file), 0o750); err != nil {
		return err
	}

	return p.root.WriteFile(file, content, 0o600)
}
