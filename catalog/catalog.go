// Package catalog stores searchable file metadata in SQL.
// Object bytes live in filestorage; this package is the index.
package catalog

import (
	"context"
	"time"
)

// Record is one indexed file row.
type Record struct {
	ID           string            `json:"id"`
	ObjectKey    string            `json:"object_key"`
	Category     string            `json:"category,omitempty"`
	ContentType  string            `json:"content_type,omitempty"`
	Size         int64             `json:"size"`
	OriginalName string            `json:"original_name,omitempty"`
	Metadata     map[string]string `json:"metadata,omitempty"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

// SearchFilter selects catalog rows for listing.
type SearchFilter struct {
	Category    string
	ContentType string
	Prefix      string
	CreatedFrom *time.Time
	CreatedTo   *time.Time
	Limit       int
	Offset      int
}

// Catalog is the file metadata index.
type Catalog interface {
	EnsureSchema(ctx context.Context) error
	Insert(ctx context.Context, rec Record) error
	GetByKey(ctx context.Context, objectKey string) (*Record, error)
	GetByID(ctx context.Context, id string) (*Record, error)
	DeleteByKey(ctx context.Context, objectKey string) error
	Search(ctx context.Context, filter SearchFilter) ([]Record, error)
}
