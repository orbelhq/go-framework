package database

import (
	"context"
	"database/sql/driver"
	"errors"
	"testing"
)

// cutOn closes a connection to the first server, cut in a statement under ctx, with the others reached after it.
func cutOn(ctx context.Context, t *testing.T, first *server, others ...driver.Conn) {
	t.Helper()

	wire := &wire{server: first}
	opens := connector{servers: &servers{isMain: true}, isMySQL: true}
	opens.Connector = &reached{conns: append([]driver.Conn{wire}, others...)}

	conn, err := opens.Connect(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	pinged := conn.(driver.Pinger).Ping(ctx)
	wire.isCut = true

	if err := errors.Join(pinged, conn.Close()); err != nil {
		t.Fatal(err)
	}
}

// over is the context of a request that ended.
func over(t *testing.T) context.Context {
	t.Helper()

	ctx, end := context.WithCancel(t.Context())
	end()

	return ctx
}

// reached gives these connections in their order, then refuses.
type reached struct{ conns []driver.Conn }

func (*reached) Driver() driver.Driver { return fakeDriver{} }

func (r *reached) Connect(context.Context) (driver.Conn, error) {
	if len(r.conns) == 0 {
		return nil, errDown
	}

	next := r.conns[0]
	r.conns = r.conns[1:]

	return next, nil
}

func TestTheStatementOfARequestThatEndedEndsOnItsServerOnly(t *testing.T) {
	first, other := &server{name: "a"}, &server{name: "b", opened: 5}
	cutOn(over(t), t, first, &wire{server: other}, fakeConnection{}, &wire{server: first})

	if ranBy(first) != "PING KILL 1" || ranBy(other) != "" {
		t.Errorf("the servers ran %q and %q, want KILL 1 on the first one only", ranBy(first), ranBy(other))
	}
}

func TestAServerThatNoLongerAnswersIsGivenUp(t *testing.T) {
	first := &server{name: "a"}
	cutOn(over(t), t, first)

	if ranBy(first) != "PING" {
		t.Errorf("the server ran %q, want only the PING of the request", ranBy(first))
	}
}

func TestNothingEndsOnAServerThatStartedAgain(t *testing.T) {
	again := &server{name: "a"}
	cutOn(over(t), t, &server{name: "a"}, &wire{server: again})

	if ranBy(again) != "" {
		t.Errorf("the server ran %q, want nothing", ranBy(again))
	}
}

func TestAConnectionThatBreaksInARequestIsOnlyClosed(t *testing.T) {
	first := &server{name: "a"}
	cutOn(t.Context(), t, first, &wire{server: first})

	if ranBy(first) != "PING" {
		t.Errorf("the server ran %q, want only the PING of the request", ranBy(first))
	}
}

func TestAConnectionWhoseServerHasNoNameIsNotUsed(t *testing.T) {
	db := pooled(t, connector{servers: &servers{isMain: true}, isMySQL: true}, &server{})

	if err := db.PingContext(t.Context()); !db.IsBusy(err) {
		t.Errorf("a connection that cannot say where it runs = %v, want a busy database", err)
	}
}
