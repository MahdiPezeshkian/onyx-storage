// Package config loads YAML and environment overrides for the standalone binary.
package config

import (
	"fmt"
	"os"
	"strconv"

	"gopkg.in/yaml.v3"

	"github.com/MahdiPezeshkian/onyx-storage/database"
	"github.com/MahdiPezeshkian/onyx-storage/filestorage"
	"github.com/MahdiPezeshkian/onyx-storage/storage"
)

// Load reads optional YAML from path, applies environment overrides, and validates.
func Load(path string) (storage.Config, error) {
	cfg := storage.DefaultConfig()
	// Standalone service enables HTTP by default.
	cfg.Server.HTTP = true
	cfg.Server.Host = "0.0.0.0"

	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return storage.Config{}, fmt.Errorf("config: read: %w", err)
		}
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return storage.Config{}, fmt.Errorf("config: parse: %w", err)
		}
	}

	applyEnv(&cfg)

	if err := cfg.Validate(); err != nil {
		return storage.Config{}, err
	}
	return cfg, nil
}

func applyEnv(cfg *storage.Config) {
	if v := os.Getenv("DATABASE_DRIVER"); v != "" {
		ensureDB(cfg).Driver = v
	}
	if v := os.Getenv("DATABASE_DSN"); v != "" {
		ensureDB(cfg).DSN = v
	}
	if v := os.Getenv("FILE_STORAGE_DRIVER"); v != "" {
		ensureFS(cfg).Driver = v
	}
	if v := os.Getenv("FILE_STORAGE_BASE_PATH"); v != "" {
		fs := ensureFS(cfg)
		if fs.Local == nil {
			fs.Local = &filestorage.LocalConfig{}
		}
		fs.Local.BasePath = v
		if fs.Driver == "" {
			fs.Driver = "local"
		}
	}
	if v := os.Getenv("S3_ENDPOINT"); v != "" {
		fs := ensureFS(cfg)
		if fs.S3 == nil {
			fs.S3 = &filestorage.S3Config{}
		}
		fs.S3.Endpoint = v
	}
	if v := os.Getenv("S3_BUCKET"); v != "" {
		fs := ensureFS(cfg)
		if fs.S3 == nil {
			fs.S3 = &filestorage.S3Config{}
		}
		fs.S3.Bucket = v
	}
	if v := os.Getenv("S3_REGION"); v != "" {
		fs := ensureFS(cfg)
		if fs.S3 == nil {
			fs.S3 = &filestorage.S3Config{}
		}
		fs.S3.Region = v
	}
	if v := os.Getenv("S3_ACCESS_KEY"); v != "" {
		fs := ensureFS(cfg)
		if fs.S3 == nil {
			fs.S3 = &filestorage.S3Config{}
		}
		fs.S3.AccessKey = v
	}
	if v := os.Getenv("S3_SECRET_KEY"); v != "" {
		fs := ensureFS(cfg)
		if fs.S3 == nil {
			fs.S3 = &filestorage.S3Config{}
		}
		fs.S3.SecretKey = v
	}
	if v := os.Getenv("SERVER_HOST"); v != "" {
		cfg.Server.Host = v
	}
	if v := os.Getenv("SERVER_PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			cfg.Server.Port = p
		}
	}
	if v := os.Getenv("SERVER_GRPC_PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			cfg.Server.GRPCPort = p
		}
	}
	if v := os.Getenv("ONYX_API_KEY"); v != "" {
		cfg.Auth.Enabled = true
		cfg.Auth.APIKeys = append(cfg.Auth.APIKeys, v)
		cfg.Auth.BearerTokens = append(cfg.Auth.BearerTokens, v)
	}
}

func ensureDB(cfg *storage.Config) *database.Config {
	if cfg.Database == nil {
		db := database.Config{Pool: database.DefaultPool()}
		cfg.Database = &db
	}
	return cfg.Database
}

func ensureFS(cfg *storage.Config) *filestorage.Config {
	if cfg.FileStorage == nil {
		fs := filestorage.Config{}
		cfg.FileStorage = &fs
	}
	return cfg.FileStorage
}
