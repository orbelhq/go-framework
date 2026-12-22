package orbel

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/problem"
)

// hostName is a host name, such as api.example.com or a service of Docker Compose.
var hostName = regexp.MustCompile(`^[a-z0-9_-]+(\.[a-z0-9_-]+)*$`)

// checkHosts refuses an entry of Hosts that is not a host name or an IP address, such as a URL or a host and port.
func (c Config) checkHosts() error {
	wrong := slices.IndexFunc(c.Hosts, func(host string) bool { return !isHost(host) })
	if wrong < 0 {
		return nil
	}

	return fmt.Errorf("orbel: Hosts (APP_HOSTS) holds %q, not a host name or an address without its port", c.Hosts[wrong])
}

func isHost(entry string) bool {
	_, err := netip.ParseAddr(entry)

	return err == nil || hostName.MatchString(entry)
}

// canonicalHosts are the hosts as canonicalHost writes them.
func canonicalHosts(hosts []string) []string {
	canonical := slices.Clone(hosts)

	for i, host := range hosts {
		canonical[i] = canonicalHost(host)
	}

	return canonical
}

// canonicalHost is the host in one form: a name in lower case, an address in its shortest text.
func canonicalHost(host string) string {
	address, err := netip.ParseAddr(host)
	if err != nil {
		return strings.ToLower(host)
	}

	return address.Unmap().String()
}

// hostOf is the host of a Host header or of an Origin, without its port nor the brackets of an IPv6 address.
func hostOf(authority string) string {
	host, _, err := net.SplitHostPort(authority)
	if err != nil {
		host = strings.Trim(authority, "[]")
	}

	return canonicalHost(host)
}

// refusesHost tells whether the Host of the request is not one of the API; the health check answers any.
func (a *App) refusesHost(r *http.Request) bool {
	return !isHealthCheck(r) && a.checksHost() && !a.ownsHost(r.Host)
}

// isHealthCheck tells whether the request is GET or HEAD /health, which a probe calls by the address of the API.
func isHealthCheck(r *http.Request) bool {
	return r.URL.Path == healthPath && isReadMethod(r.Method)
}

// checksHost tells whether the API checks the Host: always in debug, where a page of another site whose DNS name was
// rebound to this computer would read the API, its /docs and its errors; out of debug when Hosts is set.
func (a *App) checksHost() bool {
	return a.config.Debug || len(a.config.Hosts) > 0
}

// ownsHost tells whether the authority names this computer or one of Hosts.
func (a *App) ownsHost(authority string) bool {
	host := hostOf(authority)

	return loopback(host) || slices.Contains(a.config.Hosts, host)
}

// loopback tells whether the host is this computer: localhost or a loopback address.
func loopback(host string) bool {
	address, err := netip.ParseAddr(host)

	return host == "localhost" || err == nil && address.IsLoopback()
}

// serveMisdirected answers 421 to a request to a host that is not one of the API.
func (a *App) serveMisdirected(w http.ResponseWriter, r *http.Request) {
	a.writeError(w, r, problem.New(http.StatusMisdirectedRequest, "This API does not answer this host."))
}
