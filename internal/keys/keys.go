// Package keys validates and normalizes logical object keys.
package keys

import (
	"path"
	"strings"
	"unicode"

	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
)

const maxKeyLength = 1024

// Normalize cleans a logical object key to a stable slash-separated form.
// It never resolves filesystem paths; that is the local adapter's job.
func Normalize(key string) (string, error) {
	if err := Validate(key); err != nil {
		return "", err
	}

	key = strings.ReplaceAll(key, "\\", "/")
	key = path.Clean("/" + key)
	key = strings.TrimPrefix(key, "/")

	if key == "" || key == "." {
		return "", storerr.ErrInvalidKey
	}
	if strings.HasPrefix(key, "../") || key == ".." || strings.Contains(key, "/../") {
		return "", storerr.ErrPathTraversal
	}
	return key, nil
}

// Validate checks a key before provider use.
func Validate(key string) error {
	if key == "" {
		return storerr.ErrInvalidKey
	}
	if len(key) > maxKeyLength {
		return storerr.ErrInvalidKey
	}
	if strings.ContainsRune(key, 0) {
		return storerr.ErrInvalidKey
	}

	trimmed := strings.TrimSpace(key)
	if trimmed != key {
		return storerr.ErrInvalidKey
	}
	if strings.HasPrefix(key, "/") || strings.HasPrefix(key, "\\") {
		return storerr.ErrInvalidKey
	}

	for _, r := range key {
		if r == '\n' || r == '\r' || (!unicode.IsPrint(r) && r != '\t') {
			return storerr.ErrInvalidKey
		}
	}

	parts := strings.FieldsFunc(key, func(r rune) bool {
		return r == '/' || r == '\\'
	})
	for _, part := range parts {
		if part == ".." {
			return storerr.ErrPathTraversal
		}
		if part == "" {
			return storerr.ErrInvalidKey
		}
	}
	return nil
}

// BaseName returns the last path segment of a logical key.
func BaseName(key string) string {
	key = strings.ReplaceAll(key, "\\", "/")
	if i := strings.LastIndex(key, "/"); i >= 0 {
		return key[i+1:]
	}
	return key
}
