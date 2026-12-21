package orbel

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/orbelhq/go-framework/cache"
	"github.com/orbelhq/go-framework/config"

	_ "modernc.org/sqlite"
)

// brokenListener fails to accept a connection, as a listener whose socket was closed under the server.
type brokenListener struct{ net.Listener }

var errAccept = errors.New("accept failed")

func (brokenListener) Accept() (net.Conn, error) { return nil, errAccept }

func TestServingStopsOnTheErrorOfTheListener(t *testing.T) {
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = listener.Close() }()

	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}

	app := &App{Log: slog.New(slog.DiscardHandler), Cache: cache.New(t.TempDir()), Env: config.Env{}, DB: db}

	if err := app.serveOn(t.Context(), brokenListener{listener}); !errors.Is(err, errAccept) {
		t.Errorf("serveOn() = %v, want the error of Accept", err)
	}

	if err := db.PingContext(t.Context()); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Errorf("Ping() = %v, want the database closed", err)
	}
}

// syncBuffer is a log destination that the pruning goroutine and the test share.
type syncBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buffer.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buffer.String()
}

func TestTheCacheIsPrunedAtEachIntervalAndFailuresAreLogged(t *testing.T) {
	notADir := filepath.Join(t.TempDir(), "cache")

	if err := os.WriteFile(notADir, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	var logs syncBuffer

	app := &App{Log: slog.New(slog.NewTextHandler(&logs, nil)), Cache: cache.New(notADir)}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})

	go func() {
		app.pruneCache(ctx, time.Millisecond)
		close(done)
	}()

	for deadline := time.Now().Add(2 * time.Second); strings.Count(logs.String(), "could not be removed") < 2; {
		if time.Now().After(deadline) {
			t.Fatalf("logs = %s, want a warning at each interval", logs.String())
		}

		time.Sleep(time.Millisecond)
	}

	cancel()
	<-done
}

func TestTheServerTimesOutASlowClient(t *testing.T) {
	server := (&App{}).server("127.0.0.1:8000")
	got := []time.Duration{server.ReadHeaderTimeout, server.ReadTimeout, server.WriteTimeout, server.IdleTimeout}
	want := []time.Duration{10 * time.Second, time.Minute, time.Minute, 2 * time.Minute}

	if !slices.Equal(got, want) {
		t.Errorf("timeouts = %v, want %v", got, want)
	}
}
