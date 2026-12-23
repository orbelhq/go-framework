package validation

import (
	"maps"
	"mime/multipart"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// IsText tells whether the text is UTF-8 without a NUL character: PostgreSQL refuses to store any other, and MySQL
// one that is not UTF-8.
func IsText(text string) bool {
	return utf8.ValidString(text) && !strings.ContainsRune(text, 0)
}

// halfCharacter is an escape \ud800 to \udfff, and escaped what JSON writes after a \ besides one of them alone.
var (
	halfCharacter = regexp.MustCompile(`\\u[dD][89a-fA-F]`)
	escaped       = regexp.MustCompile(`\\u[dD][89abAB][0-9a-fA-F]{2}\\u[dD][c-fC-F][0-9a-fA-F]{2}|\\[^u]`)
)

// IsJSONText tells whether a JSON document holds only characters: encoding/json silently replaces bytes that are not
// UTF-8, and half of a character such as "\ud800".
func IsJSONText(content []byte) bool {
	if !utf8.Valid(content) {
		return false
	}

	return !halfCharacter.Match(content) || !halfCharacter.Match(escaped.ReplaceAll(content, []byte(" ")))
}

// holdsCleanText tells whether every text of the value is IsText: the value itself, the elements of a list, the keys
// and values of an object, the name of an uploaded file.
func holdsCleanText(value any) bool {
	if text, ok := textOf(value); ok {
		return IsText(text)
	}

	if list, ok := value.([]any); ok {
		return !slices.ContainsFunc(list, func(element any) bool { return !holdsCleanText(element) })
	}

	return cleanObject(value)
}

// isClean tells whether the value holds clean text. The elements of a list, the values of a map and the fields of a
// struct are fields of their own: here, only the keys of a map count.
func (f Field) isClean(value any) bool {
	switch f.Kind {
	case Any:
		return holdsCleanText(value)
	case Array:
		return true
	case Object:
		return f.Fields != nil || cleanKeys(value)
	}

	text, _ := textOf(value)

	return IsText(text)
}

// cleanKeys tells whether every key of an object is clean text.
func cleanKeys(value any) bool {
	object, _ := value.(map[string]any)

	return !slices.ContainsFunc(slices.Collect(maps.Keys(object)), func(key string) bool { return !IsText(key) })
}

// textOf is the text of a value that is one, or the name of an uploaded file.
func textOf(value any) (string, bool) {
	switch value := value.(type) {
	case string:
		return value, true
	case *multipart.FileHeader:
		return value.Filename, true
	}

	return "", false
}

// cleanObject tells whether every key and value of an object holds clean text; any other value holds none.
func cleanObject(value any) bool {
	object, _ := value.(map[string]any)

	return cleanKeys(value) && holdsCleanText(slices.Collect(maps.Values(object)))
}

// textMessage is the message of a value that holds text that is not UTF-8 or that holds a NUL character.
func textMessage(value any) string {
	switch value.(type) {
	case string:
		return "must be UTF-8 text without a NUL character"
	case *multipart.FileHeader:
		return "must have a name of UTF-8 text without a NUL character"
	}

	return "must hold only UTF-8 text without a NUL character"
}
