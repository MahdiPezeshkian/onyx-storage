// Package sqlstore wraps database/sql behind the public database interfaces.
package sqlstore

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/MahdiPezeshkian/onyx-storage/database"
	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
)

// Open opens a pooled *sql.DB and wraps it as database.SQLDatabase.
func Open(driver, dsn string, pool database.PoolConfig) (database.SQLDatabase, error) {
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, storerr.Wrap(storerr.CodeInvalidConfig, "database: open", err)
	}

	if pool.MaxOpenConns > 0 {
		db.SetMaxOpenConns(pool.MaxOpenConns)
	}
	if pool.MaxIdleConns > 0 {
		db.SetMaxIdleConns(pool.MaxIdleConns)
	}
	if pool.ConnMaxLifetime > 0 {
		db.SetConnMaxLifetime(pool.ConnMaxLifetime)
	}
	if pool.ConnMaxIdleTime > 0 {
		db.SetConnMaxIdleTime(pool.ConnMaxIdleTime)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, storerr.Wrap(storerr.CodeUnavailable, "database: ping", err)
	}

	return &DB{db: db}, nil
}

// DB implements database.SQLDatabase.
type DB struct {
	db *sql.DB
}

func (d *DB) Ping(ctx context.Context) error {
	if err := d.db.PingContext(ctx); err != nil {
		return storerr.Wrap(storerr.CodeUnavailable, "database: ping", err)
	}
	return nil
}

func (d *DB) Close() error {
	return d.db.Close()
}

func (d *DB) Exec(ctx context.Context, query string, args ...any) (database.Result, error) {
	res, err := d.db.ExecContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return sqlResult{res}, nil
}

func (d *DB) Query(ctx context.Context, query string, args ...any) (database.Rows, error) {
	rows, err := d.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return &sqlRows{rows}, nil
}

func (d *DB) QueryRow(ctx context.Context, query string, args ...any) database.Row {
	return sqlRow{d.db.QueryRowContext(ctx, query, args...)}
}

func (d *DB) BeginTx(ctx context.Context, opts *database.TxOptions) (database.Tx, error) {
	var sqlOpts *sql.TxOptions
	if opts != nil {
		sqlOpts = &sql.TxOptions{ReadOnly: opts.ReadOnly}
		switch opts.Isolation {
		case database.LevelReadUncommitted:
			sqlOpts.Isolation = sql.LevelReadUncommitted
		case database.LevelReadCommitted:
			sqlOpts.Isolation = sql.LevelReadCommitted
		case database.LevelRepeatableRead:
			sqlOpts.Isolation = sql.LevelRepeatableRead
		case database.LevelSerializable:
			sqlOpts.Isolation = sql.LevelSerializable
		case database.LevelSnapshot:
			sqlOpts.Isolation = sql.LevelSnapshot
		}
	}
	tx, err := d.db.BeginTx(ctx, sqlOpts)
	if err != nil {
		return nil, err
	}
	return &sqlTx{tx: tx}, nil
}

// Unwrap returns the underlying *sql.DB for advanced use.
func (d *DB) Unwrap() *sql.DB {
	return d.db
}

type sqlResult struct{ r sql.Result }

func (r sqlResult) LastInsertId() (int64, error) { return r.r.LastInsertId() }
func (r sqlResult) RowsAffected() (int64, error) { return r.r.RowsAffected() }

type sqlRows struct{ rows *sql.Rows }

func (r *sqlRows) Next() bool                   { return r.rows.Next() }
func (r *sqlRows) Scan(dest ...any) error       { return r.rows.Scan(dest...) }
func (r *sqlRows) Close() error                 { return r.rows.Close() }
func (r *sqlRows) Err() error                   { return r.rows.Err() }
func (r *sqlRows) Columns() ([]string, error)   { return r.rows.Columns() }

type sqlRow struct{ row *sql.Row }

func (r sqlRow) Scan(dest ...any) error { return r.row.Scan(dest...) }

type sqlTx struct{ tx *sql.Tx }

func (t *sqlTx) Exec(ctx context.Context, query string, args ...any) (database.Result, error) {
	res, err := t.tx.ExecContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return sqlResult{res}, nil
}

func (t *sqlTx) Query(ctx context.Context, query string, args ...any) (database.Rows, error) {
	rows, err := t.tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return &sqlRows{rows}, nil
}

func (t *sqlTx) QueryRow(ctx context.Context, query string, args ...any) database.Row {
	return sqlRow{t.tx.QueryRowContext(ctx, query, args...)}
}

func (t *sqlTx) Commit() error   { return t.tx.Commit() }
func (t *sqlTx) Rollback() error { return t.tx.Rollback() }

// RequireSQL asserts db implements SQLDatabase.
func RequireSQL(db database.Database) (database.SQLDatabase, error) {
	sqlDB, ok := db.(database.SQLDatabase)
	if !ok {
		return nil, fmt.Errorf("%w: database does not support SQL", storerr.ErrUnsupported)
	}
	return sqlDB, nil
}
