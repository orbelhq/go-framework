package console

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestReadyProbesTheServerOfThisHost(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()

	address, _ := url.Parse(server.URL)
	t.Setenv("HOST", address.Hostname())
	t.Setenv("PORT", address.Port())

	got, err := runReady(t.Context(), nil)
	if err != nil {
		t.Fatalf("runReady = %v, want no error", err)
	}

	if !strings.Contains(got.text(), "/ready") {
		t.Errorf("runReady text = %q, want the probed URL", got.text())
	}
}

func TestReadyFailsWhenTheAPIIsNotReady(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	if _, err := probeReady(t.Context(), server.URL+"/ready"); err == nil {
		t.Error("probeReady of a 503 = nil, want an error")
	}
}

func TestReadyFailsOnAnUnreachableAPI(t *testing.T) {
	if _, err := probeReady(t.Context(), "http://%zz/ready"); err == nil {
		t.Error("probeReady of a bad URL = nil, want an error")
	}
}

func TestReadyNeedsTheConfigurationOfTheAPI(t *testing.T) {
	t.Setenv("PORT", "http")

	if _, err := runReady(t.Context(), nil); err == nil || !strings.Contains(err.Error(), "PORT") {
		t.Errorf("runReady with a wrong PORT = %v, want its mistake", err)
	}
}

func TestReadyDoesNotFollowARedirect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Redirect(w, &http.Request{}, "http://elsewhere.example/ready", http.StatusFound)
	}))
	defer server.Close()

	if _, err := probeReady(t.Context(), server.URL+"/ready"); err == nil {
		t.Error("probeReady of a redirect = nil, want an error and no follow")
	}
}

func TestReadyCallsTheLoopbackForEveryAddress(t *testing.T) {
	for _, host := range []string{"", "0.0.0.0", "::"} {
		if got := loopbackHost(host); got != "127.0.0.1" {
			t.Errorf("loopbackHost(%q) = %q, want 127.0.0.1", host, got)
		}
	}

	if got := loopbackHost("db.internal"); got != "db.internal" {
		t.Errorf("loopbackHost(a host) = %q, want it unchanged", got)
	}
}
