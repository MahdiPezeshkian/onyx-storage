package storage

import (
	"time"

	"github.com/MahdiPezeshkian/onyx-storage/database"
	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
	"github.com/MahdiPezeshkian/onyx-storage/filestorage"
	"github.com/MahdiPezeshkian/onyx-storage/internal/auth"
)

// Config configures an embedded or standalone storage instance.
// Database and FileStorage are independently optional; at least one is required.
// When both are set, CatalogEnabled() (default true) owns onyx_files metadata.
type Config struct {
	Database      *database.Config    `yaml:"database,omitempty" json:"database,omitempty"`
	FileStorage   *filestorage.Config `yaml:"file_storage,omitempty" json:"file_storage,omitempty"`
	Catalog       CatalogConfig       `yaml:"catalog" json:"catalog"`
	Server        ServerConfig        `yaml:"server" json:"server"`
	Auth          auth.Config         `yaml:"auth" json:"auth"`
	Observability ObservabilityConfig `yaml:"observability" json:"observability"`
}

// CatalogConfig controls the SQL file metadata index.
type CatalogConfig struct {
	// Enabled defaults to true when nil and both database + file_storage exist.
	Enabled *bool  `yaml:"enabled,omitempty" json:"enabled,omitempty"`
	Table   string `yaml:"table,omitempty" json:"table,omitempty"` // default onyx_files
}

// CatalogEnabled reports whether the metadata catalog should be opened.
func (c Config) CatalogEnabled() bool {
	if c.Database == nil || c.FileStorage == nil {
		return false
	}
	if c.Catalog.Enabled == nil {
		return true
	}
	return *c.Catalog.Enabled
}

// ServerConfig configures optional HTTP/gRPC exposure.
type ServerConfig struct {
	Host            string        `yaml:"host" json:"host"`
	Port            int           `yaml:"port" json:"port"`
	GRPCPort        int           `yaml:"grpc_port" json:"grpc_port"`
	HTTP            bool          `yaml:"http" json:"http"`
	GRPC            bool          `yaml:"grpc" json:"grpc"`
	ReadTimeout     time.Duration `yaml:"read_timeout" json:"read_timeout"`
	WriteTimeout    time.Duration `yaml:"write_timeout" json:"write_timeout"`
	IdleTimeout     time.Duration `yaml:"idle_timeout" json:"idle_timeout"`
	ShutdownTimeout time.Duration `yaml:"shutdown_timeout" json:"shutdown_timeout"`
	MaxRequestSize  int64         `yaml:"max_request_size" json:"max_request_size"`
}

// ObservabilityConfig is reserved for optional logging/metrics/tracing hooks.
// Hooks are no-ops unless wired by the host application.
type ObservabilityConfig struct {
	Logging LoggingConfig `yaml:"logging" json:"logging"`
	Metrics MetricsConfig `yaml:"metrics" json:"metrics"`
	Tracing TracingConfig `yaml:"tracing" json:"tracing"`
}

type LoggingConfig struct {
	Level  string `yaml:"level" json:"level"`
	Format string `yaml:"format" json:"format"`
}

type MetricsConfig struct {
	Enabled bool   `yaml:"enabled" json:"enabled"`
	Path    string `yaml:"path" json:"path"`
}

type TracingConfig struct {
	Enabled     bool   `yaml:"enabled" json:"enabled"`
	Endpoint    string `yaml:"endpoint" json:"endpoint"`
	ServiceName string `yaml:"service_name" json:"service_name"`
}

// DefaultConfig returns safe defaults for local development.
// Database and file storage are both enabled with SQLite + local disk.
func DefaultConfig() Config {
	db := database.Config{
		Driver: "sqlite",
		DSN:    "file:onyx.db?cache=shared&mode=rwc",
		Pool: database.PoolConfig{
			MaxOpenConns:    1,
			MaxIdleConns:    1,
			ConnMaxLifetime: 5 * time.Minute,
			ConnMaxIdleTime: 2 * time.Minute,
		},
	}
	fs := filestorage.Config{
		Driver: "local",
		Local:  &filestorage.LocalConfig{BasePath: "./data/files"},
	}
	return Config{
		Database:    &db,
		FileStorage: &fs,
		Server: ServerConfig{
			Host:            "127.0.0.1",
			Port:            8080,
			GRPCPort:        9090,
			HTTP:            false,
			GRPC:            false,
			ReadTimeout:     30 * time.Second,
			WriteTimeout:    60 * time.Second,
			IdleTimeout:     120 * time.Second,
			ShutdownTimeout: 30 * time.Second,
			MaxRequestSize:  100 * 1024 * 1024,
		},
		Auth: auth.Config{Enabled: false},
		Observability: ObservabilityConfig{
			Logging: LoggingConfig{Level: "info", Format: "json"},
			Metrics: MetricsConfig{Enabled: false, Path: "/metrics"},
			Tracing: TracingConfig{Enabled: false, ServiceName: "onyx-storage"},
		},
	}
}

// Validate checks configuration before opening providers.
func (c Config) Validate() error {
	if c.Database == nil && c.FileStorage == nil {
		return storerr.Fmt(storerr.CodeInvalidConfig, "storage: at least one of database or file_storage is required")
	}
	if c.Database != nil {
		if c.Database.Driver == "" {
			return storerr.Fmt(storerr.CodeInvalidConfig, "storage: database.driver is required")
		}
		if _, _, err := database.ResolveDSN(*c.Database); err != nil {
			return err
		}
	}
	if c.FileStorage != nil {
		if c.FileStorage.Driver == "" {
			return storerr.Fmt(storerr.CodeInvalidConfig, "storage: file_storage.driver is required")
		}
		switch c.FileStorage.Driver {
		case "local":
			if c.FileStorage.Local == nil || c.FileStorage.Local.BasePath == "" {
				return storerr.Fmt(storerr.CodeInvalidConfig, "storage: local.base_path is required")
			}
		case "s3":
			if c.FileStorage.S3 == nil || c.FileStorage.S3.Bucket == "" {
				return storerr.Fmt(storerr.CodeInvalidConfig, "storage: s3.bucket is required")
			}
		case "minio":
			if c.FileStorage.MinIO == nil || c.FileStorage.MinIO.Bucket == "" {
				return storerr.Fmt(storerr.CodeInvalidConfig, "storage: minio.bucket is required")
			}
		}
	}
	if c.Server.HTTP || c.Server.GRPC {
		if c.FileStorage == nil {
			return storerr.Fmt(storerr.CodeInvalidConfig, "storage: remote server requires file_storage")
		}
		if c.Server.Port <= 0 && c.Server.HTTP {
			return storerr.Fmt(storerr.CodeInvalidConfig, "storage: server.port is required for HTTP")
		}
		if c.Server.GRPCPort <= 0 && c.Server.GRPC {
			return storerr.Fmt(storerr.CodeInvalidConfig, "storage: server.grpc_port is required for gRPC")
		}
		if c.Auth.Enabled && len(c.Auth.APIKeys) == 0 && len(c.Auth.BearerTokens) == 0 {
			return storerr.Fmt(storerr.CodeInvalidConfig, "storage: auth.enabled requires api_keys or bearer_tokens")
		}
	}
	return nil
}
