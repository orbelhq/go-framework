package strictlint

import (
	"fmt"
	"go/ast"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// layerPath reads the domain of a folder or of an import, and its layer if any: internal/users/application.
var layerPath = regexp.MustCompile(
	`^(?:.*/)?internal/([^/]+)(?:/(interfaces|application|domain|infrastructure)(?:/.*)?)?$`)

// refusedLayers are the layers of its own domain that each layer never imports. The façade of the domain, the package
// internal/<domain>, imports them all.
var refusedLayers = map[string][]string{
	"interfaces":     {"infrastructure"},
	"application":    {"interfaces"},
	"domain":         {"interfaces", "application", "infrastructure"},
	"infrastructure": {"interfaces", "application"},
}

// place is where a package stands: its domain, and its layer, empty for the façade of the domain.
type place struct {
	domain, layer string
}

func placeOf(path string) place {
	match := layerPath.FindStringSubmatch(path)
	if match == nil {
		return place{}
	}

	return place{domain: match[1], layer: match[2]}
}

// checkLayers reports each import of the file that enters another domain past its façade, or that goes against the
// order of the layers: interfaces, application, infrastructure, each of which may import domain.
func (w *walker) checkLayers(file *ast.File) {
	from := placeOf(folderOf(w.files.Position(file.Package).Filename))

	for _, spec := range file.Imports {
		w.checkImport(from, spec)
	}
}

// folderOf is the folder of a file, with slashes.
func folderOf(name string) string {
	return filepath.ToSlash(filepath.Dir(name))
}

// pathOf is the path that an import names.
func pathOf(spec *ast.ImportSpec) string {
	return strings.Trim(spec.Path.Value, "`\"")
}

func (w *walker) checkImport(from place, spec *ast.ImportSpec) {
	path := pathOf(spec)
	to := placeOf(path)

	if to.layer == "" {
		return
	}

	if problem := from.refuses(to); problem != "" {
		w.report(spec, "layers", path+" "+problem)
	}
}

// refuses tells why a package at this place never imports a layer, or nothing when it may.
func (p place) refuses(to place) string {
	if p.domain != to.domain {
		return "is a layer of another domain: import its façade, internal/" + to.domain
	}

	if slices.Contains(refusedLayers[p.layer], to.layer) {
		return fmt.Sprintf("is refused in %s: it knows nothing of %s", p.layer, to.layer)
	}

	return ""
}
