package orbel

import (
	"maps"
	"slices"
)

// Domains are the domains of an API by their name, each with its entries: the functions that give its routes, by the
// version from which each one answers. The file bootstrap/domains_gen.go holds those of a project.
type Domains map[string]map[int]func(app *App) Routes

// Versions opens the versions of the API, from 1 to last: /v1 and /v2 for app.Versions(2). A domain without an entry
// for a version answers in it as in the one before. An API that does not call it has version 1 alone.
func (a *App) Versions(last int) {
	a.mustDeclare("Versions")

	if last < 1 || len(a.versions) > 0 {
		a.refuse("app.Versions(%d) is below 1, or after a version", last)
	}

	for n := range last {
		a.versions[n+1] = &version{}
	}
}

// Domains serves each domain in every version that is open, in the order of their names: the entry of the version, or
// else the last one before it. Each entry is called once, whatever the number of versions that it serves.
func (a *App) Domains(domains Domains) {
	a.mustDeclare("Domains")

	open := a.openVersions()
	served := make([][]Routes, len(open))

	for _, name := range slices.Sorted(maps.Keys(domains)) {
		for i, routes := range a.routesIn(open, domains[name]) {
			served[i] = append(served[i], routes)
		}

		a.addPending(domains[name])
	}

	for i, n := range open {
		a.mount(versioned(n), served[i])
	}
}

// openVersions are the versions of the domains, from 1 to the last one: 1 alone when the project says nothing.
func (a *App) openVersions() []int {
	if len(a.versions) == 0 {
		a.Versions(1)
	}

	open := slices.Sorted(maps.Keys(a.versions))
	if last := open[len(open)-1]; last != len(open) {
		a.refuse("a version before %d is not open: call app.Versions(%d) in place of app.Version", last, last)
	}

	return open
}

// routesIn are the routes of a domain in each of the versions, none before its first entry.
func (a *App) routesIn(versions []int, entries map[int]func(app *App) Routes) []Routes {
	served := make([]Routes, len(versions))

	var last Routes

	for i, n := range versions {
		if entry := entries[n]; entry != nil {
			last = entry(a)
		}

		served[i] = last
	}

	return served
}

// addPending keeps the names of the entries whose version is not open.
func (a *App) addPending(entries map[int]func(app *App) Routes) {
	for _, n := range slices.Sorted(maps.Keys(entries)) {
		if a.versions[n] == nil {
			a.pending = append(a.pending, nameOf(entries[n]))
		}
	}
}

// Pending are the entries of the domains that answer nobody, such as users.RoutesV2, as app.Versions does not open
// their version yet.
func (a *App) Pending() []string {
	return append([]string{}, a.pending...)
}
