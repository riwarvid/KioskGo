package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"kioskgo/backend/internal/auth"
)

func TestProtectedRoutes(t *testing.T) {
	authentication, err := auth.New(context.Background(), auth.Config{
		Mode: "cognito", Issuer: "https://cognito-idp.eu-north-1.amazonaws.com/eu-north-1_Test",
		ClientID: "testclient", Domain: "https://kioskgo.auth.eu-north-1.amazoncognito.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	handler := New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), authentication)

	for _, path := range []string{"/api/kiosks", "/api/kiosks/1", "/api/kiosks/1/events", "/api/unknown"} {
		for _, method := range []string{"GET", "HEAD", "POST", "PATCH", "DELETE"} {
			for _, header := range []string{"", "Basic abc", "Bearer", "Bearer broken", "Bearer a b"} {
				req := httptest.NewRequest(method, path, strings.NewReader(`{}`))
				req.Header.Set("Authorization", header)
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, req)
				if response.Code != 401 || response.Header().Get("WWW-Authenticate") != "Bearer" {
					t.Fatalf("%s %s: got %d", method, path, response.Code)
				}
			}
		}
	}
	for _, path := range []string{"/healthz", "/api/auth/config"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", path, nil))
		if response.Code != 200 {
			t.Fatalf("public %s: got %d", path, response.Code)
		}
	}
}

func TestCORSDoesNotBypassAuthentication(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://main.example.amplifyapp.com")
	authentication, err := auth.New(context.Background(), auth.Config{Mode: "cognito", Issuer: "https://cognito-idp.eu-north-1.amazonaws.com/eu-north-1_Test", ClientID: "testclient", Domain: "https://kioskgo.auth.eu-north-1.amazoncognito.com"})
	if err != nil {
		t.Fatal(err)
	}
	handler := New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), authentication)
	req := httptest.NewRequest("GET", "/api/kiosks", nil)
	req.Header.Set("Origin", "https://main.example.amplifyapp.com")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	if response.Code != 401 || response.Header().Get("Access-Control-Allow-Origin") != "https://main.example.amplifyapp.com" {
		t.Fatalf("got %d, CORS %q", response.Code, response.Header().Get("Access-Control-Allow-Origin"))
	}
}
