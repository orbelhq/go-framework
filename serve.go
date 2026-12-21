package orbel

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/orbelhq/go-framework/problem"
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
// the requests in flight finish, for up to 10 seconds, and closes the database. Only this computer reaches the API
// unless the Address says otherwise, such as 0.0.0.0:8000 in a container. The main function stops it on an
// interrupt or SIGTERM:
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
	tasks, failed := a.startTasks(ctx, server, listener)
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

// waitServed waits until the server fails, or until ctx ends: then it shuts the server down.
func waitServed(ctx context.Context, server *http.Server, failed <-chan error) error {
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
		shutdown, stop := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer stop()

		return server.Shutdown(shutdown)
	}
}

// server serves the API with timeouts, so that a slow client cannot hold a connection forever.
func (a *App) server(address string) *http.Server {
	host, _, _ := net.SplitHostPort(address)

	return &http.Server{
		Addr:              address,
		Handler:           a.handlerOn(loopback(host)),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
}

// handlerOn is the handler of the server: in debug, it only answers this computer on a local address, and warns
// on another one.
func (a *App) handlerOn(local bool) http.Handler {
	if !a.config.Debug {
		return a
	}

	if local {
		return a.localOnly()
	}

	a.config.Logger.Warn("Debug (APP_DEBUG) shows /docs, /openapi.json and the internal errors to every network: " +
		"turn it off (APP_ENV=production), or listen on 127.0.0.1 (HOST)")

	return a
}

// localOnly answers 421 to a request whose Host is not this computer: in debug on 127.0.0.1, a page of another
// site whose DNS name was rebound to 127.0.0.1 can never read the API, its /docs or its errors. Out of debug, a
// proxy of the same computer may forward any Host.
func (a *App) localOnly() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}

		if !loopback(host) {
			r = withRequestID(w, r)
			a.writeError(w, r, problem.New(http.StatusMisdirectedRequest, "This API only answers on localhost."))

			return
		}

		a.ServeHTTP(w, r)
	})
}

// loopback tells whether the host is this computer: localhost or a loopback address.
func loopback(host string) bool {
	address, err := netip.ParseAddr(strings.Trim(host, "[]"))

	return strings.EqualFold(host, "localhost") || err == nil && address.Unmap().IsLoopback()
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
