package orbel

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// pipeListener accepts the server ends of in-memory connections until it is closed.
type pipeListener struct {
	conns  chan net.Conn
	closed chan struct{}
	once   *sync.Once
}

// newPipeListener is a listener whose connections have ended at the end of the test: a closed connection ends in
// its own goroutine, after its handler, and a bubble of synctest ends only once it did.
func newPipeListener(t *testing.T) pipeListener {
	t.Helper()
	t.Cleanup(func() { time.Sleep(time.Second) })

	return pipeListener{conns: make(chan net.Conn), closed: make(chan struct{}), once: &sync.Once{}}
}

func (l pipeListener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.conns:
		return conn, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l pipeListener) Close() error {
	l.once.Do(func() { close(l.closed) })

	return nil
}

func (pipeListener) Addr() net.Addr { return &net.TCPAddr{} }

// send opens an in-memory connection to the listener and sends on it a request whose body is cut short, which the
// server reads only once its handler reads the body.
func (l pipeListener) send() {
	client, server := net.Pipe()
	l.conns <- server

	go func() { _, _ = client.Write([]byte("POST / HTTP/1.1\r\nHost: api\r\nContent-Length: 5\r\n\r\nab")) }()
}

// outlasting is a handler that waits until its request is cancelled, then works one more second.
type outlasting struct {
	started chan struct{}
	ended   time.Time
}

func (h *outlasting) ServeHTTP(_ http.ResponseWriter, r *http.Request) {
	close(h.started)
	<-r.Context().Done()
	time.Sleep(time.Second)
	h.ended = time.Now()
}

// reading is a handler that reads the body of its request.
type reading struct {
	started chan struct{}
	ended   time.Time
}

func (h *reading) ServeHTTP(_ http.ResponseWriter, r *http.Request) {
	close(h.started)
	_, _ = io.Copy(io.Discard, r.Body)
	h.ended = time.Now()
}

// serving serves one request of the handler on an in-memory listener, and returns once the handler started.
func serving(t *testing.T, handler http.Handler, started <-chan struct{}) (apiServer, pipeListener, <-chan error) {
	t.Helper()

	server := newApp(t, func(*Config) {}).httpServer("api")
	server.handlers.next = handler
	listener := newPipeListener(t)
	failed := serve(server, listener)
	listener.send()
	<-started

	return server, listener, failed
}

// serve serves on the listener in the background: the error of the server comes on failed.
func serve(server apiServer, listener net.Listener) (failed <-chan error) {
	served := make(chan error, 1)

	go func() { served <- server.Serve(listener) }()

	return served
}

func TestShutdownCancelsTheRequestsThatOutlastItAndWaitsForTheirHandlers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		handler := &outlasting{started: make(chan struct{})}
		server, _, failed := serving(t, handler, handler.started)
		ctx, cancel := context.WithCancel(t.Context())
		start := time.Now()
		cancel()
		err := waitServed(ctx, server, failed)

		if !errors.Is(err, context.DeadlineExceeded) || handler.ended.Sub(start) != 11*time.Second {
			t.Errorf("waitServed = %v, handler ended after %v; want the deadline, once the handler ended after 11s",
				err, handler.ended.Sub(start))
		}
	})
}

func TestAFailingServerWaitsForTheHandlersThatRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		handler := &outlasting{started: make(chan struct{})}
		server, listener, failed := serving(t, handler, handler.started)
		start := time.Now()
		_ = listener.Close()
		err := waitServed(t.Context(), server, failed)

		if !errors.Is(err, net.ErrClosed) || handler.ended.Sub(start) != time.Second {
			t.Errorf("waitServed = %v, handler ended after %v; want the error of the listener, once the handler "+
				"ended after 1s", err, handler.ended.Sub(start))
		}
	})
}

func TestADrainingServerWakesAHandlerThatReadsTheBody(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		handler := &reading{started: make(chan struct{})}
		server, listener, failed := serving(t, handler, handler.started)
		start := time.Now()
		_ = listener.Close()
		_ = waitServed(t.Context(), server, failed)

		if !handler.ended.Equal(start) {
			t.Errorf("the handler ended after %v, want at once", handler.ended.Sub(start))
		}
	})
}

func TestADrainingServerRefusesTheRequestsThatCome(t *testing.T) {
	called := false
	running := &handlers{next: http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true })}
	running.drain()
	response := httptest.NewRecorder()
	running.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))

	if response.Code != http.StatusServiceUnavailable || called {
		t.Errorf("status %d, handler called %v; want 503 without the handler", response.Code, called)
	}
}
