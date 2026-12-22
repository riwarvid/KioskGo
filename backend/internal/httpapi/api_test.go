package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kioskgo/backend/internal/auth"
)


func localAuth(t *testing.T) *auth.Auth {
	t.Helper()
	a, err := auth.New(context.Background(), auth.Config{Mode: "local", ListenAddr: "127.0.0.1:8080"})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestInvalidRequests(t *testing.T) {
	handler := New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), localAuth(t))
	tests := []struct {
		name, method, path, contentType, body string
		status                                int
		code                                  string
	}{
		{"empty name", "POST", "/api/kiosks", "application/json", `{"name":"  ","location":"Stockholm"}`, 400, "validation_error"},
		{"missing location", "POST", "/api/kiosks", "application/json", `{"name":"Kiosk 1"}`, 400, "validation_error"},
		{"invalid status", "POST", "/api/kiosks", "application/json", `{"name":"Kiosk 1","location":"Stockholm","status":"broken"}`, 400, "validation_error"},
		{"long name", "POST", "/api/kiosks", "application/json", `{"name":"` + strings.Repeat("å", 121) + `","location":"Stockholm"}`, 400, "validation_error"},
		{"null character", "POST", "/api/kiosks", "application/json", `{"name":"Kiosk\u0000","location":"Stockholm"}`, 400, "validation_error"},
		{"invalid JSON", "POST", "/api/kiosks", "application/json", `{`, 400, "invalid_json"},
		{"empty body", "POST", "/api/kiosks", "application/json", ``, 400, "invalid_json"},
		{"array", "POST", "/api/kiosks", "application/json", `[]`, 400, "invalid_json"},
		{"unknown field", "POST", "/api/kiosks", "application/json", `{"name":"Kiosk","location":"Stockholm","extra":true}`, 400, "invalid_json"},
		{"multiple objects", "POST", "/api/kiosks", "application/json", `{"name":"Kiosk","location":"Stockholm"} {}`, 400, "invalid_json"},
		{"trailing garbage", "POST", "/api/kiosks", "application/json", `{"name":"Kiosk","location":"Stockholm"} x`, 400, "invalid_json"},
		{"large body", "POST", "/api/kiosks", "application/json", `{"name":"` + strings.Repeat("a", 17000) + `"}`, 413, "body_too_large"},
		{"wrong media type", "POST", "/api/kiosks", "text/plain", `{}`, 415, "unsupported_media_type"},
		{"negative offset", "GET", "/api/kiosks?offset=-1", "", "", 400, "validation_error"},
		{"invalid limit", "GET", "/api/kiosks?limit=abc", "", "", 400, "validation_error"},
		{"zero limit", "GET", "/api/kiosks?limit=0", "", "", 400, "validation_error"},
		{"large limit", "GET", "/api/kiosks?limit=101", "", "", 400, "validation_error"},
		{"duplicate limit", "GET", "/api/kiosks?limit=1&limit=2", "", "", 400, "validation_error"},
		{"empty limit", "GET", "/api/kiosks?limit=", "", "", 400, "validation_error"},
		{"invalid status filter", "GET", "/api/kiosks?status=broken", "", "", 400, "validation_error"},
		{"uppercase status filter", "GET", "/api/kiosks?status=FAULTY", "", "", 400, "validation_error"},
		{"duplicate status filter", "GET", "/api/kiosks?status=active&status=faulty", "", "", 400, "validation_error"},
		{"duplicate search", "GET", "/api/kiosks?q=a&q=b", "", "", 400, "validation_error"},
		{"long search", "GET", "/api/kiosks?q=" + strings.Repeat("a", 256), "", "", 400, "validation_error"},
		{"search null character", "GET", "/api/kiosks?q=%00", "", "", 400, "validation_error"},
		{"search invalid UTF-8", "GET", "/api/kiosks?q=%FF", "", "", 400, "validation_error"},
		{"search invalid escape", "GET", "/api/kiosks?q=%ZZ", "", "", 400, "validation_error"},
		{"unsupported method", "DELETE", "/api/kiosks", "", "", 405, "method_not_allowed"},
		{"missing route", "GET", "/missing", "", "", 404, "not_found"},
		{"invalid kiosk ID", "GET", "/api/kiosks/abc", "", "", 400, "validation_error"},
		{"zero kiosk ID", "GET", "/api/kiosks/0", "", "", 400, "validation_error"},
		{"negative update ID", "PATCH", "/api/kiosks/-1", "application/json", `{}`, 400, "validation_error"},
		{"overflow archive ID", "DELETE", "/api/kiosks/9223372036854775808", "", "", 400, "validation_error"},
		{"empty patch", "PATCH", "/api/kiosks/1", "application/json", `{}`, 400, "validation_error"},
		{"null patch", "PATCH", "/api/kiosks/1", "application/json", `null`, 400, "validation_error"},
		{"null patch field", "PATCH", "/api/kiosks/1", "application/json", `{"name":null,"status":"active"}`, 400, "validation_error"},
		{"empty patch name", "PATCH", "/api/kiosks/1", "application/json", `{"name":"  "}`, 400, "validation_error"},
		{"long patch location", "PATCH", "/api/kiosks/1", "application/json", `{"location":"` + strings.Repeat("ö", 256) + `"}`, 400, "validation_error"},
		{"empty patch status", "PATCH", "/api/kiosks/1", "application/json", `{"status":""}`, 400, "validation_error"},
		{"invalid patch status", "PATCH", "/api/kiosks/1", "application/json", `{"status":"broken"}`, 400, "validation_error"},
		{"patch field type", "PATCH", "/api/kiosks/1", "application/json", `{"name":42}`, 400, "validation_error"},
		{"unknown patch field", "PATCH", "/api/kiosks/1", "application/json", `{"id":5}`, 400, "invalid_json"},
		{"patch array", "PATCH", "/api/kiosks/1", "application/json", `[]`, 400, "invalid_json"},
		{"multiple patch objects", "PATCH", "/api/kiosks/1", "application/json", `{"status":"active"} {}`, 400, "invalid_json"},
		{"patch media type", "PATCH", "/api/kiosks/1", "text/plain", `{"status":"active"}`, 415, "unsupported_media_type"},
		{"large patch body", "PATCH", "/api/kiosks/1", "application/json", `{"name":"` + strings.Repeat("a", 17000) + `"}`, 413, "body_too_large"},
		{"event invalid ID", "GET", "/api/kiosks/abc/events", "", "", 400, "validation_error"},
		{"event invalid limit", "GET", "/api/kiosks/1/events?limit=101", "", "", 400, "validation_error"},
		{"event invalid offset", "GET", "/api/kiosks/1/events?offset=-1", "", "", 400, "validation_error"},
		{"event duplicate limit", "GET", "/api/kiosks/1/events?limit=1&limit=2", "", "", 400, "validation_error"},
		{"event missing type", "POST", "/api/kiosks/1/events", "application/json", `{"description":"Test","occurred_at":"2026-10-08T12:00:00Z"}`, 400, "validation_error"},
		{"event invalid type", "POST", "/api/kiosks/1/events", "application/json", `{"type":"unknown","description":"Test","occurred_at":"2026-10-08T12:00:00Z"}`, 400, "validation_error"},
		{"event empty description", "POST", "/api/kiosks/1/events", "application/json", `{"type":"fault","description":"  ","occurred_at":"2026-10-08T12:00:00Z"}`, 400, "validation_error"},
		{"event long description", "POST", "/api/kiosks/1/events", "application/json", `{"type":"service","description":"` + strings.Repeat("å", 4001) + `","occurred_at":"2026-10-08T12:00:00Z"}`, 400, "validation_error"},
		{"event null character", "POST", "/api/kiosks/1/events", "application/json", `{"type":"fault","description":"Fel\u0000","occurred_at":"2026-10-08T12:00:00Z"}`, 400, "validation_error"},
		{"event missing time", "POST", "/api/kiosks/1/events", "application/json", `{"type":"fault","description":"Test"}`, 400, "validation_error"},
		{"event null time", "POST", "/api/kiosks/1/events", "application/json", `{"type":"fault","description":"Test","occurred_at":null}`, 400, "validation_error"},
		{"event malformed time", "POST", "/api/kiosks/1/events", "application/json", `{"type":"fault","description":"Test","occurred_at":"2026-02-30T12:00:00Z"}`, 400, "invalid_json"},
		{"event time without zone", "POST", "/api/kiosks/1/events", "application/json", `{"type":"fault","description":"Test","occurred_at":"2026-10-08T12:00:00"}`, 400, "invalid_json"},
		{"event injected kiosk ID", "POST", "/api/kiosks/1/events", "application/json", `{"type":"fault","description":"Test","occurred_at":"2026-10-08T12:00:00Z","kiosk_id":2}`, 400, "invalid_json"},
		{"event wrong media type", "POST", "/api/kiosks/1/events", "text/plain", `{}`, 415, "unsupported_media_type"},
		{"event multiple objects", "POST", "/api/kiosks/1/events", "application/json", `{} {}`, 400, "invalid_json"},
		{"event unsupported method", "DELETE", "/api/kiosks/1/events", "", "", 405, "method_not_allowed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			if tt.contentType != "" {
				r.Header.Set("Content-Type", tt.contentType)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tt.status {
				t.Fatalf("status = %d, want %d: %s", w.Code, tt.status, w.Body.String())
			}
			var response struct {
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if response.Error.Code != tt.code {
				t.Fatalf("code = %q, want %q", response.Error.Code, tt.code)
			}
			if tt.status == http.StatusMethodNotAllowed && w.Header().Get("Allow") != "GET, POST, HEAD" {
				t.Fatalf("unexpected Allow header: %q", w.Header().Get("Allow"))
			}
		})
	}
}

func TestDetailMethodNotAllowed(t *testing.T) {
	handler := New(nil, slog.New(slog.NewTextHandler(io.Discard, nil)), localAuth(t))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("PUT", "/api/kiosks/1", nil))
	if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != "GET, PATCH, DELETE, HEAD" {
		t.Fatalf("unexpected method response: status=%d Allow=%q", w.Code, w.Header().Get("Allow"))
	}
}
