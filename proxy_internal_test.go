package orbel

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTheClientIPIsReadFromTrustedProxiesOnly(t *testing.T) {
	proxies, err := trustedProxies("10.0.0.0/8, 192.0.2.1")
	if err != nil {
		t.Fatal(err)
	}

	app := &App{config: Config{TrustedProxies: proxies}}

	for _, test := range []struct{ remote, forwarded, want string }{
		{"203.0.113.9:4000", "198.51.100.7", "203.0.113.9"},
		{"192.0.2.1:4000", "", "192.0.2.1"},
		{"192.0.2.1:4000", "198.51.100.7", "198.51.100.7"},
		{"192.0.2.1:4000", "6.6.6.6, 198.51.100.7, 10.1.2.3", "198.51.100.7"},
		{"192.0.2.1:4000", "10.9.9.9, 10.1.2.3", "10.9.9.9"},
		{"192.0.2.1:4000", "198.51.100.7, not-an-ip", "192.0.2.1"},
		{"[::ffff:192.0.2.1]:4000", "2001:db8::1", "2001:db8::1"},
		{"192.0.2.1", "198.51.100.7", "198.51.100.7"},
		{"@", "198.51.100.7", "invalid IP"},
	} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		r.RemoteAddr = test.remote

		if test.forwarded != "" {
			r.Header.Set("X-Forwarded-For", test.forwarded)
		}

		if got := app.clientIP(r).String(); got != test.want {
			t.Errorf("clientIP(%s, X-Forwarded-For %q) = %s, want %s", test.remote, test.forwarded, got, test.want)
		}
	}
}

func TestTrustedProxiesRefusesAWrongEntry(t *testing.T) {
	if _, err := trustedProxies("10.0.0.0/8,proxy.local"); err == nil {
		t.Error("trustedProxies accepted a host name")
	}

	if proxies, err := trustedProxies(""); err != nil || len(proxies) != 0 {
		t.Errorf("trustedProxies(\"\") = %v, %v, want none", proxies, err)
	}
}
