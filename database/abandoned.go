package database

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"strconv"
	"time"
)

// place is where the statements of a connection to MySQL run: the server, and the id of the connection on it, which
// names another connection on another server.
type place struct {
	server string
	id     int64
	// connector reaches the server again.
	connector driver.Connector
}

const (
	// endWait bounds the time given to end an abandoned statement: a frozen server must not hold the answer.
	endWait = time.Second
	// endTries is how many connections look for the server of the statement: a load balancer may give another one.
	endTries = 4
)

// Close also stops on MySQL the statement of a request whose context ended, as the driver of PostgreSQL does: the one
// of MySQL closes the connection only. The pool counts the connection until Close returns.
func (c *connection) Close() error {
	isAbandoned := c.place.connector != nil && !c.isOpen() && c.ended != nil && c.ended() != nil
	err := c.serverConnection.Close()

	if isAbandoned {
		c.place.end()
	}

	return err
}

// end looks for the server of the place, and ends the connection there.
func (p place) end() {
	ctx, stop := context.WithTimeout(context.Background(), endWait)
	defer stop()

	for range endTries {
		if isFound := p.endOnce(ctx); isFound {
			return
		}
	}
}

// endOnce ends the connection if it reaches its server.
func (p place) endOnce(ctx context.Context) (isFound bool) {
	conn, err := p.connector.Connect(ctx)
	if err != nil {
		return false
	}

	defer func() { _ = conn.Close() }()

	reached, err := placeOf(ctx, conn)
	if err != nil || reached.server != p.server {
		return false
	}

	// The ids go up. A lower one tells that the server started again, without the statement: the id may be the one of
	// another connection.
	if reached.id <= p.id {
		return true
	}

	// The connection may be over already: the server then answers an error, which changes nothing.
	_ = setUp(ctx, conn, fmt.Sprintf("KILL %d", p.id))

	return true
}

// whereAmI names the server and the connection. MariaDB, which has no server_uuid, skips the comment.
const whereAmI = "SELECT CONCAT(@@hostname, ':', @@port /*!50708 , ':', @@server_uuid */), " +
	"CAST(CONNECTION_ID() AS CHAR)"

// placeOf asks MySQL where a connection runs.
func placeOf(ctx context.Context, conn driver.Conn) (place, error) {
	queryer, ok := conn.(driver.QueryerContext)
	if !ok {
		return place{}, driver.ErrSkip
	}

	rows, err := queryer.QueryContext(ctx, whereAmI, nil)
	if err != nil {
		return place{}, err
	}

	defer func() { _ = rows.Close() }()

	row := make([]driver.Value, 2)
	err = rows.Next(row)
	id, idErr := strconv.ParseInt(fmt.Sprintf("%s", row[1]), 10, 64)

	return place{server: fmt.Sprintf("%s", row[0]), id: id}, errors.Join(err, idErr)
}
