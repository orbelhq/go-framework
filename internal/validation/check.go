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

// formatChecks tell whether a text is of each format.
var formatChecks = map[Format]func(value string) bool{
	Email: isEmail, URL: isWebURL, Date: isDate, DateTime: isDateTime, UUID: uuidPattern.MatchString,
}

// webSchemes are the schemes of a url field.
var webSchemes = map[string]bool{"http": true, "https": true}

// messages are the messages of a value that is not null and not empty, without unique and exists, which read the
// storage. The error is that of an upload that cannot be read.
func (f Field) messages(value any) ([]string, error) {
	messages, err := f.firstMessage(value)
	if err != nil || len(messages) > 0 {
		return messages, err
	}

	return slices.Concat(f.formatMessage(value), f.oneOfMessage(value), f.sizeMessages(value)), nil
}

// firstMessage is the message of a value of the wrong kind, or else of one that holds text that is not clean: it is
// then the only message of the field.
func (f Field) firstMessage(value any) ([]string, error) {
	messages, err := f.kindMessage(value)
	if err != nil || len(messages) > 0 {
		return messages, err
	}

	return unless(holdsCleanText(value), textMessage(value)), nil
}

// unless is the message as a list when a check fails, empty when it passes.
func unless(passes bool, message string) []string {
	if passes {
		return nil
	}

	return []string{message}
}

// formatMessage is the message of a value that is not text of the format of the field.
func (f Field) formatMessage(value any) []string {
	if f.Format == NoFormat {
		return nil
	}

	text, isText := value.(string)

	return unless(isText && hasFormat(f.Format, text), formatMessages[f.Format])
}

// oneOfMessage is the message of a value that is not one of the values of oneof.
func (f Field) oneOfMessage(value any) []string {
	if len(f.OneOf) == 0 {
		return nil
	}

	return unless(slices.Contains(f.OneOf, oneOfText(value)), "must be one of: "+strings.Join(f.OneOf, ", "))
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

// kindMessage is the message of a value that is not of the kind of the field. An image is read to know its kind:
// the error is that of an upload that cannot be read.
func (f Field) kindMessage(value any) ([]string, error) {
	if f.Kind == Image {
		return imageMessage(value)
	}

	check, checked := kindChecks[f.Kind]

	return unless(!checked || check(value), kindMessages[f.Kind]), nil
}

// imageMessage is the message of a value that is not an image, none when the upload cannot be read.
func imageMessage(value any) ([]string, error) {
	image, err := isImage(value)

	return unless(image || err != nil, kindMessages[Image]), err
}

// sizeMessages are the messages of min and max.
func (f Field) sizeMessages(value any) []string {
	size, unit, ok := measure(value)
	if !ok {
		return nil
	}

	return slices.Concat(atLeast(f.Min, size, unit), atMost(f.Max, size, unit))
}

// atLeast is the message of a size below min, none without min.
func atLeast(limit *float64, size float64, unit string) []string {
	if limit == nil {
		return nil
	}

	return unless(size >= *limit, bound("at least", *limit, unit))
}

// atMost is the message of a size above max, none without max.
func atMost(limit *float64, size float64, unit string) []string {
	if limit == nil {
		return nil
	}

	return unless(size <= *limit, bound("at most", *limit, unit))
}

func bound(side string, limit float64, unit string) string {
	return strings.TrimSpace(fmt.Sprintf("must be %s %s %s", side, strconv.FormatFloat(limit, 'f', -1, 64), unit))
}

// measure is what min and max compare: the size of a file in KB, or the measure of another value.
func measure(value any) (float64, string, bool) {
	if file, isUpload := value.(*multipart.FileHeader); isUpload {
		return kilobytes(file), "KB", true
	}

	return measureValue(value)
}

// measureValue is the length of a string, the count of an array or of an object, the value of a number.
func measureValue(value any) (float64, string, bool) {
	if text, isText := value.(string); isText {
		return float64(utf8.RuneCountInString(text)), "characters", true
	}

	return measureCount(value)
}

// measureCount is the count of an array or of an object, the value of a number.
func measureCount(value any) (float64, string, bool) {
	switch typed := value.(type) {
	case []any:
		return float64(len(typed)), "items", true
	case map[string]any:
		return float64(len(typed)), "entries", true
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
		return number, isFinite(number)
	}

	return 0, false
}

// isFinite tells whether a float is neither NaN nor infinite.
func isFinite(number float64) bool {
	return !math.IsNaN(number) && !math.IsInf(number, 0)
}

// hasFormat tells whether the text is of the format.
func hasFormat(format Format, value string) bool {
	check, known := formatChecks[format]

	return known && check(value)
}

// isEmail tells whether the text is an email address alone, without a name.
func isEmail(value string) bool {
	address, err := mail.ParseAddress(value)

	return err == nil && address.Address == value
}

// isWebURL tells whether the text is an absolute http or https URL with a host.
func isWebURL(value string) bool {
	parsed, err := url.ParseRequestURI(value)

	return err == nil && isWebAddress(parsed)
}

// isWebAddress tells whether the URL is http or https, with a host.
func isWebAddress(parsed *url.URL) bool {
	return webSchemes[parsed.Scheme] && parsed.Host != ""
}

// isDate tells whether the text is a date such as 2026-12-31.
func isDate(value string) bool {
	_, err := time.Parse(time.DateOnly, value)

	return err == nil
}

// isDateTime tells whether the text is an RFC 3339 date and time. RFC 3339 takes t and z in lowercase too.
func isDateTime(value string) bool {
	_, err := time.Parse(time.RFC3339Nano, strings.ToUpper(value))

	return err == nil
}
