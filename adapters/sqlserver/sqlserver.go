package sqlserver

import (
	"github.com/MahdiPezeshkian/onyx-storage/database"
	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
	"github.com/MahdiPezeshkian/onyx-storage/internal/sqlstore"
	_ "github.com/microsoft/go-mssqldb"
)

func init() {
	database.Register("sqlserver", Open)
	database.Register("mssql", Open)
}

// Open constructs a SQL Server database.
func Open(cfg database.Config) (database.Database, error) {
	dsn, pool, err := database.ResolveDSN(cfg)
	if err != nil {
		return nil, err
	}
	db, err := sqlstore.Open("sqlserver", dsn, pool)
	if err != nil {
		return nil, storerr.Wrap(storerr.CodeUnavailable, "sqlserver: open", err)
	}
	return db, nil
}
