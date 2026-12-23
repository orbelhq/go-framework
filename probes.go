package orbel

import (
	"context"
	"net/http"
	"time"

	"github.com/orbelhq/go-framework/v2/problem"
)

// readyTimeout is how long GET /ready waits for the database.
const readyTimeout = 5 * time.Second

// probes are the entry points of a load balancer or an orchestrator, which calls them by the address of the API.
func (a *App) probes() map[string]http.HandlerFunc {
	return map[string]http.HandlerFunc{"/health": a.serveHealth, "/ready": a.serveReady}
}

// isProbe tells whether the request is GET or HEAD on a probe.
func isProbe(r *http.Request) bool {
	return isReadMethod(r.Method) && (r.URL.Path == "/health" || r.URL.Path == "/ready")
}

// serveHealth answers GET /health: the process answers.
func (a *App) serveHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	a.writeJSON(w, r, map[string]any{"data": map[string]string{"status": "ok"}})
}

// serveReady answers GET /ready: 503 while the database does not answer, so that no request is sent to the instance.
func (a *App) serveReady(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
	defer cancel()

	if err := a.db.PingContext(ctx); err != nil {
		w.Header().Set("Cache-Control", "no-store")
		a.writeError(w, r, problem.New(http.StatusServiceUnavailable, "The storage does not answer.").WithCause(err))

		return
	}

	a.serveHealth(w, r)
}
