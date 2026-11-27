// Package storage is the public facade for Onyx.Storage.
//
// Embedded mode:
//
//	store, err := storage.New(cfg)
//	store.Files().Upload(...)
//	store.Database().Query(...)
//
// The optional remote server never starts unless StartServer is called.
package storage

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/MahdiPezeshkian/onyx-storage/catalog"
	"github.com/MahdiPezeshkian/onyx-storage/database"
	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
	"github.com/MahdiPezeshkian/onyx-storage/filestorage"
	"github.com/MahdiPezeshkian/onyx-storage/internal/auth"
)

// Re-exports for a convenient single import path.
type (
	UploadInput = filestorage.UploadInput
	FileInfo    = filestorage.FileInfo
	FileObject  = filestorage.FileObject
	FileStorage = filestorage.FileStorage

	CatalogRecord = catalog.Record
	SearchFilter  = catalog.SearchFilter

	Database       = database.Database
	SQLDatabase    = database.SQLDatabase
	Result         = database.Result
	Rows           = database.Rows
	Row            = database.Row
	Tx             = database.Tx
	TxOptions      = database.TxOptions
	IsolationLevel = database.IsolationLevel
	PoolConfig     = database.PoolConfig
)

const (
	LevelDefault         = database.LevelDefault
	LevelReadUncommitted = database.LevelReadUncommitted
	LevelReadCommitted   = database.LevelReadCommitted
	LevelRepeatableRead  = database.LevelRepeatableRead
	LevelSerializable    = database.LevelSerializable
	LevelSnapshot        = database.LevelSnapshot
)

var (
	ErrNotFound      = storerr.ErrNotFound
	ErrAlreadyExists = storerr.ErrAlreadyExists
	ErrInvalidKey    = storerr.ErrInvalidKey
	ErrInvalidConfig = storerr.ErrInvalidConfig
	ErrUnsupported   = storerr.ErrUnsupported
	ErrPathTraversal = storerr.ErrPathTraversal
	ErrFileTooLarge  = storerr.ErrFileTooLarge
	ErrUnauthorized  = storerr.ErrUnauthorized
	ErrForbidden     = storerr.ErrForbidden
	ErrInternal      = storerr.ErrInternal
	ErrClosed        = storerr.ErrClosed
)

// Server manages optional remote transports created by StartServer.
type Server interface {
	Shutdown(ctx context.Context) error
	HTTPAddr() string
	GRPCAddr() string
}

// ServerFactory builds remote servers. Injected to keep the core free of
// transport imports; cmd and examples wire the real factories.
type ServerFactory func(s *Storage, cfg ServerConfig, authenticator *auth.Authenticator) (Server, error)

// Storage is the central engine shared by embedded and service modes.
type Storage struct {
	mu      sync.RWMutex
	cfg     Config
	db      database.Database
	fs      filestorage.FileStorage
	catalog catalog.Catalog
	auth    *auth.Authenticator
	server  Server
	closed  bool

	serverFactory ServerFactory
}

// Option configures Storage construction.
type Option func(*Storage)

// WithServerFactory overrides how StartServer builds transports.
func WithServerFactory(f ServerFactory) Option {
	return func(s *Storage) { s.serverFactory = f }
}

// New opens configured providers. It does not listen on any port.
func New(cfg Config, opts ...Option) (*Storage, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	s := &Storage{
		cfg:  cfg,
		auth: auth.New(cfg.Auth),
	}
	for _, opt := range opts {
		opt(s)
	}

	if cfg.Database != nil {
		db, err := database.Open(*cfg.Database)
		if err != nil {
			return nil, fmt.Errorf("storage: database: %w", err)
		}
		s.db = db
	}

	if cfg.FileStorage != nil {
		fs, err := filestorage.Open(*cfg.FileStorage)
		if err != nil {
			if s.db != nil {
				_ = s.db.Close()
			}
			return nil, fmt.Errorf("storage: filestorage: %w", err)
		}
		s.fs = fs
	}

	// When both database and file storage are configured, own the metadata catalog.
	if s.db != nil && s.fs != nil && cfg.CatalogEnabled() {
		sqlDB, ok := s.db.(database.SQLDatabase)
		if !ok {
			_ = s.Close()
			return nil, storerr.Fmt(storerr.CodeUnsupported, "storage: catalog requires SQLDatabase")
		}
		cat, err := catalog.OpenSQL(context.Background(), sqlDB, cfg.Database.Driver, cfg.Catalog.Table)
		if err != nil {
			_ = s.Close()
			return nil, fmt.Errorf("storage: catalog: %w", err)
		}
		s.catalog = cat
		objects := s.fs
		s.fs = &managedFiles{objects: objects, cat: cat}
	}

	return s, nil
}

