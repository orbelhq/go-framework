package data

// Row is a stored row, for the tests of the package.
type Row = record

// Table opens a table, for the tests of the package.
func (s *Storage) Table(name string) rowTable {
	return s.open(name)
}
