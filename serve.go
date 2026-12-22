package orbel

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"
)

// The timeouts of the server, so that a slow client cannot hold a connection forever, and how often the cache
// removes its expired entries.
const (
	readHeaderTimeout = 10 * time.Second
	readTimeout       = time.Minute
	writeTimeout      = time.Minute
	idleTimeout       = 2 * time.Minute
	shutdownTimeout   = 10 * time.Second
	pruneInterval     = time.Hour
)

// Run serves the API on the Address of its configuration, 127.0.0.1:8000 by default, until ctx ends: then it lets
// the requests in flight finish, for up to 10 seconds, cancels those that are left, closes their connections and
// waits until their handlers return, and closes the database; when the server fails, it cancels the requests in
// flight at once, waits for their handlers and closes the database. A handler that ignores the cancel of its request
// holds Run until it returns. Only this computer reaches the API unless the
// Address says otherwise, such as 0.0.0.0:8000 in a container. The main function stops it on an interrupt or
// SIGTERM:
//
//	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
//	defer stop()
//	err := app.Run(ctx)
func (a *App) Run(ctx context.Context) error {
	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", a.config.Address)
	if err != nil {
		return err
	}

	return a.serveOn(ctx, listener)
}

// serveOn serves the API on the listener until ctx ends or the server fails, then shuts it down.
func (a *App) serveOn(ctx context.Context, listener net.Listener) error {
	ctx, cancel := context.WithCancel(ctx)
	server := a.server(listener.Addr().String())
	tasks, failed := a.startTasks(ctx, server.Server, listener)
	a.config.Logger.InfoContext(ctx, "serving", "name", a.config.Name, "address", "http://"+listener.Addr().String())

	served := waitServed(ctx, server, failed)

	cancel()
	tasks.Wait()

	return errors.Join(served, a.closeDB())
}

// startTasks serves on the listener and prunes the cache in the background: the error of the server comes on
// failed.
func (a *App) startTasks(
	ctx context.Context, server *http.Server, listener net.Listener,
) (tasks *sync.WaitGroup, failed <-chan error) {
	served := make(chan error, 1)
	tasks = &sync.WaitGroup{}
	tasks.Go(func() { served <- server.Serve(listener) })
	tasks.Go(func() { a.pruneCache(ctx, pruneInterval) })

	return tasks, served
}

// waitServed waits until the server fails, or until ctx ends: then it shuts the server down. Either way it returns
// once no handler runs.
func waitServed(ctx context.Context, server apiServer, failed <-chan error) error {
	defer server.drain()

	return serveUntil(ctx, server, failed)
}

// serveUntil waits until the server fails, or until ctx ends: then it lets the requests in flight end for
// shutdownTimeout.
func serveUntil(ctx context.Context, server apiServer, failed <-chan error) error {
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
		timeout, stop := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer stop()

		return server.Shutdown(timeout)
	}
}

// apiServer is the HTTP server of the API, whose requests run under a context of their own, which abort cancels.
type apiServer struct {
	*http.Server

	abort    context.CancelFunc
	handlers *handlers
}

// server serves the API with timeouts, so that a slow client cannot hold a connection forever. The context of its
// requests is cancelled when the server drains, not when ctx ends, so that a shutdown lets them finish.
func (a *App) server(address string) apiServer {
	requests, abort := context.WithCancel(context.Background())
	running := &handlers{next: a}

	return apiServer{&http.Server{
		Addr:              address,
		Handler:           running,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		BaseContext:       func(net.Listener) context.Context { return requests },
	}, abort, running}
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

// pruneCache removes the expired entries of the cache at each interval while the API runs.
func (a *App) pruneCache(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for running := true; running; running = nextTick(ctx, ticker) {
		a.prune(ctx)
	}
}

// prune removes the expired entries of the cache, and warns when it cannot while the API runs.
func (a *App) prune(ctx context.Context) {
	if err := a.cache.Prune(ctx); err != nil && ctx.Err() == nil {
		a.config.Logger.WarnContext(ctx, "The expired entries of the cache could not be removed.", "error", err)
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

func (a *App) closeDB() error {
	if a.db == nil {
		return nil
	}

	return a.db.Close()
}
