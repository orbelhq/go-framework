package validation_test

import (
	"bytes"
	"mime/multipart"
	"reflect"
	"testing"

	"github.com/orbelhq/go-framework/v2/internal/validation"
)

// compiled is the input of a test: a struct whose fields give the rules.
func compiled(input any) (validation.Rules, error) {
	field, err := validation.Compile(reflect.StructField{Name: "Input", Type: reflect.TypeOf(input)}, "input")

	return field.Fields, err
}

// rulesOf are the rules of a struct, for a test, which stops on a mistake in them.
func rulesOf(t *testing.T, input any) validation.Rules {
	t.Helper()

	rules, err := compiled(input)
	if err != nil {
		t.Fatal(err)
	}

	return rules
}

// validated is the valid input and the errors, for a test, which stops on an upload that cannot be read.
func validated(t *testing.T, rules validation.Rules, input map[string]any) (map[string]any, validation.Errors) {
	t.Helper()

	valid, errs, err := rules.Validate(input)
	if err != nil {
		t.Fatal(err)
	}

	return valid, errs
}

// equal fails the test unless the two values are the same.
func equal(t *testing.T, got, want any) {
	t.Helper()

	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %#v\nwant %#v", got, want)
	}
}

// upload is the file of a form read the way a server reads a large upload: in a temporary file, which
// removeTemporary deletes.
func upload(t *testing.T, content []byte) (file *multipart.FileHeader, removeTemporary func()) {
	t.Helper()

	body, boundary := photoForm(content)

	form, err := multipart.NewReader(body, boundary).ReadForm(0)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = form.RemoveAll() })

	return form.File["photo"][0], func() { _ = form.RemoveAll() }
}

// photoForm is a multipart form with the file photo.png, and its boundary. A multipart writer on a bytes.Buffer
// cannot fail: the buffer grows as needed.
func photoForm(content []byte) (*bytes.Buffer, string) {
	var body bytes.Buffer

	writer := multipart.NewWriter(&body)
	part, _ := writer.CreateFormFile("photo", "photo.png")
	_, _ = part.Write(content)
	_ = writer.Close()

	return &body, writer.Boundary()
}

// png is the start of a PNG image, padded to size bytes.
func png(size int) []byte {
	head := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")

	return append(head, bytes.Repeat([]byte{0}, max(0, size-len(head)))...)[:size]
}
