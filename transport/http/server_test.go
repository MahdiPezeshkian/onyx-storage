package http_test

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MahdiPezeshkian/onyx-storage/adapters/local"
	"github.com/MahdiPezeshkian/onyx-storage/internal/auth"
	"github.com/MahdiPezeshkian/onyx-storage/storage"
	httptransport "github.com/MahdiPezeshkian/onyx-storage/transport/http"
)

type readyOK struct{}

func (readyOK) HealthCheck(context.Context) error { return nil }
func (readyOK) ReadyCheck(context.Context) error  { return nil }

func TestUploadDownloadRoundTrip(t *testing.T) {
	fs, err := local.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptransport.NewServer(fs, readyOK{}, storage.ServerConfig{
		Host:           "127.0.0.1",
		Port:           0,
		MaxRequestSize: 10 << 20,
	}, auth.New(auth.Config{Enabled: false}))

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("key", "http/demo.txt")
	part, err := mw.CreateFormFile("file", "demo.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("payload"))
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/v1/files", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("upload status=%d body=%s", rr.Code, rr.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/files/http/demo.txt", nil)
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("download status=%d", rr.Code)
	}
	got, _ := io.ReadAll(rr.Body)
	if string(got) != "payload" {
		t.Fatalf("got %q", got)
	}
}
