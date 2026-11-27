// Package stream provides context-aware copy helpers for storage I/O.
package stream

import (
	"context"
	"errors"
	"io"
)

const defaultBufSize = 32 * 1024

// ErrLimitExceeded is returned by MaxBytesReader when more than n bytes are read.
var ErrLimitExceeded = errors.New("stream: byte limit exceeded")

// Copy copies from src to dst until EOF or context cancellation.
// It avoids loading the full stream into memory.
func Copy(ctx context.Context, dst io.Writer, src io.Reader) (int64, error) {
	return CopyBuffer(ctx, dst, src, make([]byte, defaultBufSize))
}

// CopyBuffer is like Copy but uses the provided buffer.
func CopyBuffer(ctx context.Context, dst io.Writer, src io.Reader, buf []byte) (int64, error) {
	if len(buf) == 0 {
		buf = make([]byte, defaultBufSize)
	}

	var written int64
	for {
		if err := ctx.Err(); err != nil {
			return written, err
		}

		nr, readErr := src.Read(buf)
		if nr > 0 {
			nw, writeErr := dst.Write(buf[:nr])
			if nw > 0 {
				written += int64(nw)
			}
			if writeErr != nil {
				return written, writeErr
			}
			if nr != nw {
				return written, io.ErrShortWrite
			}
		}
		if readErr == io.EOF {
			return written, nil
		}
		if readErr != nil {
			return written, readErr
		}
	}
}

// LimitedReader returns an io.Reader that reads at most n bytes from r.
// If n < 0 the original reader is returned unchanged.
// Excess bytes are truncated silently (same as io.LimitReader).
func LimitedReader(r io.Reader, n int64) io.Reader {
	if n < 0 {
		return r
	}
	return io.LimitReader(r, n)
}

// MaxBytesReader returns an io.Reader that reads at most n bytes from r.
// Reading past the limit returns ErrLimitExceeded. If n < 0 the original
// reader is returned unchanged. If n == 0, the first Read that would
// consume a byte returns ErrLimitExceeded.
func MaxBytesReader(r io.Reader, n int64) io.Reader {
	if n < 0 {
		return r
	}
	return &maxBytesReader{r: r, n: n}
}

type maxBytesReader struct {
	r   io.Reader
	n   int64
	err error
}

func (l *maxBytesReader) Read(p []byte) (int, error) {
	if l.err != nil {
		return 0, l.err
	}
	if len(p) == 0 {
		return 0, nil
	}
	if l.n <= 0 {
		// Probe one byte to distinguish clean EOF from oversize input.
		var b [1]byte
		nr, err := l.r.Read(b[:])
		if nr > 0 {
			l.err = ErrLimitExceeded
			return 0, ErrLimitExceeded
		}
		if err != nil {
			l.err = err
			return 0, err
		}
		l.err = ErrLimitExceeded
		return 0, ErrLimitExceeded
	}
	if int64(len(p)) > l.n {
		p = p[:l.n]
	}
	nr, err := l.r.Read(p)
	if nr > 0 {
		l.n -= int64(nr)
	}
	if err != nil {
		l.err = err
	}
	return nr, err
}
