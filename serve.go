package orbel

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/orbelhq/go-framework/v2/config"
)

// pruneInterval is how often the cache removes its expired entries.
const pruneInterval = time.Hour

// Timeouts are how long the server waits, so that a slow client cannot hold a connection forever. Each one that is 0
// has its default; LoadConfig reads them in seconds.
type Timeouts struct {
	// ReadHeader is for the headers of a request (READ_HEADER_TIMEOUT), 10 seconds by default.
	ReadHeader time.Duration
	// Read is for the whole request, its body included (READ_TIMEOUT), 1 minute by default.
	Read time.Duration
	// Write is for the handler and its answer (WRITE_TIMEOUT), 1 minute by default.
	Write time.Duration
	// Idle is for the next request of a connection (IDLE_TIMEOUT), 2 minutes by default.
	Idle time.Duration
	// Shutdown is for the requests in flight once Run stops (SHUTDOWN_TIMEOUT), 10 seconds by default: give the
	// orchestrator that stops the process a little more.
	Shutdown time.Duration
}

// timeout is one of the Timeouts, with its setting and its default.
type timeout struct {
	name     string
	value    *time.Duration
	fallback time.Duration
}

// each lists the timeouts.
func (t *Timeouts) each() []timeout {
	return []timeout{
		{"READ_HEADER_TIMEOUT", &t.ReadHeader, 10 * time.Second},
		{"READ_TIMEOUT", &t.Read, time.Minute},
		{"WRITE_TIMEOUT", &t.Write, time.Minute},
		{"IDLE_TIMEOUT", &t.Idle, 2 * time.Minute},
		{"SHUTDOWN_TIMEOUT", &t.Shutdown, 10 * time.Second},
	}
}

// readTimeouts reads the settings of the timeouts.
func (c *Config) readTimeouts(env config.Env) error {
	settings := c.Timeouts.each()
	mistakes := make([]error, len(settings))

	for i, setting := range settings {
		*setting.value, mistakes[i] = readLifetime(env, setting.name, setting.fallback)
	}

	return errors.Join(mistakes...)
}

// withDefaults gives each timeout that is 0 its default.
func (t Timeouts) withDefaults() Timeouts {
	for _, setting := range t.each() {
		*setting.value = cmp.Or(*setting.value, setting.fallback)
	}

	return t
}

// check refuses a negative timeout, which net/http reads as none.
func (t Timeouts) check() error {
	var mistakes []error

	for _, setting := range t.each() {
		if *setting.value < 0 {
			mistakes = append(mistakes,
				fmt.Errorf("orbel: the timeout %s must not be negative: %s", setting.name, *setting.value))
		}
	}

	return errors.Join(mistakes...)
}

// Serve is the main function of an API: it reads the configuration of .env and the environment, builds the API that
// declare describes, and runs it until an interrupt or a SIGTERM, as Run says. Each configure changes what was read
// before the API is built, such as the Logger:
//
//	err := orbel.Serve(bootstrap.API, func(cfg *orbel.Config) { cfg.Logger = logger })
func Serve(declare func(app *App), configure ...func(cfg *Config)) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := LoadConfig(".env")
	if err != nil {
		return err
	}

	for _, change := range configure {
		change(&cfg)
	}

	app, err := New(cfg, declare)
	if err != nil {
		return err
	}

	return app.Run(ctx)
}

// Run serves the API on the Address of its configuration, 127.0.0.1:8000 by default, until ctx ends: then it lets
// the requests in flight finish, for up to Timeouts.Shutdown, 10 seconds by default, cancels those that are left,
// closes their connections and waits until their handlers return, and closes the database; when the server fails,
// it cancels the requests in flight at once, waits for their handlers and closes the database. A handler that
// ignores the cancel of its request holds Run until it returns. Only this computer reaches the API unless the
// Address says otherwise, such as 0.0.0.0:8000 in a container. Serve calls it for the main function of a project.
func (a *App) Run(ctx context.Context) error {
	if err := a.check(ctx); err != nil {
		return fmt.Errorf("orbel: what the API needs does not answer: %w", err)
	}

	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", a.config.Address)
	if err != nil {
		return err
	}

	return a.serveOn(ctx, listener)
}

// serveOn serves the API on the listener until ctx ends or the server fails, then shuts it down.
func (a *App) serveOn(ctx context.Context, listener net.Listener) error {
	ctx, cancel := context.WithCancel(ctx)
	server := a.httpServer(listener.Addr().String())
	tasks, failed := a.startTasks(ctx, server.Server, listener)
	a.config.Logger.InfoContext(ctx, "serving", "name", a.config.Name, "address", "http://"+listener.Addr().String())

	served := waitServed(ctx, server, failed)

	cancel()
	tasks.Wait()

	return errors.Join(served, a.Close())
}

