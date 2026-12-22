package console

import (
	"context"
	"errors"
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

	return p.installFrom(folder.FS())
}

// installFrom copies every file of the skills that it can read to each target, and returns why it could not read
// or copy the others.
func (p project) installFrom(skills fs.FS) ([]string, error) {
	names, walkErr := skillNamesIn(skills)
	files, copyErr := p.copySkills(skills, skillCopies(names))

	return files, errors.Join(walkErr, copyErr)
}

// skillNamesIn are the files of the skills, in the order of fs.WalkDir.
func skillNamesIn(skills fs.FS) (skillNames, error) {
	var names skillNames

	err := fs.WalkDir(skills, ".", names.add)

	return names, err
}

// skillNames are the files of the skills, as fs.WalkDir finds them.
type skillNames []string

// add keeps the name of a file; fs.WalkDir calls it for each entry.
func (n *skillNames) add(name string, entry fs.DirEntry, err error) error {
	if err == nil && !entry.IsDir() {
		*n = append(*n, name)
	}

	return err
}

// skillCopy is a file of the skills and the file of a target that receives it.
type skillCopy struct {
	name string
	file string
}

// skillCopies are the copies of the files to every target, target after target.
func skillCopies(names []string) []skillCopy {
	copies := make([]skillCopy, 0, len(names)*len(skillTargets))

	for _, target := range skillTargets {
		copies = append(copies, copiesTo(target, names)...)
	}

	return copies
}

// copiesTo are the copies of the files to one target.
func copiesTo(target string, names []string) []skillCopy {
	copies := make([]skillCopy, len(names))

	for i, name := range names {
		copies[i] = skillCopy{name: name, file: path.Join(target, name)}
	}

	return copies
}

// copySkills makes the copies until one fails and returns the files it wrote or tried to write.
func (p project) copySkills(skills fs.FS, copies []skillCopy) ([]string, error) {
	files := []string{}

	var err error

	for i := 0; i < len(copies) && err == nil; i++ {
		files = append(files, copies[i].file)
		err = p.copySkill(skills, copies[i].name, copies[i].file)
	}

	return files, err
}

func (p project) copySkill(skills fs.FS, name, file string) error {
	content, err := fs.ReadFile(skills, name)
	if err != nil {
		return err
	}

	if err := p.root.MkdirAll(path.Dir(file), sourceFolder); err != nil {
		return err
	}

	return p.root.WriteFile(file, content, sourceFile)
}
