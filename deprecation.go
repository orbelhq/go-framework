package orbel

import (
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// deprecation is when a version was deprecated, and when it stops answering (zero when unknown).
type deprecation struct {
	since  time.Time
	sunset time.Time
}

// Deprecate announces that a version is deprecated since a date, and when it stops answering; a zero sunset
// means not decided yet:
//
//	app.Deprecate(1, time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC))
//
// Every response of that version then carries the Deprecation header (RFC 9745) and the Sunset header (RFC 8594).
// It panics on a version not declared yet with Version, and on a sunset before since.
func (a *App) Deprecate(version int, since, sunset time.Time) {
	if !a.versions[version] {
		panic(fmt.Sprintf("orbel: Deprecate(%d, ...) before app.Version(%d, ...)", version, version))
	}

	policy := deprecation{since: since, sunset: sunset}
	if policy.sunsetsEarly() {
		panic(fmt.Sprintf("orbel: version %d has a sunset before it was deprecated", version))
	}

	a.deprecated[version] = policy
}

// sunsetsEarly tells whether the sunset is set before the version was deprecated.
func (d deprecation) sunsetsEarly() bool {
	return !d.sunset.IsZero() && d.sunset.Before(d.since)
}

// announceDeprecation adds the Deprecation and Sunset headers when the version of the route is deprecated.
func (a *App) announceDeprecation(header http.Header, version int) {
	policy, ok := a.deprecated[version]

	if !ok {
		return
	}

	header.Set("Deprecation", "@"+strconv.FormatInt(policy.since.Unix(), 10))

	if !policy.sunset.IsZero() {
		header.Set("Sunset", policy.sunset.Format(http.TimeFormat))
	}
}
