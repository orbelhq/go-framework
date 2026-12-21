package orbel

import (
	"fmt"
	"net/http"
	"net/netip"
	"slices"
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
// addresses added by the trusted proxies are read. It is the zero Addr when the connection has no IP address.
func (a *App) clientIP(r *http.Request) netip.Addr {
	client := remoteIP(r.RemoteAddr)
	if !a.isTrustedProxy(client) {
		return client
	}

	forwarded := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")

	for _, entry := range slices.Backward(forwarded) {
		address, err := netip.ParseAddr(strings.TrimSpace(entry))
		if err != nil {
			return client
		}

		client = address.Unmap()
		if !a.isTrustedProxy(client) {
			return client
		}
	}

	return client
}

// remoteIP reads the address of the connection, "192.0.2.1:4000" or "192.0.2.1": the zero Addr for a connection
// without one, such as a Unix socket.
func remoteIP(remote string) netip.Addr {
	if connection, err := netip.ParseAddrPort(remote); err == nil {
		return connection.Addr().Unmap()
	}

	address, _ := netip.ParseAddr(remote)

	return address.Unmap()
}

// isTrustedProxy tells whether the address is one of TRUSTED_PROXIES.
func (a *App) isTrustedProxy(address netip.Addr) bool {
	return slices.ContainsFunc(a.config.TrustedProxies, func(proxy netip.Prefix) bool { return proxy.Contains(address) })
}
