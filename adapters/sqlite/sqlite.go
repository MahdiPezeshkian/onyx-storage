package sqlite

import (
	"github.com/MahdiPezeshkian/onyx-storage/database"
	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
	"github.com/MahdiPezeshkian/onyx-storage/internal/sqlstore"
	_ "modernc.org/sqlite"
)

func init() {
	database.Register("sqlite", Open)
	database.Register("sqlite3", Open)
}

// Open constructs a SQLite database using the pure-Go modernc driver.
func Open(cfg database.Config) (database.Database, error) {
	dsn, pool, err := database.ResolveDSN(cfg)
	if err != nil {
		return nil, err
	}
	db, err := sqlstore.Open("sqlite", dsn, pool)
	if err != nil {
		return nil, storerr.Wrap(storerr.CodeUnavailable, "sqlite: open", err)
	}
	return db, nil
}
