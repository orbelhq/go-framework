package orbel

import (
	"net"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

// limited is the address of an API that lets a client keep one connection.
func limited(t *testing.T, proxies ...netip.Prefix) string {
	t.Helper()

	app := newApp(t, func(cfg *Config) { cfg.MaxConnectionsPerClient, cfg.TrustedProxies = 1, proxies })
	server := httptest.NewUnstartedServer(app)
	server.Config = app.httpServer("").Server
	server.Start()
	t.Cleanup(server.Close)

	return server.Listener.Addr().String()
}

// isServed tells whether GET /health answers on a new connection to the address, which stays open until close.
func isServed(t *testing.T, address string) (served bool, closes func()) {
	t.Helper()

	conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", address)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	// The server may close the connection before it reads.
	_, _ = conn.Write([]byte("GET /health HTTP/1.1\r\nHost: localhost\r\n\r\n"))
	read, _ := conn.Read(make([]byte, 1))

	return read == 1, func() { _ = conn.Close() }
}

func TestAClientKeepsNoMoreConnectionsThanTheLimit(t *testing.T) {
	address := limited(t)
	first, closeFirst := isServed(t, address)

	if second, _ := isServed(t, address); !first || second {
		t.Errorf("the connections are served = %t, %t, want only the first", first, second)
	}

	closeFirst()

	for range 500 {
		if third, _ := isServed(t, address); third {
			return
		}

		time.Sleep(10 * time.Millisecond)
	}

	t.Error("the place of a connection that closed is not given back")
}

func TestATrustedProxyHasNoLimitOfConnections(t *testing.T) {
	address := limited(t, netip.MustParsePrefix("127.0.0.0/8"))
	first, _ := isServed(t, address)

	if second, _ := isServed(t, address); !first || !second {
		t.Errorf("the connections of the proxy are served = %t, %t, want both", first, second)
	}
}

func TestWithoutALimitTheServerCountsNoConnection(t *testing.T) {
	if newApp(t, func(*Config) {}).limitConnections() != nil {
		t.Error("the server counts the connections")
	}
}

func TestANegativeLimitOfConnectionsIsRefused(t *testing.T) {
	app, err := New(Config{MaxConnectionsPerClient: -1}, func(*App) {})

	if app != nil || err == nil || err.Error() != "orbel: MaxConnectionsPerClient must not be negative: -1" {
		t.Errorf("New() = %v, %v, want the error of MaxConnectionsPerClient", app, err)
	}
}

func TestTheLimitOfConnectionsIsANumber(t *testing.T) {
	t.Setenv("MAX_CONNECTIONS_PER_CLIENT", "many")

	if _, err := LoadConfig(".env"); err == nil || !strings.Contains(err.Error(), "MAX_CONNECTIONS_PER_CLIENT") {
		t.Errorf("LoadConfig() = %v, want the error of MAX_CONNECTIONS_PER_CLIENT", err)
	}
}
