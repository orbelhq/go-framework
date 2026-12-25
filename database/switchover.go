package database

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"regexp"
	"sync"
	"time"
)

// servers follows the main server of a pool through a switchover, which makes it a replica and another one the main:
// the connections that stay open would refuse every write.
type servers struct {
	mutex sync.Mutex
	// generation goes up when the pool leaves a server: the connections of an older one are closed, not used again.
	generation int64
	// leftAt is when the pool last left a server.
	leftAt time.Time
	// isMain tells the pool of DATABASE_URL from the one of the replica, which refuses writes.
	isMain bool
}

// named tells in the error of a replica that it is one, for the log. ErrSkip stays as it is: database/sql compares it.
func (s *servers) named(err error) error {
	if s.isMain || err == nil || errors.Is(err, driver.ErrSkip) {
		return err
	}

	return fmt.Errorf("the replica of DATABASE_READ_URL: %w", err)
}

// leaveWait is the least time between two servers that the pool leaves: without a new main server yet, the reads keep
// their connections meanwhile.
const leaveWait = time.Second

// current is the generation of the connections that the pool may use.
func (s *servers) current() int64 {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	return s.generation
}

// leave closes the connections of the pool to the server of this one, for the next ones to reach the new main server.
func (c *connection) leave() {
	c.servers.mutex.Lock()
	defer c.servers.mutex.Unlock()

	if c.generation == c.servers.generation && time.Since(c.servers.leftAt) >= leaveWait {
		c.servers.generation++
		c.servers.leftAt = time.Now()
	}
}

// readOnlyMySQL matches the refusal of a write by a MySQL server that only reads, from the start of the error: other
// errors quote the values of the statement.
var readOnlyMySQL = regexp.MustCompile(`^Error (1290 \(\w+\): [^-]*--(super-)?read-only\b|1836 \()`)

// isRefusedWrite tells whether the main server refused a write because it only reads. The refusal of a transaction that
// the code opened to read is a mistake of the code.
func (c *connection) isRefusedWrite(err error) bool {
	if !c.servers.isMain || c.transaction != nil && c.transaction.ReadOnly {
		return false
	}

	return hasState(err, []string{"25006"}) || readOnlyMySQL.MatchString(err.Error())
}

// onlyReads asks a server whether it refuses the writes: 1, or 0.
var onlyReads = map[Dialect]string{
	Postgres: "SELECT CASE WHEN pg_is_in_recovery() OR current_setting('default_transaction_read_only') = 'on' " +
		"THEN 1 ELSE 0 END",
	// MariaDB 12 answers with a word.
	MySQL: "SELECT @@global.read_only NOT IN ('0', 'OFF')",
}

// OnlyReads tells whether the server of the database refuses the writes, after a switchover or by choice. Its pool then
// closes its connections, for the next ones to reach the new main server, if there is one.
func (db *DB) OnlyReads(ctx context.Context) (bool, error) {
	if db.Dialect == SQLite {
		return false, db.PingContext(ctx)
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		return false, err
	}

	defer func() { _ = conn.Close() }()

	var refusesWrites bool
	if err := conn.QueryRowContext(ctx, onlyReads[db.Dialect]).Scan(&refusesWrites); err != nil || !refusesWrites {
		return false, err
	}

	return true, conn.Raw(leaveServer)
}

// leaveServer closes the connections of the pool to the server of this one.
func leaveServer(server any) error {
	if c, ok := server.(*connection); ok {
		c.leave()
	}

	return nil
}
