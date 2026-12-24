package orbel

import (
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"github.com/orbelhq/go-framework/v2/config"
)

// readProxies reads TRUSTED_PROXIES.
func (c *Config) readProxies(env config.Env) error {
	var err error

	c.TrustedProxies, err = trustedProxies(env.Get("TRUSTED_PROXIES", ""))

	return err
}

// trustedProxies reads TRUSTED_PROXIES, the addresses or ranges of the proxies in front of the API:
// TRUSTED_PROXIES=10.0.0.0/8,192.168.1.10. Empty, X-Forwarded-For is never read.
func trustedProxies(value string) ([]netip.Prefix, error) {
	var proxies []netip.Prefix

	for _, entry := range listEntries(value) {
		proxy, err := parseProxy(entry)
		if err != nil {
			return nil, err
		}

		proxies = append(proxies, proxy)
	}

	return proxies, nil
}

// listEntries are the entries of a comma-separated list, trimmed, without the empty ones.
func listEntries(value string) []string {
	entries := strings.Split(value, ",")

	for i, entry := range entries {
		entries[i] = strings.TrimSpace(entry)
	}

	return slices.DeleteFunc(entries, func(entry string) bool { return entry == "" })
}

// parseProxy reads a range, 10.0.0.0/8, or an address, 192.168.1.10, as the range of that address alone.
func parseProxy(entry string) (netip.Prefix, error) {
	if prefix, err := netip.ParsePrefix(entry); err == nil {
		return prefix.Masked(), nil
	}

	address, err := netip.ParseAddr(entry)
	if err != nil {
		return netip.Prefix{}, fmt.Errorf("orbel: TRUSTED_PROXIES holds %q, not an address or a range", entry)
	}

	return netip.PrefixFrom(address, address.BitLen()), nil
}

// clientIP is the address of the client: the address of the connection, or, when it comes from a trusted proxy,
// the last address of X-Forwarded-For that is not a trusted proxy. A client cannot forge it, because only the
// addresses added by the trusted proxies are read. It is the zero Addr when the connection has no IP address.
func (a *App) clientIP(r *http.Request) netip.Addr {
	client := remoteIP(r.RemoteAddr)
	if !a.isTrustedProxy(client) {
		return client
	}

	return a.forwardedClient(client, strings.Join(r.Header.Values("X-Forwarded-For"), ","))
}

// forwardedClient walks X-Forwarded-For from its end through the trusted proxies: the first address that is not
// one, or the last address read before an entry that is no address.
func (a *App) forwardedClient(client netip.Addr, forwarded string) netip.Addr {
	for hop, rest, ok := lastHop(forwarded); ok && a.isTrustedProxy(client); hop, rest, ok = lastHop(rest) {
		client = hop
	}

	return client
}

// lastHop cuts the last address of a forwarded list; false when its last entry is no address.
func lastHop(list string) (netip.Addr, string, bool) {
	cut := strings.LastIndexByte(list, ',')
	address, err := netip.ParseAddr(strings.TrimSpace(list[cut+1:]))

	return address.Unmap(), list[:max(cut, 0)], err == nil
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
