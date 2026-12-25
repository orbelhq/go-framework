package orbel

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/orbelhq/go-framework/v3/problem"
)

// readyTimeout is how long GET /ready and the start of the server wait for what the API needs.
const readyTimeout = 5 * time.Second

// Check tells whether a service that the API needs answers. It ends when ctx does.
type Check func(ctx context.Context) error

// Checks adds what the API needs besides its database:
//
//	app.Checks(queue.Ping)
//
// The server does not start when one returns an error, and GET /ready answers 503 for as long as it does.
func (a *App) Checks(checks ...Check) {
	a.mustDeclare("Checks")
	a.checks = append(a.checks, checks...)
}

// check runs the checks of the project until one fails, for readyTimeout at most.
func (a *App) check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, readyTimeout)
	defer cancel()

	for _, check := range a.checks {
		if err := check(ctx); err != nil {
			return err
		}
	}

	return nil
}

// warnReplica warns in the log when the replica does not answer as the server starts, which waits for nothing: only the
// routes that read the replica need it.
func (a *App) warnReplica(ctx context.Context) {
	if a.replica == a.db {
		return
	}

	pinged, cancel := context.WithTimeout(ctx, readyTimeout)
	defer cancel()

	if err := a.replica.PingContext(pinged); err != nil && ctx.Err() == nil {
		a.config.Logger.WarnContext(ctx, "the replica does not answer", "error", loggable(err))
	}
}

// readiness is what GET /ready answers: Database is read_only while the database refuses the writes, and left out
// otherwise. The API stays ready, for its reads, while its writes answer 503.
type readiness struct {
	Status   string `json:"status"`
	Database string `json:"database,omitempty"`
}

// ready is the readiness of the API, or the 503 of one whose database, or what it needs besides, does not answer.
func (a *App) ready(ctx context.Context) (readiness, error) {
	onlyReads, err := a.db.OnlyReads(ctx)
	if err != nil {
		return readiness{}, problem.New(http.StatusServiceUnavailable, "The storage does not answer.").WithCause(err)
	}

	if a.onlyReads.Swap(onlyReads) != onlyReads {
		a.config.Logger.WarnContext(ctx, "the database changed its state", "read_only", onlyReads)
	}

	if err := a.check(ctx); err != nil {
		return readiness{}, problem.New(http.StatusServiceUnavailable, "What the API needs does not answer.").WithCause(err)
	}

	if onlyReads {
		return readiness{Status: "ok", Database: "read_only"}, nil
	}

	return readiness{Status: "ok"}, nil
}

// probes are the entry points of a load balancer or an orchestrator, which calls them by the address of the API.
func (a *App) probes() map[string]http.HandlerFunc {
	return map[string]http.HandlerFunc{"/health": a.serveHealth, "/ready": a.serveReady}
}

// isProbe tells whether the request is GET or HEAD on a probe.
func isProbe(r *http.Request) bool {
	return isReadMethod(r.Method) && slices.Contains([]string{"/health", "/ready"}, barePath(r))
}

// serveHealth answers GET /health: the process answers.
func (a *App) serveHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	a.writeJSON(w, r, map[string]any{"data": map[string]string{"status": "ok"}})
}

// serveReady answers GET /ready: 503 while the API cannot answer, so that no request is sent to the instance.
func (a *App) serveReady(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
	defer cancel()

	w.Header().Set("Cache-Control", "no-store")

	state, err := a.ready(ctx)
	if err != nil {
		a.writeError(w, r, err)

		return
	}

	a.writeJSON(w, r, map[string]any{"data": state})
}
