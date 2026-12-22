package orbel

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// minGzip is the size from which a body is worth compressing, 1 KB.
const minGzip = 1 << 10

// compressible matches the media types gzip shrinks: JSON, such as application/problem+json, and text.
var compressible = regexp.MustCompile(`(?i)^(application/([a-z0-9.-]+\+)?json|text/)`)

// gzipWriters keeps the writers of past responses: each one holds hundreds of KB of state.
var gzipWriters = sync.Pool{New: func() any { return gzip.NewWriter(nil) }}

// writeBody writes the status and the body, gzipped when the client takes it.
func writeBody(w http.ResponseWriter, r *http.Request, status int, content []byte) {
	if negotiateGzip(w.Header(), r, len(content)) {
		content = compress(w.Header(), content)
	}

	w.WriteHeader(status)
	_, _ = w.Write(content)
}

// negotiateGzip tells whether to gzip a body of that size for the client. A body that could be gzipped depends on
// Accept-Encoding, so Vary names it.
func negotiateGzip(header http.Header, r *http.Request, size int) bool {
	if !compressibleBody(header, size) {
		return false
	}

	header.Add("Vary", "Accept-Encoding")

	return acceptsGzip(r.Header.Get("Accept-Encoding"))
}

// compressibleBody tells whether a body is worth gzipping (RFC 9110 §12.5.3): a JSON or text body of 1 KB or more,
// not encoded yet.
func compressibleBody(header http.Header, size int) bool {
	return size >= minGzip && header.Get("Content-Encoding") == "" &&
		compressible.MatchString(header.Get("Content-Type"))
}

// codingWeights are the weights that an Accept-Encoding header gives gzip and "*", -1 when it does not name them.
type codingWeights struct {
	gzip     float64
	wildcard float64
}

// acceptsGzip tells whether an Accept-Encoding header gives gzip a weight above zero: by its name, or by "*" when
// gzip is not listed. "br, gzip;q=0.8" takes gzip, "*, gzip;q=0" does not.
func acceptsGzip(header string) bool {
	weights := codingWeights{gzip: -1, wildcard: -1}

	for coding := range strings.SplitSeq(header, ",") {
		weights.add(coding)
	}

	return weights.takeGzip()
}

// add reads one coding of the header, "gzip;q=0.8".
func (w *codingWeights) add(coding string) {
	name, weight := parseCoding(coding)

	if isGzipName(name) {
		w.gzip = max(w.gzip, weight)
	}

	if name == "*" {
		w.wildcard = weight
	}
}

// takeGzip tells whether gzip has a weight above zero, by its name or else by "*".
func (w codingWeights) takeGzip() bool {
	if w.gzip >= 0 {
		return w.gzip > 0
	}

	return w.wildcard > 0
}

// parseCoding is the name and the weight of a coding: 1 without q=, 0 for a weight that is not a number.
func parseCoding(coding string) (string, float64) {
	name, params, _ := strings.Cut(coding, ";")

	q, hasWeight := strings.CutPrefix(strings.TrimSpace(params), "q=")
	if !hasWeight {
		return strings.TrimSpace(name), 1
	}

	weight, _ := strconv.ParseFloat(q, 64)

	return strings.TrimSpace(name), weight
}

// isGzipName tells whether a coding names gzip, or its old name x-gzip.
func isGzipName(name string) bool {
	return strings.EqualFold(name, "gzip") || strings.EqualFold(name, "x-gzip")
}

// compress is the gzip of the body, and marks the response with Content-Encoding.
func compress(header http.Header, content []byte) []byte {
	var buffer bytes.Buffer

	writer, _ := gzipWriters.Get().(*gzip.Writer)
	writer.Reset(&buffer)
	_, _ = writer.Write(content)
	_ = writer.Close()
	gzipWriters.Put(writer)

	header.Set("Content-Encoding", "gzip")

	return buffer.Bytes()
}
