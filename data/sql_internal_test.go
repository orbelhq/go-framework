package data

import "testing"

func TestPostgreSQLNumbersThePlaceholders(t *testing.T) {
	statement := "UPDATE users SET name = ? WHERE id = ?"

	if got := (sqlTable{dialect: "postgres"}).placeholders(statement); got != "UPDATE users SET name = $1 WHERE id = $2" {
		t.Errorf("postgres = %q", got)
	}

	if got := (sqlTable{dialect: "mysql"}).placeholders(statement); got != statement {
		t.Errorf("mysql = %q", got)
	}
}
