package orbel

import (
	"maps"
	"reflect"
	"slices"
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

	got := map[string]map[string]bool{}
	for header := range cases {
		got[header] = tagsOf(header)
	}

	if !reflect.DeepEqual(got, cases) {
		t.Errorf("entityTags = %v, want %v", got, cases)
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
	got := []bool{
		matchesTag(`W/"tag"`, `"tag"`, true),
		matchesTag(`W/"tag"`, `"tag"`, false),
		matchesTag(`"other", "tag-gzip"`, `"tag"`, true),
		matchesTag(`"W/tag"`, `"tag"`, false),
	}

	// A weak tag matches weakly only; the gzip tag matches its plain resource; W/ inside the quotes is no weakness.
	if want := []bool{false, true, true, false}; !slices.Equal(got, want) {
		t.Errorf("matchesTag = %v, want %v", got, want)
	}
}

func TestAcceptsGzipReadsTheWeights(t *testing.T) {
	cases := map[string]bool{
		"gzip": true, "GZIP;q=0.5": true, "br, gzip;q=0.8": true, "*, gzip;q=0": false, "*": true,
		"x-gzip": true, "br": false, "": false, "*;q=0": false, "gzip;q=0, x-gzip": true,
	}

	got := map[string]bool{}
	for header := range cases {
		got[header] = acceptsGzip(header)
	}

	if !maps.Equal(got, cases) {
		t.Errorf("acceptsGzip = %v, want %v", got, cases)
	}
}

func TestIfNoneMatchAnyTakesAResourceThatDoesNotExist(t *testing.T) {
	if err := failedPrecondition("", "*", ""); err != nil {
		t.Errorf("failedPrecondition(If-None-Match: *, no resource) = %v, want none", err)
	}
}
