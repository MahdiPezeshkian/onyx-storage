package mysql

import (
	"github.com/MahdiPezeshkian/onyx-storage/database"
	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
	"github.com/MahdiPezeshkian/onyx-storage/internal/sqlstore"
	_ "github.com/go-sql-driver/mysql"
)

func init() {
	database.Register("mysql", Open)
}

// Open constructs a MySQL database.
func Open(cfg database.Config) (database.Database, error) {
	dsn, pool, err := database.ResolveDSN(cfg)
	if err != nil {
		return nil, err
	}
	db, err := sqlstore.Open("mysql", dsn, pool)
	if err != nil {
		return nil, storerr.Wrap(storerr.CodeUnavailable, "mysql: open", err)
	}
	return db, nil
}
