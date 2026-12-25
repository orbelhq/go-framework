package console

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	orbel "github.com/orbelhq/go-framework/v3"
)

// readyWait is how long orbel ready waits for the API to answer its readiness probe.
const readyWait = 3 * time.Second

// readiness is the result of orbel ready: the address it probed.
type readiness struct {
	URL string `json:"url"`
}

func (r readiness) text() string {
	return "ready: " + r.URL + "\n"
}

// runReady probes GET /ready of the API on this host, for the health check of a container: it ends with 0 when the
// API answers 200, and 1 otherwise. It reads the address as the API does, and calls the loopback when the API listens
// on every address.
func runReady(ctx context.Context, _ *cli) (result, error) {
	cfg, err := orbel.LoadConfig(".env")
	if err != nil {
		return nil, err
	}

	return probeReady(ctx, readyURL(cfg.Address))
}

// readyURL is the address of the readiness probe of the API that listens on the address, a host and a port.
func readyURL(address string) string {
	host, port, _ := net.SplitHostPort(address)

	return "http://" + net.JoinHostPort(loopbackHost(host), port) + "/ready"
}

// loopbackHost is the host to call: the loopback when the API listens on every address, or on none, and the host
// itself otherwise, so that a container reaches the API it runs.
func loopbackHost(host string) string {
	if host == "" || host == "0.0.0.0" || host == "::" {
		return "127.0.0.1"
	}

	return host
}

// probeReady asks the API for its readiness and fails unless it answers 200, within readyWait.
func probeReady(ctx context.Context, url string) (result, error) {
	response, err := probe(ctx, url)
	if err != nil {
		return nil, err
	}

	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the API is not ready: %s answered %s", url, response.Status)
	}

	return readiness{URL: url}, nil
}

// probe sends the readiness request, within readyWait.
func probe(ctx context.Context, url string) (*http.Response, error) {
	ctx, cancel := context.WithTimeout(ctx, readyWait)
	defer cancel()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	return readyClient().Do(request)
}

// readyClient calls the API directly, with no proxy and no redirect followed: the probe wants the answer of this API,
// not of another that the environment points to.
func readyClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{Proxy: nil},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
