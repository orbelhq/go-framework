// Package validation checks the input of a route against the rules of its struct: the type of each field and its
// validate tag, "required,max=80", compiled once into a Field.
package validation

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Errors maps each invalid field to its messages.
type Errors map[string][]string

// Unique tells whether no other row than id holds the value in the column of the table, for unique=users. It reads
// the storage before the handler writes: two requests at once can both pass. A JSON table then refuses the later
// write; on a SQL table, give the column a UNIQUE constraint in its migration.
type Unique func(ctx context.Context, table, column string, value any, id int) (bool, error)

// Exists tells whether the table holds a row of that id, for exists=venues.
type Exists func(ctx context.Context, table string, id int) (bool, error)

// Validator checks input against rules. Unique reads the tables of unique=users and Exists those of exists=venues;
// nil skips that rule.
type Validator struct {
	Unique Unique
	Exists Exists
}

// numberReaders read a JSON number exactly as the kind of its field holds it.
var numberReaders = map[Kind]func(text json.Number) (any, error){
	Integer: func(text json.Number) (any, error) {
		number, err := strconv.ParseInt(text.String(), 10, 0)

		return int(number), err
	},
	Number: func(text json.Number) (any, error) { return text.Float64() },
}

// pass is one validation of an input: the validator, the input, the row it updates, and what it found.
type pass struct {
	validator Validator
	input     map[string]any
	id        int
	valid     map[string]any
	errs      Errors
}

// Validate returns the declared fields only, with the JSON numbers of integer fields as int and those of numeric
// fields as float64. id is the row being updated, which unique does not count. Errors is empty when the input is
// valid.
func (v Validator) Validate(
	ctx context.Context, input map[string]any, rules Rules, id int,
) (map[string]any, Errors, error) {
	p := &pass{validator: v, input: input, id: id, valid: map[string]any{}, errs: Errors{}}

	if err := p.checkAll(ctx, rules); err != nil {
		return nil, nil, err
	}

	return p.valid, p.errs, nil
}

// checkAll checks each field, and stops at the first error of the storage or of an upload.
func (p *pass) checkAll(ctx context.Context, rules Rules) error {
	var err error

	for i := 0; i < len(rules) && err == nil; i++ {
		err = p.check(ctx, rules[i])
	}

	return err
}

// check validates one field, and keeps its value or its messages, each a sentence: "The name field is required."
func (p *pass) check(ctx context.Context, field Field) error {
	_, present := p.input[field.Name]
	value := field.normalize(p.input[field.Name])
	messages, err := p.messagesOf(ctx, field, value, present)
	p.keep(field.Name, value, present, sentences(field.Name, messages))

	return err
}

// keep records the messages of a field, or its value when it is present and valid.
func (p *pass) keep(name string, value any, present bool, messages []string) {
	if len(messages) > 0 {
		p.errs[name] = messages

		return
	}

	if present {
		p.valid[name] = value
	}
}

// sentences writes each message of a field as a sentence.
func sentences(name string, messages []string) []string {
	for i, message := range messages {
		messages[i] = fmt.Sprintf("The %s field %s.", name, message)
	}

	return messages
}

// messagesOf are the messages of a field: those of a missing value, or those of its rules.
func (p *pass) messagesOf(ctx context.Context, field Field, value any, present bool) ([]string, error) {
	if field.isMissing(value, present) {
		return field.missing(value, present), nil
	}

	return p.presentMessages(ctx, field, value)
}

// isMissing tells whether the value is absent or null, or an empty text for a required field. Any other empty text is
// a value, that every rule of its field checks.
func (f Field) isMissing(value any, present bool) bool {
	return !present || value == nil || f.isEmptied(value)
}

func (f Field) isEmptied(value any) bool {
	return f.Required && value == ""
}

// presentMessages are the messages of the rules of a value, unique and exists last.
func (p *pass) presentMessages(ctx context.Context, field Field, value any) ([]string, error) {
	messages, err := field.messages(value)
	if err != nil || len(messages) > 0 {
		return messages, err
	}

	return p.storageMessages(ctx, field, value)
}

// storageMessages are the messages of unique and exists, which read the storage: only for a scalar value that
// passed every other rule.
func (p *pass) storageMessages(ctx context.Context, field Field, value any) ([]string, error) {
	if !isScalar(value) {
		return nil, nil
	}

	message, err := p.validator.checkStorage(ctx, field, value, p.id)

	return unless(message == "", message), err
}

// missing is the message of a field that is absent or null, or required and empty, when its rules refuse it.
func (f Field) missing(value any, present bool) []string {
	if present && value == nil {
		return f.nullMessages()
	}

	return unless(!f.Required, "is required")
}

// nullMessages are the messages of null: none for a nullable field.
func (f Field) nullMessages() []string {
	if f.Nullable {
		return nil
	}

	return []string{cmp.Or(when(f.Required, "is required"), "must not be null")}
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
	if v.checksUnique(field) {
		return v.checkUnique(ctx, field, value, id)
	}

	if v.checksExists(field) {
		return v.checkExists(ctx, field.Exists, value)
	}

	return "", nil
}

// checksUnique tells whether the field has unique= and the validator can read it.
func (v Validator) checksUnique(field Field) bool {
	return field.Unique != "" && v.Unique != nil
}

// checksExists tells whether the field has exists= and the validator can read it.
func (v Validator) checksExists(field Field) bool {
	return field.Exists != "" && v.Exists != nil
}

// checkUnique is the message of unique=table for a value that another row holds.
func (v Validator) checkUnique(ctx context.Context, field Field, value any, id int) (string, error) {
	free, err := v.Unique(ctx, field.Unique, field.Name, value, id)

	return when(!free && err == nil, "is already taken"), err
}

// checkExists is the message of exists=table for a value that is not the id of one of its rows.
func (v Validator) checkExists(ctx context.Context, table string, value any) (string, error) {
	message := "must be the id of a row of " + table

	row, _ := value.(int)
	if row <= 0 {
		return message, nil
	}

	found, err := v.Exists(ctx, table, row)

	return when(!found && err == nil, message), err
}

// normalize reads a JSON number by the kind of its field: exactly as an int for an integer field, as a float64 for
// a numeric one. A number its kind cannot hold, such as 1.5 for an integer or 1e999, stays a json.Number, which the
// kind refuses. It also turns the text of a lowercase field into lowercase: Ada@Example.com is stored, compared by
// unique and filtered as ada@example.com.
func (f Field) normalize(value any) any {
	if text, isNumber := value.(json.Number); isNumber {
		return f.readNumber(text)
	}

	if text, isText := value.(string); isText {
		return f.lowercased(text)
	}

	return value
}

// lowercased is the text in lowercase for a lowercase field, as it is otherwise or when it is not clean text, which
// the field then refuses as it was sent.
func (f Field) lowercased(text string) string {
	if f.Lowercase && IsText(text) {
		return strings.ToLower(text)
	}

	return text
}

// readNumber is the number as the kind of the field holds it, the JSON number itself when it cannot.
func (f Field) readNumber(text json.Number) any {
	read, known := numberReaders[f.Kind]
	if !known {
		return text
	}

	number, err := read(text)
	if err != nil {
		return text
	}

	return number
}
