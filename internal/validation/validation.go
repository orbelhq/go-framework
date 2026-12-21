// Package validation checks the input of a route against the rules of its struct: the type of each field and its
// validate tag, "required,max=80", compiled once into a Field.
package validation

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
)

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
	valid, errs := map[string]any{}, Errors{}

	for _, field := range rules {
		value, present := input[field.Name]

		if present {
			value = field.normalize(value)
		}

		messages, err := v.validateField(ctx, field, value, present, id)

		switch {
		case err != nil:
			return nil, nil, err
		case len(messages) > 0:
			errs[field.Name] = messages
		case present:
			valid[field.Name] = value
		}
	}

	return valid, errs, nil
}

// validateField returns the messages of a field, each a sentence: "The name field is required."
func (v Validator) validateField(ctx context.Context, field Field, value any, present bool, id int) ([]string, error) {
	messages, err := v.messagesOf(ctx, field, value, present, id)

	for i, message := range messages {
		messages[i] = fmt.Sprintf("The %s field %s.", field.Name, message)
	}

	return messages, err
}

func (v Validator) messagesOf(ctx context.Context, field Field, value any, present bool, id int) ([]string, error) {
	if !present || value == nil || value == "" {
		return field.missing(value, present), nil
	}

	if messages, err := field.messages(value); err != nil || len(messages) > 0 || !isScalar(value) {
		return messages, err
	}

	// unique and exists read the storage: only with a value that passed every other rule.
	message, err := v.checkStorage(ctx, field, value, id)
	if err != nil || message == "" {
		return nil, err
	}

	return []string{message}, nil
}

// missing is the message of a field that is absent, null or empty, when its rules refuse it.
func (f Field) missing(value any, present bool) []string {
	switch {
	case present && value == nil && f.Nullable:
		return nil
	case f.Required:
		return []string{"is required"}
	case present && value == nil:
		return []string{"must not be null"}
	}

	return nil
}

// isScalar tells whether the value is text, a number or a boolean: the values a column holds.
func isScalar(value any) bool {
	switch value.(type) {
	case string, int, float64, bool:
		return true
	}

	return false
}

// checkStorage is the message of unique or exists, "" when they pass or the validator has no storage for them.
func (v Validator) checkStorage(ctx context.Context, field Field, value any, id int) (string, error) {
	if field.Unique != "" && v.Unique != nil {
		free, err := v.Unique(ctx, field.Unique, field.Name, value, id)
		if err != nil || free {
			return "", err
		}

		return "is already taken", nil
	}

	if field.Exists != "" && v.Exists != nil {
		return v.checkExists(ctx, field.Exists, value)
	}

	return "", nil
}

// checkExists is the message of exists=table for a value that is not the id of one of its rows.
func (v Validator) checkExists(ctx context.Context, table string, value any) (string, error) {
	if row, isID := value.(int); isID && row > 0 {
		found, err := v.Exists(ctx, table, row)
		if err != nil || found {
			return "", err
		}
	}

	return "must be the id of a row of " + table, nil
}

// normalize turns a whole float64 of an integer field into an int, since JSON numbers decode as float64, and the
// text of a lowercase field into lowercase: Ada@Example.com is stored, compared by unique and filtered as
// ada@example.com.
func (f Field) normalize(value any) any {
	number, ok := value.(float64)

	if ok && f.Kind == Integer && number == math.Trunc(number) && math.Abs(number) < 1<<53 {
		return int(number)
	}

	if text, ok := value.(string); ok && f.Lowercase {
		return strings.ToLower(text)
	}

	return value
}

// Cast turns the text values of a query string or a form into the kinds of their fields: ?user_id=3 gives 3,
// ?active=true gives true. Other values stay text; a field sent twice keeps its first value.
func Cast(values map[string][]string, rules Rules) map[string]any {
	input := map[string]any{}

	for name, texts := range values {
		if len(texts) == 0 {
			continue
		}

		field, _ := rules.Field(name)
		input[name] = field.cast(texts[0])
	}

	return input
}

func (f Field) cast(value string) any {
	switch f.Kind {
	case Integer:
		// Atoi takes a leading +, which a JSON integer does not.
		if number, err := strconv.Atoi(value); err == nil && !strings.HasPrefix(value, "+") {
			return number
		}
	case Number:
		if number, err := strconv.ParseFloat(value, 64); err == nil {
			return number
		}
	case Boolean:
		if value == "true" || value == "false" {
			return value == "true"
		}
	}

	return value
}
