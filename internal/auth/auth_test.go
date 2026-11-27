package auth_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MahdiPezeshkian/onyx-storage/internal/auth"
)

func TestBearerAuth(t *testing.T) {
	a := auth.New(auth.Config{
		Enabled:      true,
		BearerTokens: []string{"secret"},
	})
	if err := a.Authorize("Bearer secret", ""); err != nil {
		t.Fatal(err)
	}
	if err := a.Authorize("Bearer wrong", ""); err == nil {
		t.Fatal("expected unauthorized")
	}
}

func TestMiddleware(t *testing.T) {
	a := auth.New(auth.Config{Enabled: true, APIKeys: []string{"k"}})
	h := a.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/v1/files/x", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", rr.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/v1/files/x", nil)
	req.Header.Set("X-API-Key", "k")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d", rr.Code)
	}
}
