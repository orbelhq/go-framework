package validation

import (
	"mime/multipart"
	"slices"
	"strings"
	"unicode/utf8"
)

// IsText tells whether the text is UTF-8 without a NUL character: PostgreSQL refuses to store any other, and MySQL
// one that is not UTF-8.
func IsText(text string) bool {
	return utf8.ValidString(text) && !strings.ContainsRune(text, 0)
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
	clean := true

	for key, field := range object {
		clean = clean && cleanEntry(key, field)
	}

	return clean
}

// cleanEntry tells whether the key and the value of an entry of an object hold clean text.
func cleanEntry(key string, value any) bool {
	return IsText(key) && holdsCleanText(value)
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
