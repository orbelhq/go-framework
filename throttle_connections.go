package orbel

import (
	"fmt"
	"net"
	"net/http"
	"sync"

	"github.com/orbelhq/go-framework/v3/config"
)

// readConnections reads MAX_CONNECTIONS_PER_CLIENT, 0 for no limit.
func (c *Config) readConnections(env config.Env) error {
	most, err := env.Int("MAX_CONNECTIONS_PER_CLIENT", 0)
	c.MaxConnectionsPerClient = most

	return err
}

// checkConnections refuses a negative limit.
func (c Config) checkConnections() error {
	if c.MaxConnectionsPerClient < 0 {
		return fmt.Errorf("orbel: MaxConnectionsPerClient must not be negative: %d", c.MaxConnectionsPerClient)
	}

	return nil
}

// limitConnections is what the server calls at each change of a connection, to keep each client under
// MaxConnectionsPerClient; nil without a limit.
func (a *App) limitConnections() func(net.Conn, http.ConnState) {
	if a.config.MaxConnectionsPerClient == 0 {
		return nil
	}

	return (&openConnections{app: a, counts: map[string]int{}}).change
}

// openConnections counts the connections of each client. A proxy of TRUSTED_PROXIES, which carries many clients, has no
// limit.
type openConnections struct {
	app   *App
	mutex sync.Mutex
	// counts has only the clients with a connection, by their clientKey.
	counts map[string]int
}

// change counts a new connection until it closes, or leaves the server, and closes at once one beyond the limit.
func (o *openConnections) change(conn net.Conn, state http.ConnState) {
	change, isCounted := countChanges[state]
	if !isCounted {
		return
	}

	address := remoteIP(conn.RemoteAddr().String())
	if o.app.isTrustedProxy(address) {
		return
	}

	count := o.add(clientKey(address), change)
	if state == http.StateNew && count > o.app.config.MaxConnectionsPerClient {
		_ = conn.Close()
	}
}

// countChanges are the states that change the count of a client.
var countChanges = map[http.ConnState]int{http.StateNew: 1, http.StateClosed: -1, http.StateHijacked: -1}

// add changes the count of a client, and returns it. A client without any connection is forgotten.
func (o *openConnections) add(client string, change int) int {
	o.mutex.Lock()
	defer o.mutex.Unlock()

	count := o.counts[client] + change
	o.counts[client] = count

	if count == 0 {
		delete(o.counts, client)
	}

	return count
}
