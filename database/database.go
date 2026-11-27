// Package database defines SQL connectivity interfaces for Onyx.Storage.
//
// This is intentionally not an ORM. Applications execute native SQL and
// manage their own schema. Adapters provide pooling and driver wiring.
package database

import (
	"context"
	"time"
)

// Database is the minimal connection health interface.
type Database interface {
	Ping(ctx context.Context) error
	Close() error
}

// SQLDatabase exposes common SQL operations without hiding dialect features.
type SQLDatabase interface {
	Database

	Exec(ctx context.Context, query string, args ...any) (Result, error)
	Query(ctx context.Context, query string, args ...any) (Rows, error)
	QueryRow(ctx context.Context, query string, args ...any) Row
	BeginTx(ctx context.Context, opts *TxOptions) (Tx, error)
}

// Result mirrors database/sql.Result.
type Result interface {
	LastInsertId() (int64, error)
	RowsAffected() (int64, error)
}

// Rows mirrors database/sql.Rows.
type Rows interface {
	Next() bool
	Scan(dest ...any) error
	Close() error
	Err() error
	Columns() ([]string, error)
}

// Row mirrors database/sql.Row.
type Row interface {
	Scan(dest ...any) error
}

// Tx is a database transaction.
type Tx interface {
	Exec(ctx context.Context, query string, args ...any) (Result, error)
	Query(ctx context.Context, query string, args ...any) (Rows, error)
	QueryRow(ctx context.Context, query string, args ...any) Row
	Commit() error
	Rollback() error
}

// TxOptions configures transaction behavior.
type TxOptions struct {
	ReadOnly  bool
	Isolation IsolationLevel
}

// IsolationLevel mirrors sql.IsolationLevel values used by this library.
type IsolationLevel int

const (
	LevelDefault IsolationLevel = iota
	LevelReadUncommitted
	LevelReadCommitted
	LevelRepeatableRead
	LevelSerializable
	LevelSnapshot
)

// PoolConfig configures database/sql connection pooling.
type PoolConfig struct {
	MaxOpenConns    int           `yaml:"max_open_conns" json:"max_open_conns"`
	MaxIdleConns    int           `yaml:"max_idle_conns" json:"max_idle_conns"`
	ConnMaxLifetime time.Duration `yaml:"conn_max_lifetime" json:"conn_max_lifetime"`
	ConnMaxIdleTime time.Duration `yaml:"conn_max_idle_time" json:"conn_max_idle_time"`
}

// DefaultPool returns conservative pool defaults.
func DefaultPool() PoolConfig {
	return PoolConfig{
		MaxOpenConns:    25,
		MaxIdleConns:    5,
		ConnMaxLifetime: 5 * time.Minute,
		ConnMaxIdleTime: 2 * time.Minute,
	}
}
