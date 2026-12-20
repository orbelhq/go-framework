package orbel_test

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/orbeltest"
)

func TestEveryResponseStartsWithTheDefaultHeaders(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.Get("/v1/users"), http.StatusOK, header("Cache-Control", "no-cache"),
		header("X-Content-Type-Options", "nosniff"), header("Referrer-Policy", "no-referrer"),
		header("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'"), header("Vary", ""))
	want(t, client.Get("/users", "Accept-Version", "1"), http.StatusOK, header("Vary", "Accept-Version"))
	want(t, client.Get("/v1/users", "Authorization", "Bearer x"), http.StatusOK,
		header("Cache-Control", "private, no-cache"))
}

func TestA401IsNeverStored(t *testing.T) {
	client := orbeltest.New(t, withSessions(t))
	challenge := `Bearer error="invalid_token", error_description="The token is invalid or expired."`

	want(t, client.Get("/v1/me"), 401, header("Cache-Control", "no-store"), header("WWW-Authenticate", "Bearer"))
	want(t, client.Get("/v1/me", "Authorization", "Bearer nope"), 401, header("WWW-Authenticate", challenge))
}

func TestALargeBodyIsGzippedWhenTheClientAcceptsIt(t *testing.T) {
	client := orbeltest.New(t, api)

	for i := range 20 {
		client.Post("/v1/users", CreateParams{Email: fmt.Sprintf("user%d@example.com", i), Name: strings.Repeat("a", 60)})
	}

	plain := client.Get("/v1/users")
	zipped := client.Get("/v1/users", "Accept-Encoding", "br, gzip;q=0.8")
	tag := plain.Header.Get("ETag")

	want(t, plain, http.StatusOK, header("Content-Encoding", ""), header("Vary", "Accept-Encoding"))
	want(t, zipped, http.StatusOK, header("Content-Encoding", "gzip"), header("Vary", "Accept-Encoding"),
		header("ETag", strings.TrimSuffix(tag, `"`)+`-gzip"`))

	if got := gunzip(t, zipped.Body); !bytes.Equal(got, plain.Body) {
		t.Errorf("gunzip(body) = %q, want %q", got, plain.Body)
	}

	want(t, client.Get("/v1/users", "Accept-Encoding", "*, gzip;q=0"), http.StatusOK, header("Content-Encoding", ""))
	want(t, client.Get("/v1/users", "Accept-Encoding", "*"), http.StatusOK, header("Content-Encoding", "gzip"))
	want(t, client.Get("/v1/users", "Accept-Encoding", "gzip", "If-None-Match", tag), http.StatusNotModified)
	want(t, client.Get("/v1/users/1", "Accept-Encoding", "gzip"), http.StatusOK, header("Content-Encoding", ""))
	one := client.Get("/v1/users/1").Header.Get("ETag")
	want(t, client.Patch("/v1/users/1", UpdateParams{}, "If-Match", strings.TrimSuffix(one, `"`)+`-gzip"`), http.StatusOK)
}

func gunzip(t *testing.T, content []byte) []byte {
	t.Helper()

	reader, err := gzip.NewReader(bytes.NewReader(content))

	if err != nil {
		t.Fatal(err)
	}

	plain, err := io.ReadAll(reader)

	if err != nil {
		t.Fatal(err)
	}

	return plain
}
