// Package filestorage defines the stream-oriented object storage API.
package filestorage

import (
	"context"
	"io"
	"time"
)

// FileStorage is the provider-independent object storage contract.
// Implementations must stream uploads and downloads and must not buffer
// entire objects in memory.
type FileStorage interface {
	Upload(ctx context.Context, input UploadInput) (*FileInfo, error)
	Download(ctx context.Context, key string) (*FileObject, error)
	Delete(ctx context.Context, key string) error
	Exists(ctx context.Context, key string) (bool, error)
	Stat(ctx context.Context, key string) (*FileInfo, error)
}

// UploadInput describes a streaming upload.
// Size may be -1 when the content length is unknown.
type UploadInput struct {
	Key         string
	Reader      io.Reader
	Size        int64
	ContentType string
	Category    string            // searchable class, e.g. image|video|file
	Metadata    map[string]string
}

// FileInfo is provider-independent object metadata.
// Unsupported fields remain zero values.
// When a SQL catalog is enabled, ID/Category/ContentType come from the catalog.
type FileInfo struct {
	ID          string            `json:"id,omitempty"`
	Key         string            `json:"key"`
	Name        string            `json:"name,omitempty"`
	Category    string            `json:"category,omitempty"`
	Size        int64             `json:"size"`
	ContentType string            `json:"content_type,omitempty"`
	ETag        string            `json:"etag,omitempty"`
	Hash        string            `json:"hash,omitempty"`
	CreatedAt   time.Time         `json:"created_at,omitempty"`
	UpdatedAt   time.Time         `json:"updated_at,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
	CID         string            `json:"cid,omitempty"`
}

// FileObject is a streaming download result.
// Callers must Close the Reader.
type FileObject struct {
	Info   FileInfo
	Reader io.ReadCloser
}

// HealthChecker is an optional interface adapters may implement for readiness.
type HealthChecker interface {
	Healthy(ctx context.Context) error
}
