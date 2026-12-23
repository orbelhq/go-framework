package orbel

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

// newApp is the API of the configuration, which change modifies first.
func newApp(t *testing.T, change func(cfg *Config)) *App {
	t.Helper()

	cfg := Config{
		DatabaseURL: "sqlite:" + filepath.Join(t.TempDir(), "database.sqlite"),
		CachePath:   t.TempDir(), UploadPath: t.TempDir(),
		SessionLifetime: time.Hour, Logger: slog.New(slog.DiscardHandler),
	}
	change(&cfg)

	app, err := New(cfg, func(*App) {})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = app.Close() })

	return app
}

// brokenListener fails to accept a connection, as a listener whose socket was closed under the server.
type brokenListener struct{ net.Listener }

var errAccept = errors.New("accept failed")

func (brokenListener) Accept() (net.Conn, error) { return nil, errAccept }

func TestServingStopsOnTheErrorOfTheListener(t *testing.T) {
	app := newApp(t, func(*Config) {})
	serveErr := app.serveOn(t.Context(), brokenListener{localListener(t)})
	pingErr := app.db.PingContext(t.Context())
	got := []bool{errors.Is(serveErr, errAccept), strings.Contains(fmt.Sprint(pingErr), "closed")}

	if !slices.Equal(got, []bool{true, true}) {
		t.Errorf("serveOn() = %v, Ping() = %v, want the error of Accept and the database closed", serveErr, pingErr)
	}
}

// localListener listens on a free port of the loopback, until the end of the test.
func localListener(t *testing.T) net.Listener {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	return listener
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

// warnings counts the warnings of a cache entry that could not be removed.
func (b *syncBuffer) warnings() int {
	return strings.Count(b.String(), "could not be removed")
}

func TestTheCacheIsPrunedAtEachIntervalAndFailuresAreLogged(t *testing.T) {
	var (
		logs syncBuffer
		wait sync.WaitGroup
	)

	logger := slog.New(slog.NewTextHandler(&logs, nil))
	app := newApp(t, func(cfg *Config) { cfg.Logger, cfg.CachePath = logger, fileAsFolder(t) })

	// The pruning stops with the context of the test, before the cleanups run.
	wait.Go(func() { app.pruneCache(t.Context(), time.Millisecond) })
	t.Cleanup(wait.Wait)

	if warnings := waitForWarnings(&logs, 2, 2*time.Second); warnings < 2 {
		t.Fatalf("logs = %s, want a warning at each interval", logs.String())
	}
}

// waitForWarnings waits until the logs hold the count of warnings, or until the timeout, and gives the warnings.
func waitForWarnings(logs *syncBuffer, count int, timeout time.Duration) int {
	for deadline := time.Now().Add(timeout); logs.warnings() < count && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}

	return logs.warnings()
}

// fileAsFolder is the path of an empty file, where a folder is expected.
func fileAsFolder(t *testing.T) string {
	t.Helper()

	file := filepath.Join(t.TempDir(), "cache")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	return file
}

func TestTheServerTimesOutAsItsConfigurationSays(t *testing.T) {
	server := newApp(t, func(cfg *Config) {
		cfg.Timeouts = Timeouts{ReadHeader: 1, Read: 2, Write: 3, Idle: 4, Shutdown: 5}
	}).httpServer("api")
	got := []time.Duration{
		server.ReadHeaderTimeout, server.ReadTimeout, server.WriteTimeout, server.IdleTimeout, server.grace,
	}

	if !slices.Equal(got, []time.Duration{1, 2, 3, 4, 5}) {
		t.Errorf("timeouts = %v, want those of the configuration", got)
	}
}

func TestTheServerTimesOutASlowClient(t *testing.T) {
	server := newApp(t, func(*Config) {}).httpServer("127.0.0.1:8000")
	got := []time.Duration{server.ReadHeaderTimeout, server.ReadTimeout, server.WriteTimeout, server.IdleTimeout,
		server.grace}
	want := []time.Duration{10 * time.Second, time.Minute, time.Minute, 2 * time.Minute, 10 * time.Second}

	if !slices.Equal(got, want) {
		t.Errorf("timeouts = %v, want %v", got, want)
	}
}

func TestAServerSaysThatItStops(t *testing.T) {
	var log syncBuffer

	app := newApp(t, func(cfg *Config) {
		cfg.Logger, cfg.Timeouts.Shutdown = slog.New(slog.NewTextHandler(&log, nil)), 3*time.Second
	})
	ctx, stop := context.WithCancel(t.Context())
	stop()

	err := app.serveOn(ctx, localListener(t))
	if err != nil || !strings.Contains(log.String(), `"shutting down" timeout=3s`) {
		t.Errorf("serveOn() = %v and log = %s, want a line when it stops", err, log.String())
	}
}
