// Package validation checks the input of a route against the rules of its struct: the type of each field and its
// validate tag, "required,max=80".
package validation

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var integerPattern = regexp.MustCompile(`^-?[0-9]+$`)

// Rules maps a field, by its JSON name, to its rules.
type Rules map[string][]Rule

// TakesFiles tells whether a field is a file or an image.
func (r Rules) TakesFiles() bool {
	for _, rules := range r {
		if has(rules, "file") || has(rules, "image") {
			return true
		}
	}

	return false
}

// Errors maps each invalid field to its messages.
type Errors map[string][]string

// Unique tells whether no other row than id holds the value in the column of the table, for unique=users. It reads
// the storage before the handler writes: two requests at once can both pass, so give the column a UNIQUE constraint
// in its migration.
type Unique func(ctx context.Context, table, column string, value any, id int) (bool, error)

// Exists tells whether the table holds a row of that id, for exists=venues.
type Exists func(ctx context.Context, table string, id int) (bool, error)

// Validator checks input against rules. Unique reads the tables of unique=users and Exists those of exists=venues;
// nil skips that rule.
type Validator struct {
	Unique Unique
	Exists Exists
}

// Validate returns the declared fields only, with whole numbers of integer fields as int. id is the row being
// updated, which unique does not count. Errors is empty when the input is valid.
func (v Validator) Validate(
	ctx context.Context, input map[string]any, rules Rules, id int,
) (map[string]any, Errors, error) {
	valid, errors := map[string]any{}, Errors{}

	for field, parsed := range rules {
		value, present := input[field]
		messages := missing(field, "", parsed)
		var err error

		if present {
			value = normalize(value, parsed)
			messages, err = v.validateField(ctx, field, value, parsed, id)
		}

		switch {
		case err != nil:
			return nil, nil, err
		case len(messages) > 0:
			errors[field] = messages
		case present:
			valid[field] = value
		}
	}

	return valid, errors, nil
}

func (v Validator) validateField(ctx context.Context, field string, value any, rules []Rule, id int) ([]string, error) {
	if value == nil || value == "" {
		return missing(field, value, rules), nil
	}

	var messages []string

	for _, rule := range rules {
		// unique and exists read the storage: only with a value that passed every other rule.
		if readsStorage(rule) && (len(messages) > 0 || !scalar(value)) {
			continue
		}

		message, err := v.check(ctx, rule, field, value, id)

		if err != nil {
			return nil, err
		}

		if message != "" {
			messages = append(messages, fmt.Sprintf("The %s field %s.", field, message))
		}
	}

	return messages, nil
}

// scalar tells whether the value is text, a number or a boolean: the values a column holds.
func scalar(value any) bool {
	switch value.(type) {
	case string, int, float64, bool:
		return true
	}

	return false
}

func readsStorage(rule Rule) bool {
	return rule.Name == "unique" || rule.Name == "exists"
}

func (v Validator) check(ctx context.Context, rule Rule, field string, value any, id int) (string, error) {
	switch {
	case rule.Name == "unique" && v.Unique != nil:
		free, err := v.Unique(ctx, rule.Arguments[0], field, value, id)

		return failing(!free, "is already taken", err)
	case rule.Name == "exists" && v.Exists != nil:
		row, isID := value.(int)
		found, err := isID && row > 0, error(nil)

		if found {
			found, err = v.Exists(ctx, rule.Arguments[0], row)
		}

		return failing(!found, "must be the id of a row of "+rule.Arguments[0], err)
	case readsStorage(rule):
		return "", nil
	}

	return rule.Check(value), nil
}

// failing is the message when the rule fails, or "" when it passes or the storage failed.
func failing(fails bool, message string, err error) (string, error) {
	if err != nil || !fails {
		return "", err
	}

	return message, nil
}

func missing(field string, value any, rules []Rule) []string {
	switch {
	case value == nil && has(rules, "nullable"):
		return nil
	case has(rules, "required"):
		return []string{fmt.Sprintf("The %s field is required.", field)}
	case value == nil:
		return []string{fmt.Sprintf("The %s field must not be null.", field)}
	}

	return nil
}

// normalize turns a whole float64 of an integer field into an int, since JSON numbers decode as float64, and the
// text of a lowercase field into lowercase: Ada@Example.com is stored, compared by unique and filtered as
// ada@example.com.
func normalize(value any, rules []Rule) any {
	number, ok := value.(float64)

	if ok && has(rules, "integer") && number == math.Trunc(number) && math.Abs(number) < 1<<53 {
		return int(number)
	}

	if text, ok := value.(string); ok && has(rules, "lowercase") {
		return strings.ToLower(text)
	}

	return value
}

// Cast turns the text values of a query string or a form into the types their rules ask for: ?user_id=3 gives 3,
// ?active=true gives true. Other values stay text; a field sent twice keeps its first value.
func Cast(values map[string][]string, rules Rules) map[string]any {
	input := map[string]any{}

	for field, texts := range values {
		if len(texts) > 0 {
			input[field] = cast(texts[0], rules[field])
		}
	}

	return input
}

func cast(value string, rules []Rule) any {
	switch {
	case has(rules, "integer") && integerPattern.MatchString(value):
		if number, err := strconv.Atoi(value); err == nil {
			return number
		}
	case has(rules, "numeric"):
		if number, err := strconv.ParseFloat(value, 64); err == nil {
			return number
		}
	case has(rules, "boolean") && (value == "true" || value == "false"):
		return value == "true"
	}

	return value
}

func has(rules []Rule, name string) bool {
	return slices.ContainsFunc(rules, func(rule Rule) bool { return rule.Name == name })
}
