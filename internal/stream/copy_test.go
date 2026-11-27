package stream_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/MahdiPezeshkian/onyx-storage/internal/stream"
)

func TestCopy(t *testing.T) {
	var dst bytes.Buffer
	src := strings.NewReader("hello")
	n, err := stream.Copy(context.Background(), &dst, src)
	if err != nil || n != 5 || dst.String() != "hello" {
		t.Fatalf("n=%d err=%v dst=%q", n, err, dst.String())
	}
}

func TestCopyCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var dst bytes.Buffer
	_, err := stream.Copy(ctx, &dst, strings.NewReader(strings.Repeat("x", 100000)))
	if err == nil {
		t.Fatal("expected cancellation error")
	}
}

func TestCopyRespectsDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	time.Sleep(time.Millisecond)
	var dst bytes.Buffer
	_, err := stream.Copy(ctx, &dst, strings.NewReader(strings.Repeat("x", 100000)))
	if err == nil {
		t.Fatal("expected deadline error")
	}
}

func TestMaxBytesReaderOversize(t *testing.T) {
	src := strings.NewReader("abcdef")
	r := stream.MaxBytesReader(src, 3)
	var dst bytes.Buffer
	n, err := stream.Copy(context.Background(), &dst, r)
	if err != stream.ErrLimitExceeded {
		t.Fatalf("err=%v", err)
	}
	if n != 3 || dst.String() != "abc" {
		t.Fatalf("n=%d dst=%q", n, dst.String())
	}
}

func TestMaxBytesReaderExactEOF(t *testing.T) {
	src := strings.NewReader("abc")
	r := stream.MaxBytesReader(src, 3)
	var dst bytes.Buffer
	n, err := stream.Copy(context.Background(), &dst, r)
	if err != nil || n != 3 || dst.String() != "abc" {
		t.Fatalf("n=%d err=%v dst=%q", n, err, dst.String())
	}
}