// startTasks serves on the listener, prunes the cache and looks for the replica in the background: the error of the
// server comes on failed.
func (a *App) startTasks(
	ctx context.Context, server *http.Server, listener net.Listener,
) (tasks *sync.WaitGroup, failed <-chan error) {
	served := make(chan error, 1)
	tasks = &sync.WaitGroup{}
	tasks.Go(func() { served <- server.Serve(listener) })
	tasks.Go(func() { a.pruneCache(ctx, pruneInterval) })
	tasks.Go(func() { a.warnReplica(ctx) })

	return tasks, served
}

// waitServed waits until the server fails, or until ctx ends: then it shuts the server down. Either way it returns
// once no handler runs.
func waitServed(ctx context.Context, server apiServer, failed <-chan error) error {
	defer server.drain()

	return serveUntil(ctx, server, failed)
}

// serveUntil waits until the server fails, or until ctx ends: then it lets the requests in flight end for
// Timeouts.Shutdown.
func serveUntil(ctx context.Context, server apiServer, failed <-chan error) error {
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
		server.logger.InfoContext(ctx, "shutting down", "timeout", server.grace)

		timeout, stop := context.WithTimeout(context.WithoutCancel(ctx), server.grace)
		defer stop()

		return server.Shutdown(timeout)
	}
}

// apiServer is the HTTP server of the API, whose requests run under a context of their own, which abort cancels.
type apiServer struct {
	*http.Server

	abort    context.CancelFunc
	handlers *handlers
	// grace is how long the requests in flight have to end.
	grace  time.Duration
	logger *slog.Logger
}

// httpServer serves the API with timeouts, so that a slow client cannot hold a connection forever. The context of its
// requests is cancelled when the server drains, not when ctx ends, so that a shutdown lets them finish.
func (a *App) httpServer(address string) apiServer {
	requests, abort := context.WithCancel(context.Background())
	running := &handlers{next: a}

	timeouts := a.config.Timeouts
	server := &http.Server{
		Addr: address, Handler: running,
		ReadHeaderTimeout: timeouts.ReadHeader, ReadTimeout: timeouts.Read,
		WriteTimeout: timeouts.Write, IdleTimeout: timeouts.Idle,
		BaseContext: func(net.Listener) context.Context { return requests },
		ConnState:   a.limitConnections(),
	}

	return apiServer{
		Server: server, abort: abort, handlers: running, grace: timeouts.Shutdown, logger: a.config.Logger,
	}
}

// drain cancels the requests that are left, closes their connections, which wakes a handler that reads the body or
// writes to a client that no longer reads, and waits until their handlers return.
func (s apiServer) drain() {
	s.abort()
	_ = s.Close()
	s.handlers.drain()
}

// handlers counts the handlers that run, and starts no handler once the server drains.
type handlers struct {
	next     http.Handler
	mutex    sync.Mutex
	draining bool
	running  sync.WaitGroup
}

func (h *handlers) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !h.enter() {
		w.WriteHeader(http.StatusServiceUnavailable)

		return
	}

	defer h.running.Done()

	h.next.ServeHTTP(w, r)
}

// enter counts a handler that starts, unless the server drains.
func (h *handlers) enter() bool {
	h.mutex.Lock()
	defer h.mutex.Unlock()

	if !h.draining {
		h.running.Add(1)
	}

	return !h.draining
}

// drain refuses the requests that come, and waits until the handlers that run return.
func (h *handlers) drain() {
	h.mutex.Lock()
	h.draining = true
	h.mutex.Unlock()
	h.running.Wait()
}

// pruneCache removes what has expired at each interval while the API runs.
func (a *App) pruneCache(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for running := true; running; running = nextTick(ctx, ticker) {
		a.prune(ctx)
	}
}

// prune removes what has expired, and warns when it cannot while the API runs.
func (a *App) prune(ctx context.Context) {
	if err := a.Prune(ctx); err != nil && ctx.Err() == nil {
		a.config.Logger.WarnContext(ctx, "What has expired could not be removed.", "error", err)
	}
}

// nextTick waits for the next tick, and tells whether it came before ctx ended.
func nextTick(ctx context.Context, ticker *time.Ticker) bool {
	select {
	case <-ctx.Done():
		return false
	case <-ticker.C:
		return true
	}
}
