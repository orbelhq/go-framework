// Package config reads the settings of the API from the environment and the .env file.
package config

import (
	"bufio"
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Env holds the variables of the .env file. A variable of the process environment wins over the file.
type Env struct {
	file map[string]string
}

// Load reads the .env file of the folder; a missing file is not an error.
func Load(path string) (Env, error) {
	env := Env{file: map[string]string{}}
	file, err := os.OpenInRoot(filepath.Dir(path), filepath.Base(path))

	if errors.Is(err, fs.ErrNotExist) {
		return env, nil
	}

	if err != nil {
		return env, err
	}

	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		name, value, found := strings.Cut(line, "=")

		if found && !strings.HasPrefix(line, "#") {
			env.file[strings.TrimSpace(name)] = unquote(strings.TrimSpace(value))
		}
	}

	return env, scanner.Err()
}

// Get returns the variable, or the fallback when it is missing or empty.
func (e Env) Get(name, fallback string) string {
	if value, ok := os.LookupEnv(name); ok {
		return cmp.Or(value, fallback)
	}

	return cmp.Or(e.file[name], fallback)
}

// Bool is true for "true", "1", "yes" or "on".
func (e Env) Bool(name string) bool {
	switch strings.ToLower(e.Get(name, "")) {
	case "true", "1", "yes", "on":
		return true
	}

	return false
}

// Int returns the variable as an integer, or the fallback when it is missing. It panics on a value that is not
// an integer, as a wrong setting must stop the API when it starts.
func (e Env) Int(name string, fallback int) int {
	value := e.Get(name, "")

	if value == "" {
		return fallback
	}

	number, err := strconv.Atoi(value)

	if err != nil {
		panic("orbel: " + name + " must be an integer, not " + strconv.Quote(value))
	}

	return number
}

func unquote(value string) string {
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		return value[1 : len(value)-1]
	}

	return value
}
