package keys_test

import (
	"errors"
	"testing"

	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
	"github.com/MahdiPezeshkian/onyx-storage/internal/keys"
)

func TestNormalize(t *testing.T) {
	got, err := keys.Normalize(`docs\2026\report.pdf`)
	if err != nil {
		t.Fatal(err)
	}
	if got != "docs/2026/report.pdf" {
		t.Fatalf("got %q", got)
	}
}

func TestRejectTraversal(t *testing.T) {
	_, err := keys.Normalize("../etc/passwd")
	if !errors.Is(err, storerr.ErrPathTraversal) {
		t.Fatalf("got %v", err)
	}
}

func TestRejectEmpty(t *testing.T) {
	_, err := keys.Normalize("")
	if !errors.Is(err, storerr.ErrInvalidKey) {
		t.Fatalf("got %v", err)
	}
}

func TestRejectAbsolute(t *testing.T) {
	_, err := keys.Normalize("/etc/passwd")
	if !errors.Is(err, storerr.ErrInvalidKey) {
		t.Fatalf("got %v", err)
	}
}
