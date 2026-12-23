package orbel

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/orbelhq/go-framework/v2/database"
	"github.com/orbelhq/go-framework/v2/problem"
	"github.com/orbelhq/go-framework/v2/store"
)

// lease is how long the key of a request that a crash cut short stays taken.
const lease = time.Minute

// idempotencyKeys are the keys that the clients sent, in the table idempotency_keys, each with the answer that it got.
//
// A request first claims its key for the lease: others then see that it runs. Its transaction holds the row to its end,
// so a request that lasts longer keeps its key, and one that a crash cut short gives it back.
type idempotencyKeys struct {
	storage  *store.Storage
	dialect  database.Dialect
	lifetime time.Duration
}

// keptRow is a row of the table.
type keptRow struct {
	fingerprint, owner, response string
	// expiresAt is when the row stops counting, in Unix seconds: the end of the lease while the request runs.
	expiresAt int64
}

// claim takes the key for the attempt, or gives the answer that it already got: nil when the attempt has the key. The
// error is a 409 while another attempt has it, a 422 when it came with another request.
func (k *idempotencyKeys) claim(ctx context.Context, current attempt) (*representation, error) {
	row, err := k.row(ctx, current.id)
	if row == nil && err == nil {
		row, err = k.take(ctx, current)
	}

	if err != nil {
		return nil, err
	}

	return row.answer(current)
}

// answer is the answer that the row keeps for the attempt, nil when the row is its own. No row is left when another
// attempt has just given the key back.
func (row *keptRow) answer(current attempt) (*representation, error) {
	switch {
	case row == nil:
		return nil, stillRuns(time.Second)
	case row.owner == current.owner:
		return nil, nil
	case row.fingerprint != current.fingerprint:
		return nil, problem.New(http.StatusUnprocessableEntity,
			"This Idempotency-Key came with another request: send a new one.")
	case row.response == "":
		return nil, stillRuns(time.Until(time.Unix(row.expiresAt, 0)))
	}

	kept := &representation{}

	return kept, json.Unmarshal([]byte(row.response), kept)
}

// stillRuns is the 409 of a key that another attempt has, for what is left of its lease.
func stillRuns(left time.Duration) error {
	return problem.New(http.StatusConflict,
		"The first request with this Idempotency-Key still runs. Try again in a moment.").
		WithHeader("Retry-After", wholeSeconds(max(left, time.Second)))
}

// work is what an attempt does once, with the context of its transaction.
type work func(ctx context.Context) (*representation, error)

// once gives the answer that the key of the attempt already got, replayed, or else that of the work, which it keeps.
func (k *idempotencyKeys) once(
	ctx context.Context, current attempt, run work,
) (answer *representation, isReplayed bool, err error) {
	kept, err := k.claim(ctx, current)
	if err != nil || kept != nil {
		return kept, kept != nil, err
	}

	answer, err = k.keep(ctx, current, run)

	return answer, false, err
}

// keep runs the work of an attempt that has its key, and keeps its answer in the same transaction: both are stored, or
// none is. After an error, a panic or a 5xx, the key is given back.
func (k *idempotencyKeys) keep(ctx context.Context, current attempt, run work) (answer *representation, err error) {
	isKept := false

	defer func() {
		if !isKept {
			k.release(ctx, current)
		}
	}()

	err = k.storage.Transaction(ctx, func(ctx context.Context) error {
		answer, err = k.runHeld(ctx, current, run)

		return err
	})
	isKept = err == nil

	if errors.Is(err, errFailedAnswer) {
		err = nil
	}

	return answer, err
}

// runHeld runs the work in the transaction that holds the row of the attempt, then keeps its answer there.
func (k *idempotencyKeys) runHeld(ctx context.Context, current attempt, run work) (*representation, error) {
	if err := k.hold(ctx, current); err != nil {
		return nil, err
	}

	answer, err := run(ctx)
	if err != nil {
		return nil, err
	}

	return answer, k.store(ctx, current, answer)
}

// errFailedAnswer undoes the transaction of a handler that answered a 5xx without an error.
var errFailedAnswer = errors.New("orbel: the handler answered an error of the server")

