package database

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
)

func TestAWriteThatAServerRefusesLeavesItForTheNewMainServer(t *testing.T) {
	for name, refusal := range map[string]refusedWrite{
		"PostgreSQL":   {failures: []error{readOnlyPostgres}, ran: "WRITE"},
		"MySQL":        {failures: []error{errReadOnly}, ran: "WRITE"},
		"MySQL, super": {failures: []error{errOnlySuper}, ran: "WRITE"},
		"MariaDB 12":   {failures: []error{errReadOnlyMariaDB}, ran: "WRITE"},
		"prepared":     {failures: []error{nil, readOnlyPostgres}, ran: "PREPARE WRITE", args: []any{1}},
	} {
		t.Run(name, refusal.reachesTheNext)
	}
}

// refusedWrite is a write whose server answers the failures, and what the next server runs.
type refusedWrite struct {
	failures []error
	ran      string
	args     []any
}

func (w refusedWrite) reachesTheNext(t *testing.T) {
	promoted := &server{}
	db := pooled(t, mainServer(), &server{failures: w.failures}, promoted)

	_, refused := db.ExecContext(t.Context(), "WRITE", w.args...)
	_, err := db.ExecContext(t.Context(), "WRITE", w.args...)

	if !db.IsBusy(refused) || err != nil || ranBy(promoted) != w.ran {
		t.Errorf("the writes = %v, then %v, want a busy database, then the new main server", refused, err)
	}
}

func TestAnIdleConnectionToAServerThatWasLeftIsNotUsed(t *testing.T) {
	demoted, promoted := &server{failures: []error{readOnlyPostgres}}, &server{}
	db := pooled(t, mainServer(), demoted, demoted, promoted)
	db.SetMaxOpenConns(2)

	busy, busyErr := db.Conn(t.Context())
	idle, idleErr := db.Conn(t.Context())

	if err := errors.Join(busyErr, idleErr, idle.Close()); err != nil {
		t.Fatal(err)
	}

	_, refused := busy.ExecContext(t.Context(), "WRITE")
	_, err := db.ExecContext(t.Context(), "WRITE")

	if err := errors.Join(err, busy.Close()); !db.IsBusy(refused) || err != nil || ranBy(promoted) != "WRITE" {
		t.Errorf("a write after the refusal of another = %v, want it on the new main server", err)
	}
}

func TestARefusalThatTheCodeAskedForIsItsMistake(t *testing.T) {
	reader := pooled(t, mainServer(), &server{failures: []error{nil, readOnlyPostgres}})

	tx, err := reader.BeginTx(t.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}

	_, inReading := tx.ExecContext(t.Context(), "WRITE")
	replica := pooled(t, connector{servers: &servers{}}, &server{failures: []error{readOnlyPostgres}})
	_, onReplica := replica.ExecContext(t.Context(), "WRITE")

	if err := tx.Rollback(); err != nil || reader.IsBusy(inReading) || replica.IsBusy(onReplica) {
		t.Errorf("a write in a transaction that reads = %v, on a replica = %v, want none busy", inReading, onReplica)
	}
}

func TestTheErrorOfAReplicaTellsItsRole(t *testing.T) {
	replica := &servers{}
	want := "the replica of DATABASE_READ_URL: " + errDown.Error()

	if named := replica.named(errDown); !errors.Is(named, errDown) || named.Error() != want {
		t.Errorf("the error of a replica = %v, want %s", named, want)
	}

	if skipped := replica.named(driver.ErrSkip); skipped.Error() != driver.ErrSkip.Error() {
		t.Errorf("ErrSkip of a replica = %v, want it as it is: database/sql compares it", skipped)
	}
}

func TestAPoolLeavesAServerThatOnlyReads(t *testing.T) {
	first, promoted := &server{}, &server{}
	db := pooled(t, mainServer(), first, promoted)
	before, beforeErr := db.OnlyReads(t.Context())
	first.readOnly = true
	during, duringErr := db.OnlyReads(t.Context())
	after, afterErr := db.OnlyReads(t.Context())

	if err := errors.Join(beforeErr, duringErr, afterErr); err != nil || before || !during || after {
		t.Errorf("OnlyReads = %t, %t, %t, %v, want true only on the first server", before, during, after, err)
	}
}

func TestADatabaseThatDoesNotAnswerIsNotOneThatOnlyReads(t *testing.T) {
	_, downErr := pooled(t, mainServer(), nil).OnlyReads(t.Context())
	_, brokenErr := pooled(t, mainServer(), &server{failures: []error{errDown}}).OnlyReads(t.Context())

	if !errors.Is(downErr, errDown) || !errors.Is(brokenErr, errDown) {
		t.Errorf("OnlyReads = %v, %v, want the error of the database", downErr, brokenErr)
	}
}

func TestTheReadsKeepTheirConnectionWhileNoServerTakesTheWrites(t *testing.T) {
	first, standby := &server{failures: []error{readOnlyPostgres}}, &server{failures: []error{readOnlyPostgres}}
	unused := &server{}
	db := pooled(t, mainServer(), first, standby, unused)

	for range 2 {
		if _, err := db.ExecContext(t.Context(), "WRITE"); !db.IsBusy(err) {
			t.Errorf("a write on a standby = %v, want a busy database", err)
		}
	}

	if err := db.PingContext(t.Context()); err != nil || ranBy(standby) != "WRITE PING" {
		t.Errorf("the ping = %v, on another connection than the last one", err)
	}
}

func TestAValueThatLooksLikeARefusalIsNotOne(t *testing.T) {
	quoted := errors.New("Error 1062 (23000): Duplicate entry 'a: Error 1836 (' for key 'users.email'")
	db := pooled(t, mainServer(), &server{failures: []error{quoted}}, &server{})

	if _, err := db.ExecContext(t.Context(), "WRITE"); db.IsBusy(err) {
		t.Errorf("%v is a busy database, want it as it is", err)
	}
}

func TestRawReachesTheConnectionOfTheDriver(t *testing.T) {
	conn, err := pooled(t, mainServer(), &server{}).Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	err = conn.Raw(func(server any) error {
		if _, ok := DriverConn(server).(*wire); !ok || DriverConn(t) != any(t) {
			t.Errorf("DriverConn = %T, want the connection of the driver, and another value as it is", DriverConn(server))
		}

		return nil
	})
	if err := errors.Join(err, conn.Close()); err != nil {
		t.Error(err)
	}
}
