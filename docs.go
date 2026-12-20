package orbel

import (
	_ "embed"
	"encoding/hex"
	"net/http"
	"strings"
)

//go:embed docs.html
var docsPage string

// serveDocs answers GET /openapi.json with the OpenAPI document and GET /docs with a page to read and try the
// routes, in debug only. It returns false for any other request.
func (a *App) serveDocs(w http.ResponseWriter, r *http.Request) bool {
	if !a.Debug || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		return false
	}

	switch r.URL.Path {
	case "/openapi.json":
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, "application/json", a.OpenAPI())
	case "/docs":
		nonce := hex.EncodeToString(randomBytes(16))
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+nonce+
			"'; style-src 'nonce-"+nonce+"'; connect-src 'self'")
		_, _ = w.Write([]byte(strings.ReplaceAll(docsPage, "{{nonce}}", nonce)))
	default:
		return false
	}

	return true
}
