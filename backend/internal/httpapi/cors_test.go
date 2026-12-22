package httpapi

import (
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"
)

func TestCORS(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://main.example.amplifyapp.com")
	h := New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), localAuth(t))
	tests := []struct {
		origin, method, requestedMethod, requestedHeaders string
		status                                            int
		allowed                                           bool
	}{
		{"https://main.example.amplifyapp.com", "OPTIONS", "PATCH", "authorization,content-type", 204, true},
		{"https://main.example.amplifyapp.com", "OPTIONS", "DELETE", "x-other", 403, true},
		{"https://main.example.amplifyapp.com", "GET", "", "", 200, true},
		{"https://evil.example", "GET", "", "", 200, false},
		{"", "GET", "", "", 200, false},
	}
	for _, tt := range tests {
		r := httptest.NewRequest(tt.method, "/api/auth/config", nil)
		if tt.origin != "" {
			r.Header.Set("Origin", tt.origin)
		}
		if tt.requestedMethod != "" {
			r.Header.Set("Access-Control-Request-Method", tt.requestedMethod)
		}
		if tt.requestedHeaders != "" {
			r.Header.Set("Access-Control-Request-Headers", tt.requestedHeaders)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tt.status {
			t.Errorf("%s: status=%d want %d", tt.origin, w.Code, tt.status)
		}
		if got := w.Header().Get("Access-Control-Allow-Origin"); (got != "") != tt.allowed || got != "" && got != tt.origin {
			t.Errorf("origin=%q allowed=%q", tt.origin, got)
		}
	}
}

func TestCORSPreflightCRUD(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://main.example.amplifyapp.com")
	h := New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), localAuth(t))
	for _, method := range []string{"GET", "HEAD", "POST", "PATCH", "DELETE"} {
		r := httptest.NewRequest("OPTIONS", "/api/kiosks/1", nil)
		r.Header.Set("Origin", "https://main.example.amplifyapp.com")
		r.Header.Set("Access-Control-Request-Method", method)
		r.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 204 || w.Header().Get("Access-Control-Allow-Origin") != "https://main.example.amplifyapp.com" || w.Header().Get("Access-Control-Allow-Headers") != "Authorization, Content-Type" {
			t.Fatalf("%s: status=%d headers=%v", method, w.Code, w.Header())
		}
	}
}