// Database returns the SQL database, or nil when not configured.
func (s *Storage) Database() database.Database {
	return s.db
}

// SQL returns the database as SQLDatabase when available.
func (s *Storage) SQL() (database.SQLDatabase, error) {
	if s.db == nil {
		return nil, storerr.Fmt(storerr.CodeUnsupported, "storage: database not configured")
	}
	sqlDB, ok := s.db.(database.SQLDatabase)
	if !ok {
		return nil, storerr.ErrUnsupported
	}
	return sqlDB, nil
}

// Files returns the file storage provider, or nil when not configured.
// When a catalog is active this is the managed (object + metadata) facade.
func (s *Storage) Files() filestorage.FileStorage {
	return s.fs
}

// Catalog returns the file metadata index, or nil when not configured.
func (s *Storage) Catalog() catalog.Catalog {
	return s.catalog
}

// SearchFiles lists catalog rows. Requires an active catalog.
func (s *Storage) SearchFiles(ctx context.Context, filter catalog.SearchFilter) ([]catalog.Record, error) {
	if s.catalog == nil {
		return nil, storerr.Fmt(storerr.CodeUnsupported, "storage: catalog not configured (need database + file_storage)")
	}
	return s.catalog.Search(ctx, filter)
}

// Config returns a copy of the active configuration.
func (s *Storage) Config() Config {
	return s.cfg
}

// Authenticator returns the auth helper used by remote transports.
func (s *Storage) Authenticator() *auth.Authenticator {
	return s.auth
}

// HealthCheck verifies process-local dependencies that are configured.
func (s *Storage) HealthCheck(ctx context.Context) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return storerr.ErrClosed
	}
	if s.db != nil {
		if err := s.db.Ping(ctx); err != nil {
			return err
		}
	}
	return nil
}

// ReadyCheck verifies that configured dependencies can serve traffic.
func (s *Storage) ReadyCheck(ctx context.Context) error {
	if err := s.HealthCheck(ctx); err != nil {
		return err
	}
	if s.fs != nil {
		if hc, ok := s.fs.(filestorage.HealthChecker); ok {
			if err := hc.Healthy(ctx); err != nil {
				return err
			}
		}
	}
	return nil
}

// StartServer starts optional HTTP/gRPC transports using ServerConfig from New,
// or the provided override when non-zero ports / flags differ.
func (s *Storage) StartServer(cfg ServerConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return storerr.ErrClosed
	}
	if s.server != nil {
		return storerr.Fmt(storerr.CodeInvalidConfig, "storage: server already started")
	}
	if !cfg.HTTP && !cfg.GRPC {
		return storerr.Fmt(storerr.CodeInvalidConfig, "storage: enable http and/or grpc")
	}
	if s.fs == nil {
		return storerr.Fmt(storerr.CodeUnsupported, "storage: file storage required for server mode")
	}
	if s.serverFactory == nil {
		return storerr.Fmt(storerr.CodeUnsupported, "storage: no server factory configured; import transport wiring or pass WithServerFactory")
	}

	srv, err := s.serverFactory(s, cfg, s.auth)
	if err != nil {
		return err
	}
	s.server = srv
	s.cfg.Server = cfg
	return nil
}

// Server returns the running remote server, if any.
func (s *Storage) Server() Server {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.server
}

// Close shuts down the optional server and configured providers.
func (s *Storage) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}

	var errs []error
	if s.server != nil {
		timeout := s.cfg.Server.ShutdownTimeout
		if timeout <= 0 {
			timeout = 30 * time.Second
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		if err := s.server.Shutdown(ctx); err != nil {
			errs = append(errs, err)
		}
		cancel()
		s.server = nil
	}
	if s.db != nil {
		if err := s.db.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	s.closed = true
	if len(errs) > 0 {
		return fmt.Errorf("storage: close: %v", errs)
	}
	return nil
}

// IsClosed reports whether Close has been called.
func (s *Storage) IsClosed() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.closed
}
