// Package http exposes the file storage API over HTTP/1.1 and HTTP/2.
package http

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
	"github.com/MahdiPezeshkian/onyx-storage/filestorage"
	"github.com/MahdiPezeshkian/onyx-storage/internal/auth"
	"github.com/MahdiPezeshkian/onyx-storage/internal/keys"
	"github.com/MahdiPezeshkian/onyx-storage/internal/stream"
	"github.com/MahdiPezeshkian/onyx-storage/storage"
)

// ReadyChecker is implemented by storage.Storage.
type ReadyChecker interface {
	HealthCheck(ctx context.Context) error
	ReadyCheck(ctx context.Context) error
}

// Server is the HTTP transport.
type Server struct {
	httpServer *http.Server
	listener   net.Listener
	fs         filestorage.FileStorage
	ready      ReadyChecker
	auth       *auth.Authenticator
	cfg        storage.ServerConfig
}

// NewServer constructs an HTTP server that delegates to the storage core.
func NewServer(fs filestorage.FileStorage, ready ReadyChecker, cfg storage.ServerConfig, authenticator *auth.Authenticator) *Server {
	s := &Server{
		fs:    fs,
		ready: ready,
		auth:  authenticator,
		cfg:   cfg,
	}

	r := chi.NewRouter()
	r.Use(chimw.RequestID)
	r.Use(chimw.RealIP)
	r.Use(chimw.Recoverer)

	r.Get("/health", s.handleHealth)
	r.Get("/ready", s.handleReady)

	r.Route("/v1", func(r chi.Router) {
		if authenticator != nil {
			r.Use(authenticator.Middleware)
		}
		r.Post("/files", s.handleUpload)
		r.Get("/files/*", s.handleDownload)
		r.Head("/files/*", s.handleStat)
		r.Delete("/files/*", s.handleDelete)
	})

	maxBytes := cfg.MaxRequestSize
	if maxBytes <= 0 {
		maxBytes = 100 << 20
	}

	s.httpServer = &http.Server{
		Addr:         net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		Handler:      http.MaxBytesHandler(r, maxBytes),
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		IdleTimeout:  cfg.IdleTimeout,
	}
	return s
}

// Listen binds the TCP listener without serving yet.
func (s *Server) Listen() error {
	ln, err := net.Listen("tcp", s.httpServer.Addr)
	if err != nil {
		return err
	}
	s.listener = ln
	return nil
}

// Serve serves on the bound listener. Call Listen first.
func (s *Server) Serve() error {
	if s.listener == nil {
		if err := s.Listen(); err != nil {
			return err
		}
	}
	return s.httpServer.Serve(s.listener)
}

// ListenAndServe binds and serves.
func (s *Server) ListenAndServe() error {
	if err := s.Listen(); err != nil {
		return err
	}
	return s.Serve()
}

// Shutdown gracefully stops the server.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.httpServer.Shutdown(ctx)
}

// Addr returns the bound address when listening.
func (s *Server) Addr() string {
	if s.listener != nil {
		return s.listener.Addr().String()
	}
	return s.httpServer.Addr
}

// Handler returns the HTTP handler for tests and custom embedding.
func (s *Server) Handler() http.Handler {
	return s.httpServer.Handler
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleReady(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if s.ready != nil {
		if err := s.ready.ReadyCheck(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{
				"status": "not ready",
				"code":   string(storerr.CodeOf(err)),
			})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ct := r.Header.Get("Content-Type")

	var (
		key         string
		contentType string
		metadata    map[string]string
		reader      io.Reader
		size        int64 = -1
		closer      io.Closer
	)

	switch {
	case strings.HasPrefix(ct, "multipart/form-data"):
		mr, err := r.MultipartReader()
		if err != nil {
			writeErr(w, http.StatusBadRequest, storerr.Wrap(storerr.CodeInvalidConfig, "invalid multipart", err))
			return
		}
		metadata = map[string]string{}
		for {
			part, err := mr.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				writeErr(w, http.StatusBadRequest, storerr.Wrap(storerr.CodeInvalidConfig, "read multipart", err))
				return
			}
			name := part.FormName()
			switch name {
			case "file":
				reader = part
				closer = part
				if key == "" && part.FileName() != "" {
					key = part.FileName()
				}
				if contentType == "" {
					contentType = part.Header.Get("Content-Type")
				}
				goto upload
			case "key":
				b, _ := io.ReadAll(io.LimitReader(part, 2048))
				key = string(b)
				_ = part.Close()
			case "content_type":
				b, _ := io.ReadAll(io.LimitReader(part, 256))
				contentType = string(b)
				_ = part.Close()
			default:
				b, _ := io.ReadAll(io.LimitReader(part, 4096))
				metadata[name] = string(b)
				_ = part.Close()
			}
		}
		writeErr(w, http.StatusBadRequest, storerr.Fmt(storerr.CodeInvalidConfig, "missing file part"))
		return
	default:
		key = r.URL.Query().Get("key")
		if key == "" {
			key = r.Header.Get("X-Object-Key")
		}
		contentType = ct
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		reader = r.Body
		if r.ContentLength > 0 {
			size = r.ContentLength
		}
	}

upload:
	if closer != nil {
		defer closer.Close()
	}
	if key == "" {
		writeErr(w, http.StatusBadRequest, storerr.ErrInvalidKey)
		return
	}
	key = strings.TrimPrefix(key, "/")
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	info, err := s.fs.Upload(ctx, filestorage.UploadInput{
		Key:         key,
		Reader:      reader,
		Size:        size,
		ContentType: contentType,
		Metadata:    metadata,
	})
	if err != nil {
		writeErr(w, statusFromErr(err), err)
		return
	}
	writeJSON(w, http.StatusCreated, info)
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	key, err := objectKey(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	obj, err := s.fs.Download(r.Context(), key)
	if err != nil {
		writeErr(w, statusFromErr(err), err)
		return
	}
	defer obj.Reader.Close()

	setObjectHeaders(w, obj.Info)
	if obj.Info.Size >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(obj.Info.Size, 10))
	}

	rangeHeader := r.Header.Get("Range")
	if rangeHeader != "" && obj.Info.Size > 0 {
		if serveRange(w, r, obj.Reader, obj.Info) {
			return
		}
	}

	w.WriteHeader(http.StatusOK)
	_, _ = stream.Copy(r.Context(), w, obj.Reader)
}

