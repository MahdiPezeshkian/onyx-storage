package conformance_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/MahdiPezeshkian/onyx-storage/adapters/local"
	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
	"github.com/MahdiPezeshkian/onyx-storage/filestorage"
)

// RunFileStorageConformanceTests exercises the shared FileStorage contract.
func RunFileStorageConformanceTests(t *testing.T, factory func(t *testing.T) filestorage.FileStorage) {
	t.Helper()
	fs := factory(t)
	ctx := context.Background()
	content := []byte("conformance-payload")

	_, err := fs.Upload(ctx, filestorage.UploadInput{
		Key:         "conform/item.bin",
		Reader:      bytes.NewReader(content),
		Size:        int64(len(content)),
		ContentType: "application/octet-stream",
	})
	if err != nil {
		t.Fatalf("upload: %v", err)
	}

	ok, err := fs.Exists(ctx, "conform/item.bin")
	if err != nil || !ok {
		t.Fatalf("exists: ok=%v err=%v", ok, err)
	}

	obj, err := fs.Download(ctx, "conform/item.bin")
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	got, err := io.ReadAll(obj.Reader)
	_ = obj.Reader.Close()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Fatalf("content mismatch")
	}

	if _, err := fs.Stat(ctx, "conform/item.bin"); err != nil {
		t.Fatalf("stat: %v", err)
	}

	if err := fs.Delete(ctx, "conform/item.bin"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	_, err = fs.Download(ctx, "conform/item.bin")
	if !errors.Is(err, storerr.ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestLocalConformance(t *testing.T) {
	RunFileStorageConformanceTests(t, func(t *testing.T) filestorage.FileStorage {
		s, err := local.New(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		return s
	})
}
