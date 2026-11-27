// Package client is the Go SDK for remote Onyx.Storage HTTP access.
//
// Upload and download are fully streamed; the client never buffers entire
// objects in memory.
package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"

	storerr "github.com/MahdiPezeshkian/onyx-storage/errors"
	"github.com/MahdiPezeshkian/onyx-storage/filestorage"
	"github.com/MahdiPezeshkian/onyx-storage/internal/keys"
)

// Config configures the remote HTTP client.
type Config struct {
	Address    string
	APIKey     string
	Timeout    time.Duration
	HTTPClient *http.Client
}

// Client talks to a remote Onyx.Storage HTTP service.
type Client struct {
	base   *url.URL
	apiKey string
	http   *http.Client
}

// FilesClient exposes file operations with the same shape as embedded mode.
type FilesClient struct {
	c *Client
}

// New constructs a remote client.
func New(cfg Config) (*Client, error) {
	if cfg.Address == "" {
		return nil, storerr.ErrInvalidConfig
	}
	base, err := url.Parse(cfg.Address)
	if err != nil {
		return nil, storerr.Wrap(storerr.CodeInvalidConfig, "client: address", err)
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		// Prefer context cancellation over Client.Timeout so large streaming
		// uploads/downloads are not killed by a short overall deadline.
		httpClient = &http.Client{}
		if cfg.Timeout > 0 {
			httpClient.Timeout = cfg.Timeout
		}
	}
	return &Client{base: base, apiKey: cfg.APIKey, http: httpClient}, nil
}

// Files returns the file API.
func (c *Client) Files() *FilesClient {
	return &FilesClient{c: c}
}

// Health checks liveness.
func (c *Client) Health(ctx context.Context) error {
	resp, err := c.do(ctx, http.MethodGet, "/health", nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return storerr.ErrUnavailable
	}
	return nil
}

// Ready checks readiness.
func (c *Client) Ready(ctx context.Context) error {
	resp, err := c.do(ctx, http.MethodGet, "/ready", nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return storerr.ErrUnavailable
	}
	return nil
}

// Upload streams an object to the remote service using multipart form data.
func (f *FilesClient) Upload(ctx context.Context, input filestorage.UploadInput) (*filestorage.FileInfo, error) {
	if input.Reader == nil {
		return nil, storerr.Fmt(storerr.CodeInvalidConfig, "client: upload reader is nil")
	}
	key, err := keys.Normalize(input.Key)
	if err != nil {
		return nil, err
	}

	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)

	errCh := make(chan error, 1)
	go func() {
		defer pw.Close()
		defer mw.Close()

		if err := mw.WriteField("key", key); err != nil {
			errCh <- err
			return
		}
		if input.ContentType != "" {
			_ = mw.WriteField("content_type", input.ContentType)
		}
		for k, v := range input.Metadata {
			_ = mw.WriteField(k, v)
		}
		part, err := mw.CreateFormFile("file", keys.BaseName(key))
		if err != nil {
			errCh <- err
			return
		}
		reader := input.Reader
		if input.Size >= 0 {
			reader = io.LimitReader(input.Reader, input.Size)
		}
		if _, err := io.Copy(part, reader); err != nil {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	resp, err := f.c.do(ctx, http.MethodPost, "/v1/files", pr, mw.FormDataContentType())
	if err != nil {
		_ = pr.CloseWithError(err)
		return nil, err
	}
	defer resp.Body.Close()

	if writeErr := <-errCh; writeErr != nil && resp.StatusCode == http.StatusCreated {
		// Upload writer failed after server accepted; still surface writer error.
		return nil, storerr.Wrap(storerr.CodeInternal, "client: upload stream", writeErr)
	}

	if resp.StatusCode != http.StatusCreated {
		return nil, parseAPIError(resp)
	}

	var info filestorage.FileInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return nil, storerr.Wrap(storerr.CodeInternal, "client: decode upload response", err)
	}
	return &info, nil
}

// Download streams an object from the remote service.
func (f *FilesClient) Download(ctx context.Context, key string) (*filestorage.FileObject, error) {
	key, err := keys.Normalize(key)
	if err != nil {
		return nil, err
	}
	resp, err := f.c.do(ctx, http.MethodGet, "/v1/files/"+escapeKey(key), nil, "")
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		return nil, parseAPIError(resp)
	}

	info := filestorage.FileInfo{
		Key:         key,
		Name:        keys.BaseName(key),
		Size:        resp.ContentLength,
		ContentType: resp.Header.Get("Content-Type"),
		ETag:        strings.Trim(resp.Header.Get("ETag"), `"`),
	}
	if lm := resp.Header.Get("Last-Modified"); lm != "" {
		if t, err := http.ParseTime(lm); err == nil {
			info.CreatedAt = t
			info.UpdatedAt = t
		}
	}
	return &filestorage.FileObject{Info: info, Reader: resp.Body}, nil
}

// Delete removes a remote object.
func (f *FilesClient) Delete(ctx context.Context, key string) error {
	key, err := keys.Normalize(key)
	if err != nil {
		return err
	}
	resp, err := f.c.do(ctx, http.MethodDelete, "/v1/files/"+escapeKey(key), nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return parseAPIError(resp)
	}
	return nil
}

// Exists reports whether a remote object exists.
func (f *FilesClient) Exists(ctx context.Context, key string) (bool, error) {
	key, err := keys.Normalize(key)
	if err != nil {
		return false, err
	}
	resp, err := f.c.do(ctx, http.MethodHead, "/v1/files/"+escapeKey(key), nil, "")
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	default:
		return false, parseAPIError(resp)
	}
}

// Stat returns remote object metadata.
func (f *FilesClient) Stat(ctx context.Context, key string) (*filestorage.FileInfo, error) {
	key, err := keys.Normalize(key)
	if err != nil {
		return nil, err
	}
	resp, err := f.c.do(ctx, http.MethodHead, "/v1/files/"+escapeKey(key), nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, parseAPIError(resp)
	}
	info := &filestorage.FileInfo{
		Key:         key,
		Name:        keys.BaseName(key),
		Size:        resp.ContentLength,
		ContentType: resp.Header.Get("Content-Type"),
		ETag:        strings.Trim(resp.Header.Get("ETag"), `"`),
	}
	if lm := resp.Header.Get("Last-Modified"); lm != "" {
		if t, err := http.ParseTime(lm); err == nil {
			info.CreatedAt = t
			info.UpdatedAt = t
		}
	}
	return info, nil
}

func (c *Client) do(ctx context.Context, method, p string, body io.Reader, contentType string) (*http.Response, error) {
	u := *c.base
	basePath := strings.TrimRight(c.base.Path, "/")
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u.Path = basePath + p
	u.RawQuery = ""

	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	return c.http.Do(req)
}

func escapeKey(key string) string {
	parts := strings.Split(key, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

func parseAPIError(resp *http.Response) error {
	var body struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&body)
	code := storerr.Code(body.Code)
	if code == "" {
		switch resp.StatusCode {
		case http.StatusNotFound:
			code = storerr.CodeNotFound
		case http.StatusUnauthorized:
			code = storerr.CodeUnauthorized
		case http.StatusForbidden:
			code = storerr.CodeForbidden
		case http.StatusBadRequest:
			code = storerr.CodeInvalidConfig
		default:
			code = storerr.CodeInternal
		}
	}
	msg := body.Error
	if msg == "" {
		msg = fmt.Sprintf("client: unexpected status %s", resp.Status)
	}
	return storerr.New(code, msg)
}
