// Package noun turns the name of a model into the name of its table and back: category and categories.
package noun

import (
	"slices"
	"strings"
)

// plainEndings are the endings that take es in the plural.
var plainEndings = []string{"s", "x", "z", "ch", "sh"}

// lowercase are the letters that start a snake_case name, snakeCase those that follow.
const (
	lowercase = "abcdefghijklmnopqrstuvwxyz"
	snakeCase = lowercase + "0123456789_"
)

// Plural is the English plural of a word in lowercase: user gives users, category categories, address addresses,
// day days. A word that ends in s, x, z, ch or sh takes es; a y after a consonant becomes ies.
func Plural(word string) string {
	if slices.ContainsFunc(plainEndings, func(end string) bool { return strings.HasSuffix(word, end) }) {
		return word + "es"
	}

	if stem, ok := consonantY(word); ok {
		return stem + "ies"
	}

	return word + "s"
}

// consonantY is the word without its final y, when a consonant comes before it: category gives categor.
func consonantY(word string) (string, bool) {
	stem, ok := strings.CutSuffix(word, "y")

	return stem, ok && stem != "" && !strings.ContainsAny(stem[len(stem)-1:], "aeiou")
}

// Singular is the word of which plural is the plural: categories gives category, addresses address, users user.
func Singular(plural string) string {
	if stem, ok := strings.CutSuffix(plural, "ies"); ok && stem != "" {
		return stem + "y"
	}

	return withoutS(plural)
}

// withoutS is the singular of a plural in es or s: addresses gives address, users user.
func withoutS(plural string) string {
	if stem, ok := strings.CutSuffix(plural, "es"); ok && Plural(stem) == plural {
		return stem
	}

	return strings.TrimSuffix(plural, "s")
}

// IsSnake tells whether the name is in snake_case, as a table, a column or a folder name: a lowercase letter, then
// lowercase letters, digits and underscores.
func IsSnake(name string) bool {
	return name != "" && strings.IndexByte(lowercase, name[0]) >= 0 && strings.Trim(name, snakeCase) == ""
}
