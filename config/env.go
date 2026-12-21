// Package config reads the settings of the API from the environment and the .env file.
package config

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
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

// Load reads the .env file at path; a missing file is not an error.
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

// Bool returns the variable as a boolean, or the fallback when it is missing, and an error for a value that is not
// one of true, false, 1, 0, yes, no, on, off (in any case).
func (e Env) Bool(name string, fallback bool) (bool, error) {
	value := e.Get(name, "")

	switch strings.ToLower(value) {
	case "":
		return fallback, nil
	case "true", "1", "yes", "on":
		return true, nil
	case "false", "0", "no", "off":
		return false, nil
	}

	return fallback, fmt.Errorf("config: %s must be true or false, not %q", name, value)
}

// Int returns the variable as an integer, or the fallback when it is missing, and an error for a value that is
// not an integer.
func (e Env) Int(name string, fallback int) (int, error) {
	value := e.Get(name, "")
	if value == "" {
		return fallback, nil
	}

	number, err := strconv.Atoi(value)
	if err != nil {
		return fallback, fmt.Errorf("config: %s must be an integer, not %q", name, value)
	}

	return number, nil
}

func unquote(value string) string {
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		return value[1 : len(value)-1]
	}

	return value
}
