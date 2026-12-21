package data

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/orbelhq/go-framework/internal/file"
)

// record is one stored item, with its "id".
type record = map[string]any

// rowTable stores rows keyed by an integer id: a JSON file, or a table of the database.
type rowTable interface {
	// Find returns the row, or nil when it does not exist.
	Find(ctx context.Context, id int) (record, error)
	// FindMany returns the rows of the ids that exist, in no particular order.
	FindMany(ctx context.Context, ids []int) ([]record, error)
	// Paginate returns one page of the rows equal to every field of the query, sorted by query["sort"]: "name" or
	// "-name" for descending, "id" by default.
	Paginate(ctx context.Context, page Page, query map[string]any) (Paginated[record], error)
	// Insert stores a new row and returns it with its id.
	Insert(ctx context.Context, values record) (record, error)
	// Update changes the given fields of a row and returns the row, or nil when it does not exist.
	Update(ctx context.Context, id int, values record) (record, error)
	// Delete removes a row and tells whether it existed. A deleted id is never given to a new row.
	Delete(ctx context.Context, id int) (bool, error)
}

// jsonTable is a table stored in a JSON file: enough to prototype without a database.
type jsonTable struct {
	file string
	lock *sync.Mutex
}

// Find returns the row, or nil when it does not exist.
func (t jsonTable) Find(ctx context.Context, id int) (record, error) {
	t.lock.Lock()
	defer t.lock.Unlock()

	rows, err := t.read(ctx)

	return withID(id, rows[id]), err
}

// FindMany returns the rows of the ids that exist.
func (t jsonTable) FindMany(ctx context.Context, ids []int) ([]record, error) {
	t.lock.Lock()
	defer t.lock.Unlock()

	rows, err := t.read(ctx)
	found := []record{}

	for _, id := range ids {
		if row := withID(id, rows[id]); row != nil {
			found = append(found, row)
		}
	}

	return found, err
}

// Paginate returns one page of the rows equal to every field of the query, sorted by query["sort"]: "name" or
// "-name" for descending, "id" by default.
func (t jsonTable) Paginate(ctx context.Context, page Page, query map[string]any) (Paginated[record], error) {
	t.lock.Lock()
	rows, err := t.read(ctx)
	t.lock.Unlock()

	if err != nil {
		return Paginated[record]{}, err
	}

	sort, _ := query["sort"].(string)
	matching := []record{}

	for id, row := range rows {
		if row = withID(id, row); row != nil && matches(row, query) {
			matching = append(matching, row)
		}
	}

	sortRows(matching, cmp.Or(sort, "id"))
	start := min(page.Offset(), len(matching))
	end := min(start+page.Size, len(matching))

	return Paginated[record]{Items: matching[start:end], Total: len(matching), Page: page}, nil
}

// Insert stores a new row and returns it with its id.
func (t jsonTable) Insert(ctx context.Context, values record) (record, error) {
	t.lock.Lock()
	defer t.lock.Unlock()

	rows, err := t.read(ctx)

	if err != nil {
		return nil, err
	}

	id := 1

	for existing := range rows {
		id = max(id, existing+1)
	}

	rows[id] = without(values, "id")

	return withID(id, rows[id]), t.write(rows)
}

// Update changes the given fields of a row and returns the row, or nil when it does not exist.
func (t jsonTable) Update(ctx context.Context, id int, values record) (record, error) {
	t.lock.Lock()
	defer t.lock.Unlock()

	rows, err := t.read(ctx)

	if err != nil || rows[id] == nil {
		return nil, err
	}

	for field, value := range without(values, "id") {
		rows[id][field] = value
	}

	return withID(id, rows[id]), t.write(rows)
}

// Delete removes a row and tells whether it existed. Its id stays in the file as null, so that no new row takes it,
// as with an auto-increment key in SQL.
func (t jsonTable) Delete(ctx context.Context, id int) (bool, error) {
	t.lock.Lock()
	defer t.lock.Unlock()

	rows, err := t.read(ctx)

	if err != nil || rows[id] == nil {
		return false, err
	}

	rows[id] = nil

	return true, t.write(rows)
}

// read reads the rows of the file, unless the request is already canceled: the lock may have waited. A deleted row
// is nil.
func (t jsonTable) read(ctx context.Context) (map[int]record, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	content, err := os.ReadFile(t.file)

	if errors.Is(err, fs.ErrNotExist) {
		return map[int]record{}, nil
	}

	if err != nil {
		return nil, err
	}

	stored := map[string]record{}

	if err := json.Unmarshal(content, &stored); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON: %w", t.file, err)
	}

	rows := map[int]record{}

	for key, row := range stored {
		if id, err := strconv.Atoi(key); err == nil {
			rows[id] = row
		}
	}

	return rows, nil
}

// write replaces the file so that a reader never sees half of it, even after a crash.
func (t jsonTable) write(rows map[int]record) error {
	content, err := json.MarshalIndent(rows, "", "    ")

	if err != nil {
		return err
	}

	return file.Write(t.file, content)
}

func withID(id int, row record) record {
	if row == nil {
		return nil
	}

	copied := record{"id": id}

	for field, value := range row {
		copied[field] = value
	}

	return copied
}

func without(values record, field string) record {
	copied := record{}

	for name, value := range values {
		if name != field {
			copied[name] = value
		}
	}

	return copied
}

func matches(row, query record) bool {
	for field, value := range query {
		if field != "sort" && !reflect.DeepEqual(jsonValue(row[field]), jsonValue(value)) {
			return false
		}
	}

	return true
}

// jsonValue is the value as it reads back from JSON, so that 3 equals 3.0.
func jsonValue(value any) any {
	if number, ok := value.(int); ok {
		return float64(number)
	}

	return value
}

func sortRows(rows []record, sort string) {
	field := strings.TrimPrefix(sort, "-")

	slices.SortStableFunc(rows, func(a, b record) int {
		order := compare(jsonValue(a[field]), jsonValue(b[field]))

		if order == 0 {
			order = compare(jsonValue(a["id"]), jsonValue(b["id"]))
		}

		if strings.HasPrefix(sort, "-") {
			return -order
		}

		return order
	})
}

// compare orders numbers, then text, then the rest by their printed form; nil comes first.
func compare(a, b any) int {
	if a == nil || b == nil {
		return cmp.Compare(rank(a), rank(b))
	}

	x, xNumber := a.(float64)
	y, yNumber := b.(float64)

	if xNumber && yNumber {
		return cmp.Compare(x, y)
	}

	return cmp.Compare(fmt.Sprint(a), fmt.Sprint(b))
}

func rank(value any) int {
	if value == nil {
		return 0
	}

	return 1
}
