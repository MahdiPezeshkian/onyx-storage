package local_test

import (
	"bytes"
	"context"
	"io"
	"testing"

	"github.com/MahdiPezeshkian/onyx-storage/adapters/local"
	"github.com/MahdiPezeshkian/onyx-storage/filestorage"
)

func BenchmarkFileUpload10MB(b *testing.B) {
	s, err := local.New(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	payload := bytes.Repeat([]byte("x"), 10<<20)
	ctx := context.Background()
	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := s.Upload(ctx, filestorage.UploadInput{
			Key:    "bench/upload.bin",
			Reader: bytes.NewReader(payload),
			Size:   int64(len(payload)),
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFileDownload10MB(b *testing.B) {
	s, err := local.New(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	payload := bytes.Repeat([]byte("y"), 10<<20)
	ctx := context.Background()
	if _, err := s.Upload(ctx, filestorage.UploadInput{
		Key:    "bench/download.bin",
		Reader: bytes.NewReader(payload),
		Size:   int64(len(payload)),
	}); err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		obj, err := s.Download(ctx, "bench/download.bin")
		if err != nil {
			b.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, obj.Reader)
		_ = obj.Reader.Close()
	}
}
