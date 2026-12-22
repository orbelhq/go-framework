package strictlint_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/internal/strictlint"
)

// everyLayer imports each layer of the domain users, one by line from line 4 on, and two packages of no layer.
const everyLayer = `package p

import (
	_ "app/internal/users/interfaces"
	_ "app/internal/users/application"
	_ "app/internal/users/domain"
	_ "app/internal/users/infrastructure"
	_ "app/internal/users"
	_ "net/http"
)
`

func TestALayerImportsOnlyTheLayersUnderIt(t *testing.T) {
	for layer, refused := range map[string][]string{
		"interfaces":     {"infrastructure"},
		"application":    {"interfaces"},
		"domain":         {"interfaces", "application", "infrastructure"},
		"infrastructure": {"interfaces", "application"},
	} {
		t.Run(layer, func(t *testing.T) {
			refusesLayers(t, "internal/users/"+layer, refused, "is refused in "+layer+": it knows nothing of ")
		})
	}
}

func TestTheFacadeImportsEveryLayer(t *testing.T) {
	refusesLayers(t, "internal/users", nil, "")
}

func TestOtherPackagesImportTheFacadeOnly(t *testing.T) {
	every := []string{"interfaces", "application", "domain", "infrastructure"}

	for _, folder := range []string{"routes", "internal/orders", "internal/orders/application"} {
		t.Run(folder, func(t *testing.T) {
			refusesLayers(t, folder, every, "is a layer of another domain: import its façade, internal/users")
		})
	}
}

// refusesLayers fails the test unless a file of the folder that imports every layer of the users has a finding for
// each refused one, in their order, that holds the reason.
func refusesLayers(t *testing.T, folder string, refused []string, reason string) {
	t.Helper()

	root := t.TempDir()
	writeFiles(t, root, everyLayer, filepath.Join(folder, "every.go"))
	findings, err := strictlint.CheckDir(root)

	if err != nil || !slices.EqualFunc(findings, refused, refuses(reason)) {
		t.Errorf("findings in %s = %q, %v; want %q refused: %s", folder, format(findings), err, refused, reason)
	}
}

// refuses tells whether a finding refuses the import of a layer for the reason.
func refuses(reason string) func(finding strictlint.Finding, layer string) bool {
	return func(finding strictlint.Finding, layer string) bool {
		return finding.Rule == "layers" && strings.HasPrefix(finding.Message, "app/internal/users/"+layer+" "+reason)
	}
}
