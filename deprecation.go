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

// Deprecate announces that a version is deprecated since a date, and optionally its sunset date, both as
// YYYY-MM-DD: app.Deprecate(1, "2026-12-20", "2027-07-01"). Every response of that version then carries the
// Deprecation header (RFC 9745) and the Sunset header (RFC 8594). It panics on a wrong date, as the dates are
// written in the code.
func (a *App) Deprecate(version int, since string, sunset string) {
	policy := deprecation{since: date(since)}

	if sunset != "" {
		policy.sunset = date(sunset)
	}

	if a.deprecated == nil {
		a.deprecated = map[int]deprecation{}
	}

	a.deprecated[version] = policy
}

func date(value string) time.Time {
	parsed, err := time.Parse(time.DateOnly, value)

	if err != nil {
		panic("orbel: give the dates of Deprecate as YYYY-MM-DD, not " + strconv.Quote(value))
	}

	return parsed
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
