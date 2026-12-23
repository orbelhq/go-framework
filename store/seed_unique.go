package store

import (
	"context"
	"reflect"

	"github.com/orbelhq/go-framework/internal/jsonconv"
	"github.com/orbelhq/go-framework/internal/validation"
)

// seedRow is a row of a seed, with the columns that the unique rule of its fields checks.
type seedRow struct {
	values record
	unique []seedUnique
}

// seedUnique is a column of a row of a seed, and the table whose rows the unique rule of its field reads.
type seedUnique struct {
	table, column string
}

// uniqueColumnsOf are the columns of the fields of the row, a struct or a pointer to one, whose validate tag holds
// unique=<table>, named as encoding/json names them. A field that it leaves out has no name, and so no value in the
// row: it is skipped as a blank one.
func uniqueColumnsOf(row any) []seedUnique {
	value := reflect.Indirect(reflect.ValueOf(row))
	if value.Kind() != reflect.Struct {
		return nil
	}

	var columns []seedUnique

	for _, field := range reflect.VisibleFields(value.Type()) {
		columns = append(columns, uniqueOf(field)...)
	}

	return columns
}

// uniqueOf is the column of the field and the table of its unique rule, or none without one.
func uniqueOf(field reflect.StructField) []seedUnique {
	column := jsonconv.Name(field)

	table := validation.Parse(column, field.Tag.Get("validate")).Unique
	if table == "" {
		return nil
	}

	return []seedUnique{{table: table, column: column}}
}

// heldOf is ErrConflict when another row holds the value of a unique column of the row, as its unique rule would
// refuse it.
func (s *Seeder) heldOf(ctx context.Context, row seedRow) error {
	var err error

	for i := 0; i < len(row.unique) && err == nil; i++ {
		err = s.heldIn(ctx, row.unique[i], row.values[row.unique[i].column])
	}

	return err
}

// heldIn is ErrConflict when a row of the table holds the value in the column.
func (s *Seeder) heldIn(ctx context.Context, unique seedUnique, value any) error {
	free, err := s.free(ctx, unique, value)
	if free || err != nil {
		return err
	}

	return held(unique.table, unique.column, value)
}

// free tells whether no row of the table holds the value in the column; a missing value, nil or "", is held by none,
// as the unique rule skips it.
func (s *Seeder) free(ctx context.Context, unique seedUnique, value any) (bool, error) {
	if isBlank(value) {
		return true, nil
	}

	return s.storage.Unique(ctx, unique.table, unique.column, value, 0)
}
