package store

// Row is a stored row, for the tests of the package.
type Row = record

// Table opens a table, for the tests of the package.
func (s *Storage) Table(name string) rowTable {
	return s.open(name)
}

// Query is the query of a page, for the tests of the package.
func Query(where Row, sort string) query {
	return query{where: where, sort: sort}
}
