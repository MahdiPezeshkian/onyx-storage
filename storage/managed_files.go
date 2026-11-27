package storage

import (
	"context"
	"errors"

	"github.com/MahdiPezeshkian/onyx-storage/catalog"
	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
	"github.com/MahdiPezeshkian/onyx-storage/filestorage"
	"github.com/MahdiPezeshkian/onyx-storage/internal/keys"
)

// managedFiles coordinates object IO with the SQL metadata catalog.
type managedFiles struct {
	objects filestorage.FileStorage
	cat     catalog.Catalog
}

func (m *managedFiles) Upload(ctx context.Context, input filestorage.UploadInput) (*filestorage.FileInfo, error) {
	if m.objects == nil {
		return nil, storerr.Fmt(storerr.CodeUnsupported, "storage: file storage not configured")
	}
	info, err := m.objects.Upload(ctx, input)
	if err != nil {
		return nil, err
	}

	category := input.Category
	if category == "" && input.Metadata != nil {
		category = input.Metadata["category"]
	}
	original := ""
	if input.Metadata != nil {
		original = input.Metadata["original_name"]
	}
	if original == "" {
		original = info.Name
	}

	rec := catalog.Record{
		ObjectKey:    info.Key,
		Category:     category,
		ContentType:  info.ContentType,
		Size:         info.Size,
		OriginalName: original,
		Metadata:     cloneStringMap(input.Metadata),
		CreatedAt:    info.CreatedAt,
		UpdatedAt:    info.UpdatedAt,
	}
	if err := m.cat.Insert(ctx, rec); err != nil {
		_ = m.objects.Delete(ctx, info.Key)
		return nil, err
	}

	stored, err := m.cat.GetByKey(ctx, info.Key)
	if err != nil {
		return infoFromObject(info, category), nil
	}
	return infoFromRecord(stored), nil
}

func (m *managedFiles) Download(ctx context.Context, key string) (*filestorage.FileObject, error) {
	obj, err := m.objects.Download(ctx, key)
	if err != nil {
		return nil, err
	}
	if rec, err := m.cat.GetByKey(ctx, key); err == nil {
		size := obj.Info.Size
		obj.Info = *infoFromRecord(rec)
		if obj.Info.Size == 0 {
			obj.Info.Size = size
		}
	}
	return obj, nil
}

func (m *managedFiles) Delete(ctx context.Context, key string) error {
	key, err := keys.Normalize(key)
	if err != nil {
		return err
	}
	catErr := m.cat.DeleteByKey(ctx, key)
	objErr := m.objects.Delete(ctx, key)
	if catErr != nil && !errors.Is(catErr, storerr.ErrNotFound) {
		return catErr
	}
	if objErr != nil && !errors.Is(objErr, storerr.ErrNotFound) {
		return objErr
	}
	if errors.Is(catErr, storerr.ErrNotFound) && errors.Is(objErr, storerr.ErrNotFound) {
		return storerr.ErrNotFound
	}
	return nil
}

func (m *managedFiles) Exists(ctx context.Context, key string) (bool, error) {
	if _, err := m.cat.GetByKey(ctx, key); err == nil {
		return true, nil
	} else if !errors.Is(err, storerr.ErrNotFound) {
		return false, err
	}
	return m.objects.Exists(ctx, key)
}

func (m *managedFiles) Stat(ctx context.Context, key string) (*filestorage.FileInfo, error) {
	rec, err := m.cat.GetByKey(ctx, key)
	if err == nil {
		return infoFromRecord(rec), nil
	}
	if !errors.Is(err, storerr.ErrNotFound) {
		return nil, err
	}
	// Fall back to object store for orphaned blobs.
	return m.objects.Stat(ctx, key)
}

func infoFromRecord(rec *catalog.Record) *filestorage.FileInfo {
	name := rec.OriginalName
	if name == "" {
		name = keys.BaseName(rec.ObjectKey)
	}
	return &filestorage.FileInfo{
		ID:          rec.ID,
		Key:         rec.ObjectKey,
		Name:        name,
		Category:    rec.Category,
		Size:        rec.Size,
		ContentType: rec.ContentType,
		CreatedAt:   rec.CreatedAt,
		UpdatedAt:   rec.UpdatedAt,
		Metadata:    cloneStringMap(rec.Metadata),
	}
}

func infoFromObject(info *filestorage.FileInfo, category string) *filestorage.FileInfo {
	if info == nil {
		return nil
	}
	out := *info
	out.Category = category
	return &out
}

func cloneStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
