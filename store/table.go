package store

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"

	"github.com/orbelhq/go-framework/internal/atomicfile"
)

// A table keeps every integer of the database as an int, which needs 64 bits: on a 32-bit platform (386, arm…), this
// constant is negative and the build stops here.
const _ uint = strconv.IntSize - 64

// record is one stored item, with its "id".
type record = map[string]any

// rowTable stores rows keyed by an integer id: a JSON file, or a table of the database.
type rowTable interface {
	// Find returns the row, or nil when it does not exist.
	Find(ctx context.Context, id int) (record, error)
	// FindMany returns the rows of the ids that exist, in no particular order.
	FindMany(ctx context.Context, ids []int) ([]record, error)
	// Count returns the number of rows equal to every field of where.
	Count(ctx context.Context, where record) (int, error)
	// Select returns the rows of the query that the window holds, in the order of its sort.
	Select(ctx context.Context, q query, rows window) ([]record, error)
	// Insert stores a new row and returns it with its id.
	Insert(ctx context.Context, values record) (record, error)
	// Update changes the given fields of a row and returns the row, or nil when it does not exist.
	Update(ctx context.Context, id int, values record) (record, error)
	// Delete removes a row and tells whether it existed. A deleted id is never given to a new row; a delete that a
	// foreign key refuses is ErrConflict.
	Delete(ctx context.Context, id int) (bool, error)
	// Unique tells whether no other row than id holds the value in the column: the unique rule.
	Unique(ctx context.Context, column string, value any, id int) (bool, error)
	// Lock reads the row for the transaction of ctx, which keeps it until it ends, or nil when it does not exist.
	Lock(ctx context.Context, id int) (record, error)
}

// window is the part of the matching rows that Select returns: at most limit rows, after offset ones.
type window struct {
	limit  int
	offset int
}

// maxFileBytes is the size past which an insert or an update of a JSON table is ErrFull, 8 MiB: every request reads the
// whole file, so a table that large belongs in the database.
const maxFileBytes = 8 << 20

// jsonTable is a table stored in a JSON file: enough to start without a database.
type jsonTable struct {
	dir    string
	name   string
	lock   *sync.Mutex
	unique uniqueColumns
}

// Find returns the row, or nil when it does not exist.
func (t jsonTable) Find(ctx context.Context, id int) (record, error) {
	defer t.hold(ctx)()

	rows, err := t.read(ctx)

	return withID(id, rows[id]), err
}

// FindMany returns the rows of the ids that exist.
func (t jsonTable) FindMany(ctx context.Context, ids []int) ([]record, error) {
	defer t.hold(ctx)()

	rows, err := t.read(ctx)
	found := make([]record, 0, len(ids))

	for _, id := range ids {
		found = append(found, withID(id, rows[id]))
	}

	return slices.DeleteFunc(found, isDeleted), err
}

// Count returns the number of rows equal to every field of where.
func (t jsonTable) Count(ctx context.Context, where record) (int, error) {
	rows, err := t.matching(ctx, where)

	return len(rows), err
}

// Select returns the rows of the query that the window holds. The file is read whole: O(rows) per call.
func (t jsonTable) Select(ctx context.Context, q query, part window) ([]record, error) {
	rows, err := t.matching(ctx, q.where)

	if err != nil {
		return nil, err
	}

	sortRows(rows, cmp.Or(q.sort, "id"))
	start := min(part.offset, len(rows))

	return rows[start:min(start+part.limit, len(rows))], nil
}

// matching returns the rows equal to every field of where, in no particular order.
func (t jsonTable) matching(ctx context.Context, where record) ([]record, error) {
	defer t.hold(ctx)()

	rows, err := t.read(ctx)
	found := make([]record, 0, len(rows))

	for id, row := range rows {
		found = append(found, withID(id, row))
	}

	return slices.DeleteFunc(found, func(row record) bool { return isDeleted(row) || !matches(row, where) }), err
}

