package orbel

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestTheClientIPIsReadFromTrustedProxiesOnly(t *testing.T) {
	proxies, err := trustedProxies("10.0.0.0/8, 192.0.2.1")
	if err != nil {
		t.Fatal(err)
	}

	app := &App{config: Config{TrustedProxies: proxies}}

	for _, test := range []forwarding{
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
		test.readBy(t, app)
	}
}

// forwarding is a request from a remote address, forwarded for clients, and the client IP the API reads in it.
type forwarding struct{ remote, forwarded, want string }

// readBy fails the test unless the API reads the client IP of the forwarding.
func (f forwarding) readBy(t *testing.T, app *App) {
	t.Helper()

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	r.RemoteAddr = f.remote

	if f.forwarded != "" {
		r.Header.Set("X-Forwarded-For", f.forwarded)
	}

	if got := app.clientIP(r).String(); got != f.want {
		t.Errorf("clientIP(%s, X-Forwarded-For %q) = %s, want %s", f.remote, f.forwarded, got, f.want)
	}
}

func TestTrustedProxiesRefusesAWrongEntry(t *testing.T) {
	_, wrong := trustedProxies("10.0.0.0/8,proxy.local")
	none, empty := trustedProxies("")

	// A host name is refused; an empty list is no proxy.
	if got := []any{wrong != nil, empty, len(none)}; !reflect.DeepEqual(got, []any{true, nil, 0}) {
		t.Errorf("refused, error and length of none = %v, want true, nil, 0", got)
	}
}
