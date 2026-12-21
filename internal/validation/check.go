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
)

var uuidPattern = regexp.MustCompile(`^(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// kindMessages and formatMessages say what a value of the wrong kind or format must be.
var (
	kindMessages = map[Kind]string{
		String: "must be a string", Integer: "must be an integer", Number: "must be a number",
		Boolean: "must be a boolean", Array: "must be an array", Object: "must be an object",
		File: "must be an uploaded file", Image: "must be a JPEG, PNG, GIF or WebP image",
	}
	formatMessages = map[Format]string{
		Email: "must be a valid email address", URL: "must be a valid http or https URL",
		Date: "must be a date such as 2026-12-31", DateTime: "must be a date and time such as 2026-12-31T20:00:00Z",
		UUID: "must be a UUID",
	}
)

// messages are the messages of a value that is not null and not empty, without unique and exists, which read the
// storage. The error is that of an upload that cannot be read.
func (f Field) messages(value any) ([]string, error) {
	message, err := f.kindMessage(value)
	if err != nil || message != "" {
		return nonEmpty(message), err
	}

	var messages []string

	if text, isText := value.(string); f.Format != NoFormat && (!isText || !hasFormat(f.Format, text)) {
		messages = append(messages, formatMessages[f.Format])
	}

	if len(f.OneOf) > 0 && !slices.Contains(f.OneOf, oneOfText(value)) {
		messages = append(messages, "must be one of: "+strings.Join(f.OneOf, ", "))
	}

	return append(messages, f.sizeMessages(value)...), nil
}

// nonEmpty is the message as a list, empty for "".
func nonEmpty(message string) []string {
	if message == "" {
		return nil
	}

	return []string{message}
}

// oneOfText writes a value as the values of oneof are written: 1000000, not 1e+06.
func oneOfText(value any) string {
	if number, ok := value.(float64); ok {
		return strconv.FormatFloat(number, 'f', -1, 64)
	}

	return fmt.Sprint(value)
}

// kindChecks tell whether a value is of each kind. Any has none: it takes every value.
var kindChecks = map[Kind]func(value any) bool{
	String:  func(value any) bool { _, ok := value.(string); return ok },
	Integer: func(value any) bool { _, ok := value.(int); return ok },
	Number:  func(value any) bool { _, ok := number(value); return ok },
	Boolean: func(value any) bool { _, ok := value.(bool); return ok },
	Array:   func(value any) bool { _, ok := value.([]any); return ok },
	Object:  func(value any) bool { _, ok := value.(map[string]any); return ok },
	File:    isFile,
}

// kindMessage is the message of a value that is not of the kind of the field, "" otherwise. An image is read to
// know its kind: the error is that of an upload that cannot be read.
func (f Field) kindMessage(value any) (string, error) {
	if f.Kind == Image {
		image, err := isImage(value)
		if err != nil || image {
			return "", err
		}

		return kindMessages[Image], nil
	}

	if check, ok := kindChecks[f.Kind]; ok && !check(value) {
		return kindMessages[f.Kind], nil
	}

	return "", nil
}

// sizeMessages are the messages of min and max.
func (f Field) sizeMessages(value any) []string {
	size, unit, ok := measure(value)

	if !ok {
		return nil
	}

	var messages []string

	if f.Min != nil && size < *f.Min {
		messages = append(messages, bound("at least", *f.Min, unit))
	}

	if f.Max != nil && size > *f.Max {
		messages = append(messages, bound("at most", *f.Max, unit))
	}

	return messages
}

func bound(side string, limit float64, unit string) string {
	return strings.TrimSpace(fmt.Sprintf("must be %s %s %s", side, strconv.FormatFloat(limit, 'f', -1, 64), unit))
}

// measure is what min and max compare: the length of a string, the value of a number, the count of an array,
// the size of a file in KB.
func measure(value any) (float64, string, bool) {
	switch typed := value.(type) {
	case *multipart.FileHeader:
		return kilobytes(typed), "KB", true
	case string:
		return float64(utf8.RuneCountInString(typed)), "characters", true
	case []any:
		return float64(len(typed)), "items", true
	}

	size, ok := number(value)

	return size, "", ok
}

// number reads an int or a finite float64, the two number types of a decoded body.
func number(value any) (float64, bool) {
	switch number := value.(type) {
	case int:
		return float64(number), true
	case float64:
		return number, !math.IsNaN(number) && !math.IsInf(number, 0)
	}

	return 0, false
}

func hasFormat(format Format, value string) bool {
	switch format {
	case Email:
		address, err := mail.ParseAddress(value)

		return err == nil && address.Address == value
	case URL:
		parsed, err := url.ParseRequestURI(value)

		return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
	case Date:
		_, err := time.Parse(time.DateOnly, value)

		return err == nil
	case DateTime:
		// RFC 3339 takes t and z in lowercase too.
		_, err := time.Parse(time.RFC3339Nano, strings.ToUpper(value))

		return err == nil
	}

	return uuidPattern.MatchString(value)
}