func (s *Server) handleStat(w http.ResponseWriter, r *http.Request) {
	key, err := objectKey(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	info, err := s.fs.Stat(r.Context(), key)
	if err != nil {
		writeErr(w, statusFromErr(err), err)
		return
	}
	setObjectHeaders(w, *info)
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size, 10))
	w.WriteHeader(http.StatusOK)
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	key, err := objectKey(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.fs.Delete(r.Context(), key); err != nil {
		writeErr(w, statusFromErr(err), err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func objectKey(r *http.Request) (string, error) {
	raw := chi.URLParam(r, "*")
	raw = strings.TrimPrefix(raw, "/")
	if raw == "" {
		return "", storerr.ErrInvalidKey
	}
	return keys.Normalize(raw)
}

func setObjectHeaders(w http.ResponseWriter, info filestorage.FileInfo) {
	if info.ContentType != "" {
		w.Header().Set("Content-Type", info.ContentType)
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	if info.ETag != "" {
		w.Header().Set("ETag", `"`+info.ETag+`"`)
	}
	if !info.UpdatedAt.IsZero() {
		w.Header().Set("Last-Modified", info.UpdatedAt.UTC().Format(http.TimeFormat))
	} else if !info.CreatedAt.IsZero() {
		w.Header().Set("Last-Modified", info.CreatedAt.UTC().Format(http.TimeFormat))
	}
	if info.Name != "" {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, info.Name))
	}
	w.Header().Set("Accept-Ranges", "bytes")
}

func serveRange(w http.ResponseWriter, r *http.Request, reader io.ReadCloser, info filestorage.FileInfo) bool {
	const prefix = "bytes="
	h := r.Header.Get("Range")
	if !strings.HasPrefix(h, prefix) {
		return false
	}
	spec := strings.TrimPrefix(h, prefix)
	if strings.Contains(spec, ",") {
		return false
	}
	parts := strings.SplitN(spec, "-", 2)
	if len(parts) != 2 || parts[0] == "" {
		return false
	}
	start, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || start < 0 || start >= info.Size {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", info.Size))
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		return true
	}
	var end int64
	if parts[1] == "" {
		end = info.Size - 1
	} else {
		end, err = strconv.ParseInt(parts[1], 10, 64)
		if err != nil || end < start {
			return false
		}
		if end >= info.Size {
			end = info.Size - 1
		}
	}

	if seeker, ok := reader.(io.Seeker); ok {
		if _, err := seeker.Seek(start, io.SeekStart); err != nil {
			return false
		}
	} else if _, err := io.CopyN(io.Discard, reader, start); err != nil {
		return false
	}

	length := end - start + 1
	w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, info.Size))
	w.Header().Set("Content-Length", strconv.FormatInt(length, 10))
	w.WriteHeader(http.StatusPartialContent)
	_, _ = stream.Copy(r.Context(), w, io.LimitReader(reader, length))
	return true
}

func statusFromErr(err error) int {
	switch storerr.CodeOf(err) {
	case storerr.CodeNotFound:
		return http.StatusNotFound
	case storerr.CodeInvalidKey, storerr.CodeInvalidConfig, storerr.CodePathTraversal, storerr.CodeFileTooLarge:
		return http.StatusBadRequest
	case storerr.CodeUnauthorized:
		return http.StatusUnauthorized
	case storerr.CodeForbidden:
		return http.StatusForbidden
	case storerr.CodeUnsupported:
		return http.StatusNotImplemented
	default:
		return http.StatusInternalServerError
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	se := storerr.AsError(err)
	writeJSON(w, status, map[string]string{
		"error": se.Message,
		"code":  string(se.Code),
	})
}
