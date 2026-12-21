package validation

import (
	"fmt"
	"math"
	"mime/multipart"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/orbelhq/go-framework/internal/noun"
)

var names = []string{
	"required", "nullable", "string", "integer", "numeric", "boolean", "array", "email", "url", "date", "datetime",
	"uuid", "file", "image", "min", "max", "oneof", "unique", "exists", "lowercase",
}

var uuidPattern = regexp.MustCompile(`^(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Rule is one rule of a field, such as max=80.
type Rule struct {
	Name      string
	Arguments []string
}

// Tag reads the rules of a validate tag, "required,max=80,oneof=draft published". It panics on an unknown rule or
// a wrong argument: rules are written in the code, so a typo stops the API when it starts.
func Tag(tag string) []Rule {
	var rules []Rule

	for part := range strings.SplitSeq(tag, ",") {
		name, argument, _ := strings.Cut(strings.TrimSpace(part), "=")

		if name == "" {
			continue
		}

		if !slices.Contains(names, name) {
			panic(fmt.Sprintf("orbel: unknown validation rule %q", name))
		}

		rule := Rule{Name: name, Arguments: arguments(name, argument)}

		if problem := rule.misuse(); problem != "" {
			panic(fmt.Sprintf("orbel: %s in %q", problem, tag))
		}

		rules = append(rules, rule)
	}

	return rules
}

// arguments are the values of oneof, separated by spaces, or the one argument of another rule.
func arguments(name, argument string) []string {
	if name == "oneof" {
		return strings.Fields(argument)
	}

	if argument == "" {
		return nil
	}

	return []string{argument}
}

// String is the rule as a validate tag writes it: max=80, oneof=draft published.
func (r Rule) String() string {
	if len(r.Arguments) == 0 {
		return r.Name
	}

	return r.Name + "=" + strings.Join(r.Arguments, " ")
}

// misuse says what is wrong with the arguments of the rule: min and max take a number, oneof needs its values,
// unique and exists their table.
func (r Rule) misuse() string {
	switch r.Name {
	case "min", "max":
		if len(r.Arguments) != 1 {
			return r.Name + " takes one number, such as " + r.Name + "=80"
		}

		if number, err := strconv.ParseFloat(r.Arguments[0], 64); err != nil || math.IsInf(number, 0) || math.IsNaN(number) {
			return r.Name + " takes a number, not " + strconv.Quote(r.Arguments[0])
		}
	case "oneof":
		if len(r.Arguments) == 0 {
			return "oneof needs its values, such as oneof=draft published"
		}
	case "unique", "exists":
		return r.tableMisuse()
	}

	return ""
}

// tableMisuse says what is wrong with the table of unique or exists: it is missing, or not snake_case.
func (r Rule) tableMisuse() string {
	if len(r.Arguments) == 0 {
		return r.Name + " needs its table, such as " + r.Name + "=users"
	}

	if !noun.IsSnake(r.Arguments[0]) {
		return r.Name + " takes a table name in snake_case, not " + strconv.Quote(r.Arguments[0])
	}

	return ""
}

// Check returns the message of a failing value, or "" when the value passes.
func (r Rule) Check(value any) string {
	switch r.Name {
	case "min", "max":
		return r.checkSize(value)
	case "oneof":
		if slices.Contains(r.Arguments, fmt.Sprint(value)) {
			return ""
		}

		return "must be one of: " + strings.Join(r.Arguments, ", ")
	}

	if r.passes(value) {
		return ""
	}

	return r.message()
}

func (r Rule) passes(value any) bool {
	text, isText := value.(string)

	switch r.Name {
	case "string":
		return isText
	case "integer":
		_, ok := value.(int)

		return ok
	case "numeric":
		_, ok := Number(value)

		return ok
	case "boolean":
		_, ok := value.(bool)

		return ok
	case "array":
		return isArray(value)
	case "email", "url", "date", "datetime", "uuid":
		return isText && hasFormat(r.Name, text)
	case "file":
		_, ok := value.(*multipart.FileHeader)

		return ok
	case "image":
		return isImage(value)
	}

	return true
}

// messages are the messages of the rules whose message is not "must be a <rule>".
var messages = map[string]string{
	"integer": "must be an integer", "numeric": "must be a number", "email": "must be a valid email address",
	"url": "must be a valid http or https URL", "date": "must be a date such as 2026-12-31",
	"datetime": "must be a date and time such as 2026-12-31T20:00:00Z", "uuid": "must be a UUID",
	"array": "must be an array", "file": "must be an uploaded file", "image": "must be a JPEG, PNG, GIF or WebP image",
}

func (r Rule) message() string {
	if message, ok := messages[r.Name]; ok {
		return message
	}

	return "must be a " + r.Name
}

func hasFormat(name, value string) bool {
	switch name {
	case "email":
		address, err := mail.ParseAddress(value)

		return err == nil && address.Address == value
	case "url":
		parsed, err := url.ParseRequestURI(value)

		return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
	case "date":
		_, err := time.Parse(time.DateOnly, value)

		return err == nil
	case "datetime":
		// RFC 3339 takes t and z in lowercase too.
		_, err := time.Parse(time.RFC3339Nano, strings.ToUpper(value))

		return err == nil
	}

	return uuidPattern.MatchString(value)
}

func (r Rule) checkSize(value any) string {
	// Parse checked that the argument is a number.
	limit, _ := strconv.ParseFloat(r.Arguments[0], 64)

	size, unit, ok := measure(value)

	if !ok || (r.Name == "min" && size >= limit) || (r.Name == "max" && size <= limit) {
		return ""
	}

	bound := "at most"

	if r.Name == "min" {
		bound = "at least"
	}

	return strings.TrimSpace(fmt.Sprintf("must be %s %s %s", bound, strconv.FormatFloat(limit, 'f', -1, 64), unit))
}

// measure is what min and max compare: the length of a string, the value of a number, the count of an array,
// the size of a file in KB.
func measure(value any) (float64, string, bool) {
	if file, ok := value.(*multipart.FileHeader); ok {
		return kilobytes(file), "KB", true
	}

	if text, ok := value.(string); ok {
		return float64(utf8.RuneCountInString(text)), "characters", true
	}

	if items, ok := value.([]any); ok {
		return float64(len(items)), "items", true
	}

	number, ok := Number(value)

	return number, "", ok
}

// Number reads an int or a float64, the two number types of a decoded body.
func Number(value any) (float64, bool) {
	switch number := value.(type) {
	case int:
		return float64(number), true
	case float64:
		return number, !math.IsNaN(number) && !math.IsInf(number, 0)
	}

	return 0, false
}

func isArray(value any) bool {
	switch value.(type) {
	case []any, map[string]any:
		return true
	}

	return false
}
