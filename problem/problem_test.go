package problem_test

import (
	"errors"
	"net/http"
	"reflect"
	"testing"

	"github.com/orbelhq/go-framework/problem"
)

func TestTheTitleIsTheReasonPhraseOfTheStatus(t *testing.T) {
	for status, want := range map[int]string{404: "Not Found", 422: "Unprocessable Content", 499: "Error"} {
		if got := problem.New(status, "").Document()["title"]; got != want {
			t.Errorf("title of %d = %q, want %q", status, got, want)
		}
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

	if !errors.Is(err, cause) || err.Header.Get("Retry-After") != "30" || len(err.Header.Values("Vary")) != 2 {
		t.Errorf("problem = %+v", err)
	}

	if got := err.Error(); got != "503 Service Unavailable: Try again later." {
		t.Errorf("Error = %q", got)
	}

	if got := problem.Newf(http.StatusNotFound, "User %d does not exist.", 9).Detail; got != "User 9 does not exist." {
		t.Errorf("Newf = %q", got)
	}
}