// check reads no row of the table, which fails without it.
func (k *idempotencyKeys) check() error {
	ctx, cancel := context.WithTimeout(context.Background(), connectTimeout)
	defer cancel()

	var one int

	return ignoreNoRow(k.storage.Connection(ctx).
		QueryRowContext(ctx, "SELECT 1 FROM idempotency_keys WHERE 1 = 0").Scan(&one))
}

// deleteExpired deletes the keys whose answer is no longer kept.
func (k *idempotencyKeys) deleteExpired(ctx context.Context) error {
	_, err := k.run(ctx, "DELETE FROM idempotency_keys WHERE expires_at <= ?", time.Now().Unix())

	return err
}

// row reads the row of a key, nil without one that has not expired.
func (k *idempotencyKeys) row(ctx context.Context, id string) (*keptRow, error) {
	statement := k.statement("SELECT fingerprint, owner, response, expires_at FROM idempotency_keys " +
		"WHERE id = ? AND expires_at > ?")
	row := &keptRow{}

	err := k.storage.Connection(ctx).QueryRowContext(ctx, statement, id, time.Now().Unix()).
		Scan(&row.fingerprint, &row.owner, &row.response, &row.expiresAt)
	if err != nil {
		return nil, ignoreNoRow(err)
	}

	return row, nil
}

// take adds the row of the attempt unless another one took the key in the meantime, and reads the one that is there.
func (k *idempotencyKeys) take(ctx context.Context, current attempt) (*keptRow, error) {
	now := time.Now()

	_, err := k.run(ctx, "DELETE FROM idempotency_keys WHERE id = ? AND expires_at <= ?", current.id, now.Unix())
	if err == nil {
		_, err = k.run(ctx, "INSERT INTO idempotency_keys (id, fingerprint, owner, response, expires_at) "+
			"VALUES (?, ?, ?, '', ?) "+unlessTaken(k.dialect),
			current.id, current.fingerprint, current.owner, now.Add(lease).Unix())
	}

	if err != nil {
		return nil, err
	}

	return k.row(ctx, current.id)
}

// unlessTaken is the end of an INSERT that leaves the row that is there.
func unlessTaken(dialect database.Dialect) string {
	if dialect == database.MySQL {
		return "ON DUPLICATE KEY UPDATE id = idempotency_keys.id"
	}

	return "ON CONFLICT (id) DO NOTHING"
}

// hold locks the row until the end of the transaction. The time changes, as MySQL counts only the rows that do. It
// fails when the lease ended before the transaction began, and another attempt has the key.
func (k *idempotencyKeys) hold(ctx context.Context, current attempt) error {
	held, err := k.run(ctx, "UPDATE idempotency_keys SET expires_at = expires_at + 1 WHERE id = ? AND owner = ?",
		current.id, current.owner)
	if err == nil && held != 1 {
		return stillRuns(time.Second)
	}

	return err
}

// store keeps the answer in the row, which has no owner any more: release leaves it.
func (k *idempotencyKeys) store(ctx context.Context, current attempt, answer *representation) error {
	if answer.Status >= http.StatusInternalServerError {
		return errFailedAnswer
	}

	// A status, texts and bytes always encode.
	content, _ := json.Marshal(answer)
	_, err := k.run(ctx, "UPDATE idempotency_keys SET owner = '', response = ?, expires_at = ? WHERE id = ?",
		string(content), time.Now().Add(k.lifetime).Unix(), current.id)

	return err
}

// release gives the key back at once, even when the client left. Without its database, the end of the lease does.
func (k *idempotencyKeys) release(ctx context.Context, current attempt) {
	_, _ = k.run(context.WithoutCancel(ctx), "DELETE FROM idempotency_keys WHERE id = ? AND owner = ?",
		current.id, current.owner)
}

// run runs a statement, and gives the number of rows that it changed.
func (k *idempotencyKeys) run(ctx context.Context, statement string, values ...any) (int64, error) {
	done, err := k.storage.Connection(ctx).ExecContext(ctx, k.statement(statement), values...)
	if err != nil {
		return 0, err
	}

	return done.RowsAffected()
}

// statement is the text with the placeholders of the database: $1 for the first ? on PostgreSQL.
func (k *idempotencyKeys) statement(text string) string {
	parts := strings.Split(text, "?")

	var written strings.Builder

	written.WriteString(parts[0])

	for i, part := range parts[1:] {
		written.WriteString(k.dialect.Placeholder(i+1) + part)
	}

	return written.String()
}
