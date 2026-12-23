package console

import (
	"fmt"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/v3/internal/noun"
	"github.com/orbelhq/go-framework/v3/internal/strictlint"
)

// longestModel is the length of the longest name of a model, in snake_case: every line of its code then holds in 120
// columns.
const longestModel = 24

var (
	modelName = regexp.MustCompile(`^([A-Z][a-z0-9]+)+$`)
	modelWord = regexp.MustCompile(`[A-Z][a-z0-9]+`)
	fieldName = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
	// initialisms are the words that Go writes in capitals.
	initialisms = []string{"api", "html", "http", "id", "ip", "json", "sql", "uid", "uri", "url", "uuid"}
	// takenModels are the types of the package of a domain, and Seed, whose package seeds is the one of the rows.
	takenModels = []string{
		"CreateParams", "Handler", "ListParams", "Response", "Seed", "Service", "ShowParams", "UpdateParams",
	}
	// takenVariables are the names that a method of a domain has already.
	takenVariables = []string{"context", "err", "in", "nullable", "orbel", "store", "time"}
)

// names are the names that the code of a resource takes from the name of its model: ProductLine.
type names struct {
	// Model is the type of one: ProductLine.
	Model string
	// Variable holds one: productLine.
	Variable string
	// File is the name of the file of the model, without its extension: product_line.
	File string
	// Package is the package of the domain, and its folder: productlines.
	Package string
	// Path is the path of the resource in a URL: product-lines.
	Path string
	// Table is product_lines.
	Table string
	// One and Many name it in a sentence: a product line, product lines.
	One, Many string
}

// namesOf are the names of a resource, or why no code can bear the name of its model.
func namesOf(model string) (names, error) {
	words := modelWord.FindAllString(model, -1)
	file := strings.ToLower(strings.Join(words, "_"))

	if !modelName.MatchString(model) || len(file) > longestModel {
		return names{}, fmt.Errorf("%q is no name of a model: write it as Product or ProductLine, in %d characters at "+
			"most as product_line", model, longestModel)
	}

	if slices.Contains(takenModels, model) || strictlint.IsVague(model) {
		return names{}, fmt.Errorf("the name %s is taken by the framework, or vague: say what it is in your domain", model)
	}

	table := noun.Plural(file)
	one := strings.ReplaceAll(file, "_", " ")

	return names{
		Model: model, Variable: variableOf(model), File: file, Table: table,
		Package: strings.ReplaceAll(table, "_", ""), Path: strings.ReplaceAll(table, "_", "-"),
		One: article(one) + " " + one, Many: strings.ReplaceAll(table, "_", " "),
	}, nil
}

// namesAt are the names of the resource that a path serves: those of ProductLine for product-lines.
func namesAt(path string) (names, error) {
	found, err := namesOf(modelAt(path))
	if err != nil {
		return names{}, err
	}

	if found.Path != path {
		return names{}, fmt.Errorf("%q is not the plural of a model, such as product-lines", path)
	}

	return found, nil
}

// modelAt is the model of a path: ProductLine for product-lines.
func modelAt(path string) string {
	var model strings.Builder

	for word := range strings.SplitSeq(noun.Singular(strings.ReplaceAll(path, "-", "_")), "_") {
		model.WriteString(capitalized(word))
	}

	return model.String()
}

// variableOf is the variable of a model, or stored for a name that Go or the code of a domain has already, such as
// type.
func variableOf(model string) string {
	variable := strings.ToLower(model[:1]) + model[1:]

	if token.IsKeyword(variable) || types.Universe.Lookup(variable) != nil || slices.Contains(takenVariables, variable) {
		return "stored"
	}

	return variable
}

// article is the indefinite article of the words. A model that starts with u takes a, as user does.
func article(words string) string {
	if strings.ContainsAny(words[:1], "aeio") {
		return "an"
	}

	return "a"
}

// checkFieldName refuses a name that no field can have; every model has its id.
func checkFieldName(name string) error {
	if len(name) > 40 || !fieldName.MatchString(name) || name == "id" || strictlint.IsVague(goName(name)) {
		return fmt.Errorf("%q is no name of a field: write it as price or in_stock, without a vague word; the id is given",
			name)
	}

	return nil
}

// goName is a name in snake_case as Go writes it: user_id gives UserID.
func goName(snake string) string {
	var name strings.Builder

	for word := range strings.SplitSeq(snake, "_") {
		name.WriteString(goWord(word))
	}

	return name.String()
}

// goWord is a word of a name: id gives ID, name gives Name.
func goWord(word string) string {
	if slices.Contains(initialisms, word) {
		return strings.ToUpper(word)
	}

	return capitalized(word)
}

func capitalized(word string) string {
	return strings.ToUpper(word[:min(1, len(word))]) + word[min(1, len(word)):]
}
