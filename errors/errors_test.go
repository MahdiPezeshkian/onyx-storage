package errors_test

import (
	"errors"
	"testing"

	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
)

func TestSentinelIs(t *testing.T) {
	wrapped := storerr.Wrap(storerr.CodeNotFound, "missing", errors.New("no rows"))
	if !errors.Is(wrapped, storerr.ErrNotFound) {
		t.Fatal("expected errors.Is to match ErrNotFound")
	}
	if storerr.CodeOf(wrapped) != storerr.CodeNotFound {
		t.Fatalf("code = %s", storerr.CodeOf(wrapped))
	}
}

func TestNewErrorHasCode(t *testing.T) {
	err := storerr.ErrInvalidKey
	if err.Code != storerr.CodeInvalidKey {
		t.Fatalf("sentinel missing code: %s", err.Code)
	}
	if !storerr.IsCode(err, storerr.CodeInvalidKey) {
		t.Fatal("IsCode failed")
	}
}
