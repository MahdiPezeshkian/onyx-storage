// Package local implements filesystem-backed object storage.
package local

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
	"github.com/MahdiPezeshkian/onyx-storage/filestorage"
	"github.com/MahdiPezeshkian/onyx-storage/internal/keys"
	"github.com/MahdiPezeshkian/onyx-storage/internal/stream"
)

func init() {
	filestorage.Register("local", Open)
}

// Open constructs local file storage from filestorage.Config.
func Open(cfg filestorage.Config) (filestorage.FileStorage, error) {
	if cfg.Local == nil || cfg.Local.BasePath == "" {
		return nil, storerr.ErrInvalidConfig
	}
	var opts []Option
	if cfg.Local.MaxUploadSize > 0 {
		opts = append(opts, WithMaxUploadSize(cfg.Local.MaxUploadSize))
	}
	return New(cfg.Local.BasePath, opts...)
}

// Storage stores objects under a base directory using logical keys.
// Metadata (content-type, category, …) belongs in the SQL catalog when enabled;
// this adapter only persists object bytes.
type Storage struct {
	base    string
	maxSize int64 // 0 = unlimited
}

// Option configures local Storage construction.
type Option func(*Storage)

// WithMaxUploadSize rejects uploads larger than n bytes (0 disables the limit).
func WithMaxUploadSize(n int64) Option {
	return func(s *Storage) {
		if n > 0 {
			s.maxSize = n
		}
	}
}

// New creates local storage rooted at basePath.
func New(basePath string, opts ...Option) (*Storage, error) {
	abs, err := filepath.Abs(basePath)
	if err != nil {
		return nil, storerr.Wrap(storerr.CodeInvalidConfig, "local: resolve base path", err)
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, storerr.Wrap(storerr.CodeInternal, "local: create base path", err)
	}
	s := &Storage{base: abs}
	for _, opt := range opts {
		opt(s)
	}
	return s, nil
}

func (s *Storage) Upload(ctx context.Context, input filestorage.UploadInput) (*filestorage.FileInfo, error) {
	key, err := keys.Normalize(input.Key)
	if err != nil {
		return nil, err
	}
	if input.Reader == nil {
		return nil, storerr.Fmt(storerr.CodeInvalidConfig, "local: upload reader is nil")
	}
	if s.maxSize > 0 && input.Size > 0 && input.Size > s.maxSize {
		return nil, storerr.ErrFileTooLarge
	}

	dest, err := s.resolve(key)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return nil, storerr.Wrap(storerr.CodeInternal, "local: mkdir", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(dest), ".onyx-upload-*")
	if err != nil {
		return nil, storerr.Wrap(storerr.CodeInternal, "local: create temp", err)
	}
	tmpName := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}()

	reader := input.Reader
	if s.maxSize > 0 {
		limit := s.maxSize
		if input.Size > 0 && input.Size < limit {
			limit = input.Size
		}
		reader = stream.MaxBytesReader(reader, limit)
	} else if input.Size >= 0 {
		reader = stream.LimitedReader(reader, input.Size)
	}
	written, err := stream.Copy(ctx, tmp, reader)
	if err != nil {
		if errors.Is(err, stream.ErrLimitExceeded) {
			return nil, storerr.ErrFileTooLarge
		}
		return nil, storerr.Wrap(storerr.CodeInternal, "local: write", err)
	}
	if err := tmp.Sync(); err != nil {
		return nil, storerr.Wrap(storerr.CodeInternal, "local: sync", err)
	}
	if err := tmp.Close(); err != nil {
		return nil, storerr.Wrap(storerr.CodeInternal, "local: close temp", err)
	}

	if err := os.Rename(tmpName, dest); err != nil {
		return nil, storerr.Wrap(storerr.CodeInternal, "local: rename", err)
	}

	contentType := input.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	info, err := os.Stat(dest)
	if err != nil {
		return nil, storerr.Wrap(storerr.CodeInternal, "local: stat", err)
	}

	meta := cloneMap(input.Metadata)
	return &filestorage.FileInfo{
		Key:         key,
		Name:        keys.BaseName(key),
		Category:    input.Category,
		Size:        written,
		ContentType: contentType,
		CreatedAt:   info.ModTime(),
		UpdatedAt:   info.ModTime(),
		Metadata:    meta,
	}, nil
}

func (s *Storage) Download(ctx context.Context, key string) (*filestorage.FileObject, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key, err := keys.Normalize(key)
	if err != nil {
		return nil, err
	}
	dest, err := s.resolve(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(dest)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, storerr.ErrNotFound
		}
		return nil, storerr.Wrap(storerr.CodeInternal, "local: open", err)
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, storerr.Wrap(storerr.CodeInternal, "local: stat", err)
	}
	return &filestorage.FileObject{
		Info: filestorage.FileInfo{
			Key:         key,
			Name:        keys.BaseName(key),
			Size:        st.Size(),
			ContentType: "application/octet-stream",
			CreatedAt:   st.ModTime(),
			UpdatedAt:   st.ModTime(),
		},
		Reader: f,
	}, nil
}

func (s *Storage) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	key, err := keys.Normalize(key)
	if err != nil {
		return err
	}
	dest, err := s.resolve(key)
	if err != nil {
		return err
	}
	if err := os.Remove(dest); err != nil {
		if os.IsNotExist(err) {
			return storerr.ErrNotFound
		}
		return storerr.Wrap(storerr.CodeInternal, "local: remove", err)
	}
	// Best-effort cleanup of legacy sidecar files from older versions.
	_ = os.Remove(dest + ".onyx-meta.json")
	return nil
}

func (s *Storage) Exists(ctx context.Context, key string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	key, err := keys.Normalize(key)
	if err != nil {
		return false, err
	}
	dest, err := s.resolve(key)
	if err != nil {
		return false, err
	}
	_, err = os.Stat(dest)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, storerr.Wrap(storerr.CodeInternal, "local: stat", err)
	}
	return true, nil
}

func (s *Storage) Stat(ctx context.Context, key string) (*filestorage.FileInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key, err := keys.Normalize(key)
	if err != nil {
		return nil, err
	}
	dest, err := s.resolve(key)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(dest)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, storerr.ErrNotFound
		}
		return nil, storerr.Wrap(storerr.CodeInternal, "local: stat", err)
	}
	return &filestorage.FileInfo{
		Key:         key,
		Name:        keys.BaseName(key),
		Size:        st.Size(),
		ContentType: "application/octet-stream",
		CreatedAt:   st.ModTime(),
		UpdatedAt:   st.ModTime(),
	}, nil
}

// Healthy implements filestorage.HealthChecker.
func (s *Storage) Healthy(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	st, err := os.Stat(s.base)
	if err != nil {
		return storerr.Wrap(storerr.CodeUnavailable, "local: base path", err)
	}
	if !st.IsDir() {
		return storerr.Fmt(storerr.CodeUnavailable, "local: base path is not a directory")
	}
	return nil
}

func (s *Storage) resolve(key string) (string, error) {
	joined := filepath.Join(s.base, filepath.FromSlash(key))
	abs, err := filepath.Abs(joined)
	if err != nil {
		return "", storerr.Wrap(storerr.CodeInvalidKey, "local: resolve", err)
	}
	base := s.base
	if !strings.HasSuffix(base, string(os.PathSeparator)) {
		base += string(os.PathSeparator)
	}
	if abs != s.base && !strings.HasPrefix(abs, base) {
		return "", storerr.ErrPathTraversal
	}
	return abs, nil
}

func cloneMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
