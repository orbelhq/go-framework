package validation

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// kindNames and formatNames are the names of the kinds and the formats, for orbel routes and a validate tag.
var (
	kindNames = map[Kind]string{
		String: "string", Integer: "integer", Number: "number", Boolean: "boolean", Array: "array",
		Object: "object", File: "file", Image: "image",
	}
	formatNames = map[Format]string{Email: "email", URL: "url", Date: "date", DateTime: "datetime", UUID: "uuid"}
)

// tagRules set a rule of a validate tag on the field, from its argument, and say what is wrong with it.
var tagRules = map[string]func(f *Field, argument string) string{
	"required":  flag(func(f *Field) { f.Required = true }),
	"lowercase": flag(func(f *Field) { f.Lowercase = true }),
	"image":     flag(func(f *Field) { f.Kind = Image }),
	"email":     flag(func(f *Field) { f.Format = Email }),
	"url":       flag(func(f *Field) { f.Format = URL }),
	"date":      flag(func(f *Field) { f.Format = Date }),
	"datetime":  flag(func(f *Field) { f.Format = DateTime }),
	"uuid":      flag(func(f *Field) { f.Format = UUID }),
	"min":       func(f *Field, argument string) string { return readBound(&f.Min, argument) },
	"max":       func(f *Field, argument string) string { return readBound(&f.Max, argument) },
	"oneof":     (*Field).readChoices,
}

// textRules are the rules that only a text can follow.
var textRules = []string{"lowercase", "email", "url", "date", "datetime", "uuid"}

// flag is a rule without an argument.
func flag(set func(f *Field)) func(f *Field, argument string) string {
	return func(f *Field, argument string) string {
		set(f)

		return when(argument != "", "takes no argument")
	}
}

// readTag adds the rules of a validate tag, "required,max=80,oneof=draft published", to a field of a known kind.
func (f *Field) readTag(tag string) error {
	for part := range strings.SplitSeq(tag, ",") {
		if problem := f.readRule(strings.TrimSpace(part)); problem != "" {
			return fmt.Errorf("the rule %q %s", part, problem)
		}
	}

	return nil
}

// readRule adds one rule, "max=80", or says what is wrong with it; an empty rule adds nothing.
func (f *Field) readRule(part string) string {
	if part == "" {
		return ""
	}

	name, argument, _ := strings.Cut(part, "=")

	return cmp.Or(f.misfit(name), f.applyRule(name, argument))
}

// applyRule sets the rule of that name.
func (f *Field) applyRule(name, argument string) string {
	rule, known := tagRules[name]
	if !known {
		return "is unknown"
	}

	return rule(f, argument)
}

// misfit is what is wrong with a rule that the kind of the field never follows.
func (f *Field) misfit(rule string) string {
	switch {
	case slices.Contains(textRules, rule) && f.Kind != String:
		return "needs a string"
	case rule == "image" && f.Kind != File:
		return "needs a *multipart.FileHeader"
	}

	return ""
}

// readBound reads the argument of min or max: a finite number.
func readBound(bound **float64, argument string) string {
	number, err := strconv.ParseFloat(argument, 64)
	if err != nil || !isFinite(number) {
		return "takes a number, such as max=80"
	}

	*bound = &number

	return ""
}

// readChoices reads oneof=draft published: the values, separated by spaces.
func (f *Field) readChoices(argument string) string {
	f.OneOf = strings.Fields(argument)

	return when(len(f.OneOf) == 0, "needs its values, such as oneof=draft published")
}

// when is the text when the condition holds, "" otherwise.
func when(holds bool, text string) string {
	if holds {
		return text
	}

	return ""
}

// Tag is the field as a validate tag, its kind first: "string,required,max=80", for orbel routes.
func (f Field) Tag() string {
	rules := []string{
		kindNames[f.Kind], formatNames[f.Format],
		when(f.Required, "required"), when(f.Nullable, "nullable"), when(f.Lowercase, "lowercase"),
		boundTag("min=", f.Min), boundTag("max=", f.Max),
		when(len(f.OneOf) > 0, "oneof="+strings.Join(f.OneOf, " ")),
	}

	return strings.Join(slices.DeleteFunc(rules, func(rule string) bool { return rule == "" }), ",")
}

// boundTag is min= or max= as a validate tag writes it, "" without the bound.
func boundTag(rule string, bound *float64) string {
	if bound == nil {
		return ""
	}

	return rule + strconv.FormatFloat(*bound, 'f', -1, 64)
}
