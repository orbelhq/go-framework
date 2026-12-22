package store

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"math"
	"slices"
	"sync"

	"github.com/orbelhq/go-framework/internal/atomicfile"
)

// jsonTxKey finds in a context the transaction of a JSON storage, known by its lock.
type jsonTxKey struct{ lock *sync.Mutex }

// jsonTx is a transaction of a JSON storage: the files it read, changed in memory until the commit, under its own
// lock, so that the goroutines of its work may share it, and whether it ended.
type jsonTx struct {
	ending
	files map[string]*txFile
}

// txFile is a file of a JSON transaction: its rows, whether the transaction changed them, and the most bytes it may
// hold, the least of its writes.
type txFile struct {
	table    jsonTable
	rows     map[int]record
	changed  bool
	maxBytes int
}

func (s jsonStorage) sqlTx(context.Context) (*sql.Tx, bool) {
	return nil, false
}

// transaction runs work in the transaction of ctx, or in a new one.
func (s jsonStorage) transaction(ctx context.Context, work func(ctx context.Context) error) error {
	if tx, ok := ctx.Value(jsonTxKey{lock: s.lock}).(*jsonTx); ok {
		return tx.join(ctx, work)
	}

	return s.newTransaction(ctx, work)
}

// newTransaction holds the lock of the storage for the whole of work, and writes the files it changed when work
// returns nil and ctx has not ended. The transaction ends then, or when work fails or panics: a context that outlives
// it reads and writes nothing.
func (s jsonStorage) newTransaction(ctx context.Context, work func(ctx context.Context) error) error {
	s.lock.Lock()
	defer s.lock.Unlock()

	tx := &jsonTx{files: map[string]*txFile{}}
	defer tx.end()

	if err := within(ctx, jsonTxKey{lock: s.lock}, tx, work); err != nil {
		return err
	}

	return tx.commit()
}

// commit ends the transaction and writes each changed file, in name order: none of them when one cannot be encoded
// or passes its maximum. A goroutine of work that writes after it gets sql.ErrTxDone.
func (tx *jsonTx) commit() error {
	tx.lock.Lock()
	defer tx.lock.Unlock()

	tx.ended = true
	changed := tx.changed()
	contents, err := tx.encode(changed)
	if err != nil {
		return err
	}

	return tx.write(changed, contents)
}

// encode is the text of each file, or the errors of those that cannot be encoded or pass their maximum.
func (tx *jsonTx) encode(names []string) ([][]byte, error) {
	contents := make([][]byte, len(names))
	errs := make([]error, len(names))

	for i, name := range names {
		file := tx.files[name]
		contents[i], errs[i] = file.table.encode(file.rows, file.maxBytes)
	}

	return contents, errors.Join(errs...)
}

// changed are the names of the files that the transaction changed, in order.
func (tx *jsonTx) changed() []string {
	return slices.DeleteFunc(slices.Sorted(maps.Keys(tx.files)), func(name string) bool {
		return !tx.files[name].changed
	})
}

// write writes the contents of the files, in order, until one fails.
func (tx *jsonTx) write(names []string, contents [][]byte) error {
	var err error

	for i := 0; i < len(names) && err == nil; i++ {
		table := tx.files[names[i]].table
		err = atomicfile.Write(table.dir, table.name, contents[i])
	}

	return err
}

// transactionOf is the transaction of the storage of the table that ctx is in, or nil.
func (t jsonTable) transactionOf(ctx context.Context) *jsonTx {
	tx, _ := ctx.Value(jsonTxKey{lock: t.lock}).(*jsonTx)

	return tx
}

// hold takes the lock of the storage and gives its release, or, when ctx is in a transaction of it, which holds that
// lock, the lock of the transaction.
func (t jsonTable) hold(ctx context.Context) func() {
	lock := t.lock
	if tx := t.transactionOf(ctx); tx != nil {
		lock = &tx.lock
	}

	lock.Lock()

	return lock.Unlock
}

// read reads the rows of the table: those of the transaction of ctx, which reads the file once, or the file.
func (t jsonTable) read(ctx context.Context) (map[int]record, error) {
	tx := t.transactionOf(ctx)
	if tx == nil {
		return t.readFile(ctx)
	}

	return tx.rowsOf(ctx, t)
}

// rowsOf are the rows of the table in the transaction: sql.ErrTxDone once it ended, none once ctx ended.
func (tx *jsonTx) rowsOf(ctx context.Context, t jsonTable) (map[int]record, error) {
	if tx.ended {
		return nil, sql.ErrTxDone
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return tx.loaded(ctx, t)
}

// loaded are the rows of the table in the transaction, read from its file the first time.
func (tx *jsonTx) loaded(ctx context.Context, t jsonTable) (map[int]record, error) {
	if file, ok := tx.files[t.name]; ok {
		return file.rows, nil
	}

	rows, err := t.readFile(ctx)
	if err == nil {
		tx.files[t.name] = &txFile{table: t, rows: rows, maxBytes: math.MaxInt}
	}

	return rows, err
}

// write keeps the rows of the table for the commit of the transaction of ctx, or writes the file.
func (t jsonTable) write(ctx context.Context, rows map[int]record, maxBytes int) error {
	tx := t.transactionOf(ctx)
	if tx == nil {
		return t.writeFile(rows, maxBytes)
	}

	file := tx.files[t.name]
	file.changed, file.maxBytes = true, min(file.maxBytes, maxBytes)

	return nil
}

// Lock reads the row in the transaction of ctx, which holds the lock of the whole storage.
func (t jsonTable) Lock(ctx context.Context, id int) (record, error) {
	if t.transactionOf(ctx) == nil {
		return nil, ErrNoTransaction
	}

	return t.Find(ctx, id)
}
