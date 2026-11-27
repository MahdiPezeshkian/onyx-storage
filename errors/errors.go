// Package errors defines stable, provider-independent storage errors.
package errors

import (
	"errors"
	"fmt"
)

// Code identifies a stable error class suitable for remote API mapping.
type Code string

const (
	CodeNotFound       Code = "NOT_FOUND"
	CodeAlreadyExists  Code = "ALREADY_EXISTS"
	CodeInvalidKey     Code = "INVALID_KEY"
	CodeInvalidConfig  Code = "INVALID_CONFIG"
	CodeUnsupported    Code = "UNSUPPORTED"
	CodePathTraversal  Code = "PATH_TRAVERSAL"
	CodeFileTooLarge   Code = "FILE_TOO_LARGE"
	CodeUnauthorized   Code = "UNAUTHORIZED"
	CodeForbidden      Code = "FORBIDDEN"
	CodeInternal       Code = "INTERNAL"
	CodeClosed         Code = "CLOSED"
	CodeUnavailable    Code = "UNAVAILABLE"
)

// Error is the library's typed error.
type Error struct {
	Code    Code
	Message string
	Err     error
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	return e.Message
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	if !ok || e == nil || t == nil {
		return false
	}
	return e.Code == t.Code
}

// New creates a typed error with the given code and message.
func New(code Code, message string) *Error {
	return &Error{Code: code, Message: message}
}

// Wrap annotates an underlying error with a storage code.
func Wrap(code Code, message string, err error) *Error {
	return &Error{Code: code, Message: message, Err: err}
}

// Sentinel errors. Compare with errors.Is.
var (
	ErrNotFound       = New(CodeNotFound, "storage: not found")
	ErrAlreadyExists  = New(CodeAlreadyExists, "storage: already exists")
	ErrInvalidKey     = New(CodeInvalidKey, "storage: invalid key")
	ErrInvalidConfig  = New(CodeInvalidConfig, "storage: invalid configuration")
	ErrUnsupported    = New(CodeUnsupported, "storage: unsupported operation")
	ErrPathTraversal  = New(CodePathTraversal, "storage: path traversal attempt")
	ErrFileTooLarge   = New(CodeFileTooLarge, "storage: file too large")
	ErrUnauthorized   = New(CodeUnauthorized, "storage: unauthorized")
	ErrForbidden      = New(CodeForbidden, "storage: forbidden")
	ErrInternal       = New(CodeInternal, "storage: internal error")
	ErrClosed         = New(CodeClosed, "storage: closed")
	ErrUnavailable    = New(CodeUnavailable, "storage: unavailable")
)

// IsCode reports whether err carries the given storage code.
func IsCode(err error, code Code) bool {
	var se *Error
	if errors.As(err, &se) {
		return se.Code == code
	}
	return false
}

// CodeOf returns the storage error code, or CodeInternal if unknown.
func CodeOf(err error) Code {
	var se *Error
	if errors.As(err, &se) {
		return se.Code
	}
	return CodeInternal
}

// AsError extracts a storage Error, wrapping unknown errors as internal.
func AsError(err error) *Error {
	if err == nil {
		return nil
	}
	var se *Error
	if errors.As(err, &se) {
		return se
	}
	return Wrap(CodeInternal, "storage: internal error", err)
}

// Fmt is a convenience for wrapping with formatting.
func Fmt(code Code, format string, args ...any) *Error {
	return New(code, fmt.Sprintf(format, args...))
}
