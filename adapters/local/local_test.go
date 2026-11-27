package local_test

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

func TestUploadDownloadDelete(t *testing.T) {
	s, err := local.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	content := []byte("hello local")

	info, err := s.Upload(ctx, filestorage.UploadInput{
		Key:         "a/b.txt",
		Reader:      bytes.NewReader(content),
		Size:        int64(len(content)),
		ContentType: "text/plain",
		Metadata:    map[string]string{"k": "v"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if info.Size != int64(len(content)) {
		t.Fatalf("size=%d", info.Size)
	}

	obj, err := s.Download(ctx, "a/b.txt")
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(obj.Reader)
	_ = obj.Reader.Close()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, content) {
		t.Fatalf("got %q", got)
	}
	if info.Metadata["k"] != "v" {
		t.Fatalf("upload metadata=%v", info.Metadata)
	}

	st, err := s.Stat(ctx, "a/b.txt")
	if err != nil {
		t.Fatal(err)
	}
	if st.Size != int64(len(content)) {
		t.Fatalf("stat size=%d", st.Size)
	}

	if err := s.Delete(ctx, "a/b.txt"); err != nil {
		t.Fatal(err)
	}
	exists, err := s.Exists(ctx, "a/b.txt")
	if err != nil || exists {
		t.Fatalf("exists=%v err=%v", exists, err)
	}
}

func TestPathTraversal(t *testing.T) {
	s, err := local.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Upload(context.Background(), filestorage.UploadInput{
		Key:    "../../../etc/passwd",
		Reader: bytes.NewReader([]byte("x")),
		Size:   1,
	})
	if !errors.Is(err, storerr.ErrPathTraversal) {
		t.Fatalf("got %v", err)
	}
}

func TestNotFound(t *testing.T) {
	s, err := local.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Download(context.Background(), "missing.txt")
	if !errors.Is(err, storerr.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestMaxUploadSize(t *testing.T) {
	s, err := local.New(t.TempDir(), local.WithMaxUploadSize(4))
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Upload(context.Background(), filestorage.UploadInput{
		Key:    "big.bin",
		Reader: bytes.NewReader([]byte("12345")),
		Size:   5,
	})
	if !errors.Is(err, storerr.ErrFileTooLarge) {
		t.Fatalf("got %v", err)
	}

	info, err := s.Upload(context.Background(), filestorage.UploadInput{
		Key:    "ok.bin",
		Reader: bytes.NewReader([]byte("1234")),
		Size:   4,
	})
	if err != nil {
		t.Fatal(err)
	}
	if info.Size != 4 {
		t.Fatalf("size=%d", info.Size)
	}
}
