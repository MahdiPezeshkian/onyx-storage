package catalog

import "strings"

type dialect int

const (
	dialectPostgres dialect = iota
	dialectMySQL
	dialectSQLite
	dialectSQLServer
)

func parseDialect(driver string) dialect {
	switch strings.ToLower(strings.TrimSpace(driver)) {
	case "postgres", "pgx":
		return dialectPostgres
	case "mysql":
		return dialectMySQL
	case "sqlserver", "mssql":
		return dialectSQLServer
	default:
		return dialectSQLite
	}
}

func (d dialect) placeholder(n int) string {
	if d == dialectPostgres {
		return "$" + itoa(n)
	}
	return "?"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
