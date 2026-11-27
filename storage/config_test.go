package storage_test

import (
	"testing"

	"github.com/MahdiPezeshkian/onyx-storage/database"
	"github.com/MahdiPezeshkian/onyx-storage/filestorage"
	"github.com/MahdiPezeshkian/onyx-storage/storage"
)

func TestValidateRequiresComponent(t *testing.T) {
	err := storage.Config{}.Validate()
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestValidateFileOnly(t *testing.T) {
	cfg := storage.Config{
		FileStorage: &filestorage.Config{
			Driver: "local",
			Local:  &filestorage.LocalConfig{BasePath: "./data"},
		},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestValidateDatabaseOnly(t *testing.T) {
	cfg := storage.Config{
		Database: &database.Config{
			Driver: "sqlite",
			DSN:    "file:test.db",
		},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestDefaultConfigValid(t *testing.T) {
	cfg := storage.DefaultConfig()
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}
