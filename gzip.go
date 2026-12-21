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

// acceptsGzip tells whether an Accept-Encoding header gives gzip a weight above zero: by its name, or by "*" when
// gzip is not listed. "br, gzip;q=0.8" takes gzip, "*, gzip;q=0" does not.
func acceptsGzip(header string) bool {
	gzipWeight, anyWeight := -1.0, -1.0

	for coding := range strings.SplitSeq(header, ",") {
		name, params, _ := strings.Cut(coding, ";")
		weight := 1.0

		if q, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			weight, _ = strconv.ParseFloat(q, 64)
		}

		switch name = strings.TrimSpace(name); {
		case strings.EqualFold(name, "gzip"), strings.EqualFold(name, "x-gzip"):
			gzipWeight = max(gzipWeight, weight)
		case name == "*":
			anyWeight = weight
		}
	}

	if gzipWeight >= 0 {
		return gzipWeight > 0
	}

	return anyWeight > 0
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
