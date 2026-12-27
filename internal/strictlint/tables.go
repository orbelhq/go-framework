package strictlint

import (
	"go/ast"
	"go/types"
	"path/filepath"
	"slices"
	"strings"
)

// reach is what a file may do with the tables.
type reach int

const (
	// opens is any file that may open them.
	opens reach = iota
	// hands is one that gives the database to what opens them.
	hands
	// closed is one that never sees them.
	closed
)

// The reach of the files of a domain by their name, and of those of its layers. A file of another name opens the
// tables, or answers requests, never both.
var (
	reaches = map[string]reach{
		"routes.go": hands, "jobs.go": hands, "module.go": hands,
		"handler.go": closed, "params.go": closed, "response.go": closed, "service.go": opens,
	}
	layerReaches = map[string]reach{"domain": closed, "application": closed, "interfaces": closed, "infrastructure": opens}
)

// filePlace is a file of the project: its domain and its layer, or neither, and what it may do with the tables.
type filePlace struct {
	place

	// name is that of a file beside the layers, where it says the role.
	name  string
	reach reach
	// isFree tells that the name of the file says no role, and that it may open the tables: what it declares may lead
	// there.
	isFree bool
}

// tableCheck checks what each file does with the tables.
type tableCheck struct {
	project *project
	places  map[string]filePlace
	stores  stores
}

// newTableCheck reads the place of each file, then what leads to the tables.
func newTableCheck(p *project) *tableCheck {
	c := &tableCheck{project: p, places: map[string]filePlace{}}

	for _, source := range p.sources {
		if at, ok := source.place(); ok {
			c.places[source.name] = at
		}
	}

	var declared []declaration

	for _, source := range p.sources {
		if c.places[source.name].isFree {
			declared = append(declared, c.declarationsOf(source)...)
		}
	}

	c.stores = leading(declared)
	c.addPorts()

	return c
}

// place is the place of the file: false for one that no rule holds, such as a program of cmd/.
func (t typedFile) place() (filePlace, bool) {
	folder := strings.TrimPrefix(filepath.ToSlash(t.Dir), filepath.ToSlash(t.Module.Dir)+"/")
	at := filePlace{place: placeOf(folder)}

	if at.domain == "" {
		return at.shared(folder)
	}

	if at.layer == "" {
		at.name = filepath.Base(t.name)
	}

	return at.reaching(t), true
}

// reaching is the place with what its file may do with the tables: its layer or its name says it, or whether it answers
// requests.
func (f filePlace) reaching(file typedFile) filePlace {
	known, ok := f.known()

	switch {
	case ok:
		f.reach, f.isFree = known, f.layer == "infrastructure"
	case file.answersHTTP():
		f.reach = hands
	default:
		f.isFree = true
	}

	return f
}

// shared is the place of a file out of the domains: what starts the API gives the database, and a seed fills it.
func (f filePlace) shared(folder string) (filePlace, bool) {
	if bootstrapPath.MatchString(folder) {
		f.reach = hands

		return f, true
	}

	return f, folder == "database" || strings.HasPrefix(folder, "database/")
}

// known is the reach of the file by its layer or by its name.
func (f filePlace) known() (reach, bool) {
	if known, ok := layerReaches[f.layer]; ok || f.layer != "" {
		return known, ok
	}

	if roleOf(f.place, f.name).name == model.name {
		return closed, true
	}

	known, ok := reaches[f.name]

	return known, ok
}

// placeOf is the place of the file that declares the name.
func (c *tableCheck) placeOf(object types.Object) filePlace {
	return c.places[c.project.files.PositionFor(object.Pos(), false).Filename]
}

// run reports each line that uses the tables against the role of its file.
func (c *tableCheck) run() {
	for _, source := range c.project.sources {
		if at, ok := c.places[source.name]; ok {
			read := &fileTables{tableCheck: c, from: source, at: at, lines: map[int]bool{}}
			read.checkClients()
			ast.PreorderStack(source.syntax, nil, read.visit)
		}
	}
}

// reachesDatabase tells whether the package, neither of the project nor of the core, uses database/sql. The rule of the
// imports refuses the libraries that it knows.
func (l listedPackage) reachesDatabase() bool {
	isOutside := l.DepOnly && !l.Standard && !isUnder(l.ImportPath, append([]string{orbelPackage}, libraries...))

	return isOutside && slices.Contains(l.Imports, sqlPackage)
}

// answers tells whether the file answers the requests.
func (f filePlace) answers() bool {
	return f.layer == "interfaces" || f.layer == "" && f.reach != opens && f.name != "module.go"
}
