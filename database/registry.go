package database

import (
	"fmt"
	"sync"
	"time"

	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
)

// Factory opens a database from driver-specific configuration.
type Factory func(cfg Config) (Database, error)

// Config is the database section of storage configuration.
type Config struct {
	Driver    string     `yaml:"driver" json:"driver"`
	DSN       string     `yaml:"dsn" json:"dsn"`
	Pool      PoolConfig `yaml:"pool" json:"pool"`
	Postgres  *DSNConfig `yaml:"postgres,omitempty" json:"postgres,omitempty"`
	MySQL     *DSNConfig `yaml:"mysql,omitempty" json:"mysql,omitempty"`
	SQLServer *DSNConfig `yaml:"sqlserver,omitempty" json:"sqlserver,omitempty"`
	SQLite    *DSNConfig `yaml:"sqlite,omitempty" json:"sqlite,omitempty"`
}

// DSNConfig holds a DSN plus optional pool overrides for one driver.
type DSNConfig struct {
	DSN             string        `yaml:"dsn" json:"dsn"`
	MaxOpenConns    int           `yaml:"max_open_conns" json:"max_open_conns"`
	MaxIdleConns    int           `yaml:"max_idle_conns" json:"max_idle_conns"`
	ConnMaxLifetime time.Duration `yaml:"conn_max_lifetime" json:"conn_max_lifetime"`
	ConnMaxIdleTime time.Duration `yaml:"conn_max_idle_time" json:"conn_max_idle_time"`
}

var (
	regMu     sync.RWMutex
	factories = map[string]Factory{}
)

// Register adds a database driver factory.
// Adapters should call Register from init().
func Register(name string, factory Factory) {
	regMu.Lock()
	defer regMu.Unlock()
	factories[name] = factory
}

// Open constructs a database using a registered driver.
func Open(cfg Config) (Database, error) {
	if cfg.Driver == "" {
		return nil, storerr.ErrInvalidConfig
	}
	regMu.RLock()
	factory, ok := factories[cfg.Driver]
	regMu.RUnlock()
	if !ok {
		return nil, storerr.Fmt(storerr.CodeInvalidConfig, "database: unknown driver %q", cfg.Driver)
	}
	return factory(cfg)
}

// Drivers returns registered driver names.
func Drivers() []string {
	regMu.RLock()
	defer regMu.RUnlock()
	out := make([]string, 0, len(factories))
	for name := range factories {
		out = append(out, name)
	}
	return out
}

// ResolveDSN picks the effective DSN and pool settings for cfg.
func ResolveDSN(cfg Config) (string, PoolConfig, error) {
	pool := cfg.Pool
	if pool.MaxOpenConns == 0 && pool.MaxIdleConns == 0 {
		pool = DefaultPool()
	}

	var provider *DSNConfig
	switch cfg.Driver {
	case "postgres", "pgx":
		provider = cfg.Postgres
	case "mysql":
		provider = cfg.MySQL
	case "sqlserver", "mssql":
		provider = cfg.SQLServer
	case "sqlite", "sqlite3":
		provider = cfg.SQLite
		if cfg.Pool.MaxOpenConns == 0 {
			pool.MaxOpenConns = 1
			pool.MaxIdleConns = 1
		}
	}

	dsn := cfg.DSN
	if provider != nil {
		if provider.DSN != "" {
			dsn = provider.DSN
		}
		if provider.MaxOpenConns > 0 {
			pool.MaxOpenConns = provider.MaxOpenConns
		}
		if provider.MaxIdleConns > 0 {
			pool.MaxIdleConns = provider.MaxIdleConns
		}
		if provider.ConnMaxLifetime > 0 {
			pool.ConnMaxLifetime = provider.ConnMaxLifetime
		}
		if provider.ConnMaxIdleTime > 0 {
			pool.ConnMaxIdleTime = provider.ConnMaxIdleTime
		}
	}
	if dsn == "" {
		return "", pool, fmt.Errorf("%w: missing database DSN", storerr.ErrInvalidConfig)
	}
	return dsn, pool, nil
}
