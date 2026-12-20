package orbel

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// trustedProxies reads TRUSTED_PROXIES, the addresses or ranges of the proxies in front of the API:
// TRUSTED_PROXIES=10.0.0.0/8,192.168.1.10. Empty, X-Forwarded-For is never read.
func trustedProxies(value string) ([]netip.Prefix, error) {
	var proxies []netip.Prefix

	for entry := range strings.SplitSeq(value, ",") {
		entry = strings.TrimSpace(entry)

		if entry == "" {
			continue
		}

		prefix, err := netip.ParsePrefix(entry)

		if err != nil {
			address, addressErr := netip.ParseAddr(entry)

			if addressErr != nil {
				return nil, fmt.Errorf("orbel: TRUSTED_PROXIES holds %q, not an address or a range", entry)
			}

			prefix = netip.PrefixFrom(address, address.BitLen())
		}

		proxies = append(proxies, prefix.Masked())
	}

	return proxies, nil
}

// clientIP is the address of the client: the address of the connection, or, when it comes from a trusted proxy,
// the last address of X-Forwarded-For that is not a trusted proxy. A client cannot forge it, because only the
// addresses added by the trusted proxies are read.
func (a *App) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)

	if err != nil {
		host = r.RemoteAddr
	}

	if !a.trusted(host) {
		return host
	}

	forwarded := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")

	for i := len(forwarded) - 1; i >= 0; i-- {
		address := strings.TrimSpace(forwarded[i])

		if _, err := netip.ParseAddr(address); err != nil {
			break
		}

		if host = address; !a.trusted(address) {
			break
		}
	}

	return host
}

// trusted tells whether the address is one of TRUSTED_PROXIES.
func (a *App) trusted(host string) bool {
	address, err := netip.ParseAddr(host)

	if err != nil {
		return false
	}

	address = address.Unmap()

	for _, proxy := range a.proxies {
		if proxy.Contains(address) {
			return true
		}
	}

	return false
}