// Insert stores a new row and returns it with its id, or ErrConflict when another row holds one of its values that the
// unique rule checks, or ErrFull past maxFileBytes.
func (t jsonTable) Insert(ctx context.Context, values record) (record, error) {
	defer t.hold(ctx)()

	rows, err := t.read(ctx)
	if err != nil {
		return nil, err
	}

	return t.insert(ctx, rows, values)
}

// insert writes the values to a new row, unless another row holds one of them that the unique rule checks.
func (t jsonTable) insert(ctx context.Context, rows map[int]record, values record) (record, error) {
	if err := t.conflictOf(rows, values, 0); err != nil {
		return nil, err
	}

	id := nextID(rows)
	rows[id] = withoutID(values)

	return withID(id, rows[id]), t.write(ctx, rows, maxFileBytes)
}

// nextID is the id after the largest one, deleted rows included.
func nextID(rows map[int]record) int {
	return slices.Max(append(slices.Collect(maps.Keys(rows)), 0)) + 1
}

// Update changes the given fields of a row and returns the row, or nil when it does not exist, or ErrConflict when
// another row holds one of its values that the unique rule checks, or ErrFull past maxFileBytes.
func (t jsonTable) Update(ctx context.Context, id int, values record) (record, error) {
	defer t.hold(ctx)()

	rows, err := t.read(ctx)

	if err != nil || rows[id] == nil {
		return nil, err
	}

	return t.change(ctx, rows, id, values)
}

// change writes the values to the row of id, unless another row holds one of them that the unique rule checks.
func (t jsonTable) change(ctx context.Context, rows map[int]record, id int, values record) (record, error) {
	if err := t.conflictOf(rows, values, id); err != nil {
		return nil, err
	}

	maps.Copy(rows[id], withoutID(values))

	return withID(id, rows[id]), t.write(ctx, rows, maxFileBytes)
}

// Delete removes a row and tells whether it existed. Its id stays in the file as null, so that no new row takes it,
// as with an auto-increment key in SQL. It takes a file of any size, to make room in a full one.
func (t jsonTable) Delete(ctx context.Context, id int) (bool, error) {
	defer t.hold(ctx)()

	rows, err := t.read(ctx)

	if err != nil || rows[id] == nil {
		return false, err
	}

	rows[id] = nil

	return true, t.write(ctx, rows, math.MaxInt)
}

// readFile reads the rows of the file, unless the request is already canceled: the lock may have waited. A deleted
// row is nil.
func (t jsonTable) readFile(ctx context.Context) (map[int]record, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	content, err := t.content()

	if err != nil {
		return nil, err
	}

	return t.decode(content)
}

// content is the text of the file, an empty table when the file does not exist yet.
func (t jsonTable) content() ([]byte, error) {
	file, err := os.OpenInRoot(t.dir, t.name)

	if errors.Is(err, fs.ErrNotExist) {
		return []byte("{}"), nil
	}

	if err != nil {
		return nil, err
	}

	defer func() { _ = file.Close() }()

	return io.ReadAll(file)
}

func (t jsonTable) decode(content []byte) (map[int]record, error) {
	rows := map[int]record{}

	if err := decodeNumbers(content, &rows); err != nil {
		return nil, fmt.Errorf("%s is not a JSON table: %w", filepath.Join(t.dir, t.name), err)
	}

	for _, row := range rows {
		numbers(row)
	}

	return rows, nil
}

// writeFile replaces the file so that a reader never sees half of it, even after a crash. More bytes than the
// maximum are ErrFull, and the file stays as it was.
func (t jsonTable) writeFile(rows map[int]record, maxBytes int) error {
	content, err := t.encode(rows, maxBytes)
	if err != nil {
		return err
	}

	return atomicfile.Write(t.dir, t.name, content)
}

// encode is the text of the file of the rows, or ErrFull past the maximum of bytes.
func (t jsonTable) encode(rows map[int]record, maxBytes int) ([]byte, error) {
	content, err := json.MarshalIndent(rows, "", "    ")

	if err != nil {
		return nil, err
	}

	if len(content) > maxBytes {
		return nil, full(t.name)
	}

	return content, nil
}
