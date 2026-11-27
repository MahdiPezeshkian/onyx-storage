// Package minio configures S3-compatible storage for MinIO defaults.
package minio

import (
	"github.com/MahdiPezeshkian/onyx-storage/adapters/s3"
	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
	"github.com/MahdiPezeshkian/onyx-storage/filestorage"
)

func init() {
	filestorage.Register("minio", Open)
}

// Open constructs MinIO storage by adapting S3 settings.
func Open(cfg filestorage.Config) (filestorage.FileStorage, error) {
	if cfg.MinIO == nil {
		return nil, storerr.ErrInvalidConfig
	}
	s3cfg := *cfg.MinIO
	if s3cfg.Region == "" {
		s3cfg.Region = "us-east-1"
	}
	if s3cfg.Endpoint == "" {
		s3cfg.Endpoint = "http://127.0.0.1:9000"
	}
	s3cfg.PathStyle = true
	return s3.New(&s3cfg)
}
