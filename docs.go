package orbel

import (
	"embed"
	"net/http"
)

// docsFiles are the page of /docs and its style and script, served as files so that the page runs no inline code.
//
//go:embed docs
var docsFiles embed.FS

// docsAssets are the files of /docs by path.
var docsAssets = map[string]string{
	"/docs":          "docs/index.html",
	"/docs/docs.css": "docs/docs.css",
	"/docs/docs.js":  "docs/docs.js",
}

// serveOpenAPI answers GET /openapi.json with the OpenAPI document, in debug only.
func (a *App) serveOpenAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	a.writeJSON(w, r, http.StatusOK, a.OpenAPI())
}

// serveDocs answers GET /docs and its files with a page to read and try the routes, in debug only.
func (a *App) serveDocs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; "+
		"connect-src 'self'; frame-ancestors 'none'")
	http.ServeFileFS(w, r, docsFiles, docsAssets[r.URL.Path])
}
