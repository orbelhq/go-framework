package orbel

import (
	"maps"
	"testing"
)

func TestEntityTagsReadsAListOfTags(t *testing.T) {
	cases := map[string]map[string]bool{
		`W/"a,b", "c"`:      {`"a,b"`: true, `"c"`: false},
		`*`:                 {`*`: false},
		`junk, "d"`:         {`"d"`: false},
		`"unclosed`:         {},
		` , ,W/"e" ,  "f" `: {`"e"`: true, `"f"`: false},
	}

	for header, want := range cases {
		got := tagsOf(header)

		if !maps.Equal(got, want) {
			t.Errorf("entityTags(%q) = %v, want %v", header, got, want)
		}
	}
}

// tagsOf maps each tag of the header to whether it is weak.
func tagsOf(header string) map[string]bool {
	tags := map[string]bool{}

	for _, tag := range entityTags(header) {
		tags[tag.value] = tag.weak
	}

	return tags
}

func TestATagMatchesStronglyOrWeakly(t *testing.T) {
	cases := []struct {
		header string
		strong bool
		want   bool
	}{
		{`W/"tag"`, true, false},
		{`W/"tag"`, false, true},
		{`"other", "tag-gzip"`, true, true},
		{`"W/tag"`, false, false},
	}

	for _, c := range cases {
		if got := matchesTag(c.header, `"tag"`, c.strong); got != c.want {
			t.Errorf("matchesTag(%q, strong %v) = %v, want %v", c.header, c.strong, got, c.want)
		}
	}
}

func TestAcceptsGzipReadsTheWeights(t *testing.T) {
	cases := map[string]bool{
		"gzip": true, "GZIP;q=0.5": true, "br, gzip;q=0.8": true, "*, gzip;q=0": false, "*": true,
		"x-gzip": true, "br": false, "": false, "*;q=0": false, "gzip;q=0, x-gzip": true,
	}

	for header, want := range cases {
		if got := acceptsGzip(header); got != want {
			t.Errorf("acceptsGzip(%q) = %v, want %v", header, got, want)
		}
	}
}

func TestIfNoneMatchAnyTakesAResourceThatDoesNotExist(t *testing.T) {
	if err := failedPrecondition("", "*", ""); err != nil {
		t.Errorf("failedPrecondition(If-None-Match: *, no resource) = %v, want none", err)
	}
}
