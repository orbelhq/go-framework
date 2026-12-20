package orbel

import (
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
func (a *App) Deprecate(version int, since, sunset time.Time) {
	if a.deprecated == nil {
		a.deprecated = map[int]deprecation{}
	}

	a.deprecated[version] = deprecation{since: since, sunset: sunset}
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
