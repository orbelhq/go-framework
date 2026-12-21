// Package config reads the settings of the API from the environment and the .env file.
package config

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"io"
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

// booleans are the values of a boolean variable, in lower case.
var booleans = map[string]bool{
	"true": true, "1": true, "yes": true, "on": true, "false": false, "0": false, "no": false, "off": false,
}

// Load reads the .env file at path; a missing file is not an error.
func Load(path string) (Env, error) {
	file, err := os.OpenInRoot(filepath.Dir(path), filepath.Base(path))
	if err != nil {
		return Env{file: map[string]string{}}, ignoreMissing(err)
	}

	defer func() { _ = file.Close() }()

	return parse(file)
}

// ignoreMissing is the error, nil for a file that does not exist.
func ignoreMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return err
}

// parse reads the NAME=value lines of a .env file; a line that starts with # is a comment.
func parse(file io.Reader) (Env, error) {
	env := Env{file: map[string]string{}}
	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		env.addLine(scanner.Text())
	}

	return env, scanner.Err()
}

// addLine keeps the variable of a line, unless it is a comment or has no =.
func (e Env) addLine(text string) {
	line := strings.TrimSpace(text)
	name, value, found := strings.Cut(line, "=")

	if found && !strings.HasPrefix(line, "#") {
		e.file[strings.TrimSpace(name)] = unquote(strings.TrimSpace(value))
	}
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
	if value == "" {
		return fallback, nil
	}

	boolean, known := booleans[strings.ToLower(value)]
	if !known {
		return fallback, fmt.Errorf("config: %s must be true or false, not %q", name, value)
	}

	return boolean, nil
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

// unquote is the value without the quotes around it, "a b" or 'a b'.
func unquote(value string) string {
	if !isQuoted(value) {
		return value
	}

	return value[1 : len(value)-1]
}

// isQuoted tells whether the value starts and ends with the same double or single quote.
func isQuoted(value string) bool {
	return len(value) >= 2 && strings.ContainsRune(`"'`, rune(value[0])) && value[len(value)-1] == value[0]
}
