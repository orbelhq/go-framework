package console_test

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/orbelhq/go-framework/v2/console"
)

// anyPort sets PORT to a free one, and returns the address of the server.
func anyPort(t *testing.T) string {
	t.Helper()

	var config net.ListenConfig

	listener, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = listener.Close() }()

	address := listener.Addr().String()
	_, port, _ := net.SplitHostPort(address)
	t.Setenv("PORT", port)

	return address
}

// waitServing waits until the server takes a connection, or fails the test when the command ends first.
func waitServing(t *testing.T, address string, done <-chan int) {
	t.Helper()

	for !accepts(t.Context(), address) {
		select {
		case code := <-done:
			t.Fatalf("serve stopped with %d before serving", code)
		case <-time.After(time.Millisecond):
		}
	}
}

func accepts(ctx context.Context, address string) bool {
	var dialer net.Dialer

	connection, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return false
	}

	return connection.Close() == nil
}

// background runs the command in its own goroutine; its exit code comes on the channel.
func background(command func() int) <-chan int {
	done := make(chan int, 1)

	go func() { done <- command() }()

	return done
}

func TestServeStopsWithZeroWhenTheContextEnds(t *testing.T) {
	emptyFolder(t)

	address := anyPort(t)
	ctx, stop := context.WithCancel(t.Context())
	server := console.New(api, []string{"serve"}).WithOutputs(io.Discard, io.Discard)
	done := background(func() int { return server.Run(ctx) })

	waitServing(t, address, done)
	stop()

	if code := <-done; code != 0 {
		t.Errorf("serve = %d, want 0", code)
	}
}

func TestServeReportsAnAddressItCannotListenOn(t *testing.T) {
	emptyFolder(t)
	t.Setenv("HOST", "256.0.0.1")
	command("serve").fails(t, 1, "256.0.0.1")
}
