package problem_test

import (
	"errors"
	"net/http"
	"reflect"
	"testing"

	"github.com/orbelhq/go-framework/v3/problem"
)

func TestTheTitleIsTheReasonPhraseOfTheStatus(t *testing.T) {
	want := map[int]any{404: "Not Found", 422: "Unprocessable Content", 499: "Error"}
	got := map[int]any{}

	for status := range want {
		got[status] = problem.New(status, "").Document()["title"]
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("titles = %v, want %v", got, want)
	}
}

func TestNoExtensionReplacesAMemberOfTheDocument(t *testing.T) {
	err := problem.New(http.StatusConflict, "Taken.").WithExtension("status", 200).WithExtension("detail", "x").
		WithExtension("field", "email")
	want := map[string]any{
		"type": "about:blank", "title": "Conflict", "status": 409, "detail": "Taken.", "field": "email",
	}

	if got := err.Document(); !reflect.DeepEqual(got, want) {
		t.Errorf("Document = %v, want %v", got, want)
	}

	if got := problem.New(http.StatusConflict, "").WithExtension("detail", "x").Document(); got["detail"] != nil {
		t.Errorf("Document without a detail = %v", got)
	}
}

func TestAProblemCarriesHeadersAndACause(t *testing.T) {
	cause := errors.New("the disk is full")
	err := problem.New(http.StatusServiceUnavailable, "Try again later.").WithHeader("Retry-After", "30").
		WithHeader("Vary", "Accept").WithHeader("Vary", "Origin").WithCause(cause)

	got := []any{errors.Is(err, cause), err.Header.Get("Retry-After"), err.Header.Values("Vary"), err.Error()}
	want := []any{true, "30", []string{"Accept", "Origin"}, "503 Service Unavailable: Try again later."}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("cause, Retry-After, Vary, Error = %v, want %v", got, want)
	}
}
