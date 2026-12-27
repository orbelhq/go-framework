package orbel_test

import (
	"slices"
	"testing"

	orbel "github.com/orbelhq/go-framework/v3"
)

// orders and usersV2 are the entries of two domains.
func orders(*orbel.App) orbel.Routes { return orbel.Routes{orbel.Get("/orders", ok)} }

func usersV2(*orbel.App) orbel.Routes { return orbel.Routes{orbel.Get("/people", ok)} }

func TestADomainIsOpenedOnceWhateverTheVersionsThatItServes(t *testing.T) {
	opened := 0
	app := built(t, func(app *orbel.App) {
		app.Versions(3)
		app.Domains(orbel.Domains{"orders": {1: func(app *orbel.App) orbel.Routes {
			opened++

			return orders(app)
		}}})
	})

	paths := make([]string, 0, 3)
	for route := range app.Endpoints() {
		paths = append(paths, route.Path)
	}

	if want := []string{"/v1/orders", "/v2/orders", "/v3/orders"}; opened != 1 || !slices.Equal(paths, want) {
		t.Errorf("the domain is opened %d times for %v, want once for %v", opened, paths, want)
	}
}

func TestAnEntryIsPendingUntilItsVersionIsOpen(t *testing.T) {
	domains := orbel.Domains{"orders": {1: orders}, "users": {2: usersV2}}

	closed := built(t, func(app *orbel.App) { app.Domains(domains) })
	if got := closed.Pending(); !slices.Equal(got, []string{"v3_test.usersV2"}) {
		t.Errorf("Pending() = %q, want usersV2", got)
	}

	open := built(t, func(app *orbel.App) { app.Versions(2); app.Domains(domains) })
	if got := open.Pending(); len(got) > 0 {
		t.Errorf("Pending() = %q, want none", got)
	}
}

func TestTheDomainsNeedEveryVersionBeforeTheLast(t *testing.T) {
	holdsAll(t, refusal(t, func(app *orbel.App) {
		app.Version(2)
		app.Domains(orbel.Domains{"orders": {1: orders}})
	}), "a version before 2 is not open: call app.Versions(2) in place of app.Version")
}

func TestVersionsAreOpenedOnceFromOne(t *testing.T) {
	for _, declare := range []func(app *orbel.App){
		func(app *orbel.App) { app.Versions(0) },
		func(app *orbel.App) { app.Versions(1); app.Versions(2) },
		func(app *orbel.App) { app.Version(1); app.Versions(2) },
	} {
		holdsAll(t, refusal(t, declare), " is below 1, or after a version")
	}
}
