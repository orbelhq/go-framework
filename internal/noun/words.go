// Package noun turns the name of a model into the name of its table and back: category and categories.
package noun

import "strings"

// plainEndings are the endings that take es in the plural.
var plainEndings = []string{"s", "x", "z", "ch", "sh"}

// Plural is the English plural of a word in lowercase: user gives users, category categories, address addresses,
// day days. A word that ends in s, x, z, ch or sh takes es; a y after a consonant becomes ies.
func Plural(word string) string {
	for _, end := range plainEndings {
		if strings.HasSuffix(word, end) {
			return word + "es"
		}
	}

	if stem, ok := strings.CutSuffix(word, "y"); ok && stem != "" && !strings.ContainsAny(stem[len(stem)-1:], "aeiou") {
		return stem + "ies"
	}

	return word + "s"
}

// Singular is the word of which plural is the plural: categories gives category, addresses address, users user.
func Singular(plural string) string {
	if stem, ok := strings.CutSuffix(plural, "ies"); ok && stem != "" {
		return stem + "y"
	}

	if stem, ok := strings.CutSuffix(plural, "es"); ok && Plural(stem) == plural {
		return stem
	}

	return strings.TrimSuffix(plural, "s")
}

// IsSnake tells whether the name is in snake_case, as a table, a column or a folder name: a lowercase letter, then
// lowercase letters, digits and underscores.
func IsSnake(name string) bool {
	if name == "" || name[0] < 'a' || name[0] > 'z' {
		return false
	}

	for _, c := range []byte(name) {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '_' {
			return false
		}
	}

	return true
}
