package postgres

import (
	"github.com/MahdiPezeshkian/onyx-storage/database"
	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
	"github.com/MahdiPezeshkian/onyx-storage/internal/sqlstore"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func init() {
	database.Register("postgres", Open)
	database.Register("pgx", Open)
}

// Open constructs a PostgreSQL database via pgx stdlib.
func Open(cfg database.Config) (database.Database, error) {
	dsn, pool, err := database.ResolveDSN(cfg)
	if err != nil {
		return nil, err
	}
	db, err := sqlstore.Open("pgx", dsn, pool)
	if err != nil {
		return nil, storerr.Wrap(storerr.CodeUnavailable, "postgres: open", err)
	}
	return db, nil
}
