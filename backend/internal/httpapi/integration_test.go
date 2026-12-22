//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"kioskgo/backend/internal/kiosk"
	"kioskgo/backend/migrations"
)


func newTestDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Fatal("TEST_DATABASE_URL krävs; använd make test-integration mot lokal PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal("ogiltig TEST_DATABASE_URL")
	}

	t.Cleanup(admin.Close)

	databaseName := fmt.Sprintf("kioskgo_test_%d", time.Now().UnixNano())
	identifier := pgx.Identifier{databaseName}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+identifier); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		if _, err := admin.Exec(cleanupCtx, "DROP DATABASE "+identifier+" WITH (FORCE)"); err != nil {
			t.Errorf("kunde inte ta bort tillfällig testdatabas: %v", err)
		}
	})
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal("ogiltig TEST_DATABASE_URL")
	}
	config.ConnConfig.Database = databaseName
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestPostgresFlow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := newTestDatabase(t)
	config := pool.Config()
	server := httptest.NewServer(New(pool, slog.New(slog.NewTextHandler(io.Discard, nil)), localAuth(t)))
	t.Cleanup(server.Close)
	client := server.Client()

	request := func(method, path, body string, want int, output any) {
		t.Helper()
		req, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if method == http.MethodPost || method == http.MethodPatch {
			req.Header.Set("Content-Type", "application/json; charset=utf-8")
		}
		response, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != want {
			data, _ := io.ReadAll(response.Body)
			t.Fatalf("%s %s: status %d, want %d: %s", method, path, response.StatusCode, want, data)
		}
		if want == http.StatusNoContent {
			data, err := io.ReadAll(response.Body)
			if err != nil || len(data) != 0 {
				t.Fatalf("204 must have an empty body: %q, error=%v", data, err)
			}
		}
		if output != nil {
			if err := json.NewDecoder(response.Body).Decode(output); err != nil {
				t.Fatal(err)
			}
		}
	}
	requestError := func(method, path, body string, status int, code string) {
		t.Helper()
		var result struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		request(method, path, body, status, &result)
		if result.Error.Code != code {
			t.Fatalf("%s %s: code=%q, want %q", method, path, result.Error.Code, code)
		}
	}
	request("GET", "/healthz", "", 200, nil)
	request("GET", "/readyz", "", 503, nil)
	if n, err := migrations.Apply(ctx, pool); err != nil || n != 2 {
		t.Fatalf("first migration: applied=%d, error=%v", n, err)
	}
	if n, err := migrations.Apply(ctx, pool); err != nil || n != 0 {
		t.Fatalf("repeated migration: applied=%d, error=%v", n, err)
	}
	request("GET", "/readyz", "", 200, nil)

	var list struct {
		Items  []kiosk.Kiosk `json:"items"`
		Limit  int           `json:"limit"`
		Offset int           `json:"offset"`
	}
	request("GET", "/api/kiosks", "", 200, &list)
	if list.Items == nil || len(list.Items) != 0 || list.Limit != 50 {
		t.Fatalf("unexpected empty list: %+v", list)
	}
	var first, second kiosk.Kiosk
	request("POST", "/api/kiosks", `{"name":"  Kiosk Å  ","location":" Göteborg's entré "}`, 201, &first)
	if first.ID == 0 || first.Name != "Kiosk Å" || first.Location != "Göteborg's entré" || first.Status != "inactive" || first.CreatedAt.IsZero() || first.UpdatedAt.IsZero() {
		t.Fatalf("unexpected created kiosk: %+v", first)
	}
	request("POST", "/api/kiosks", `{"name":"Kiosk B","location":"Stockholm","status":"active"}`, 201, &second)
	firstPath := fmt.Sprintf("/api/kiosks/%d", first.ID)
	secondPath := fmt.Sprintf("/api/kiosks/%d", second.ID)
	var detail kiosk.Kiosk
	request("GET", firstPath, "", 200, &detail)
	if detail.ID != first.ID || detail.Name != first.Name {
		t.Fatalf("unexpected detail: %+v", detail)
	}
	request("PATCH", firstPath, `{"status":"faulty"}`, 200, &detail)
	if detail.Status != "faulty" || detail.Name != first.Name || detail.Location != first.Location || !detail.CreatedAt.Equal(first.CreatedAt) || !detail.UpdatedAt.After(first.UpdatedAt) {
		t.Fatalf("partial status update lost data: %+v", detail)
	}
	request("PATCH", firstPath, `{"name":"  Omdöpt kiosk  ","location":"  Malmö  "}`, 200, &detail)
	if detail.Name != "Omdöpt kiosk" || detail.Location != "Malmö" || detail.Status != "faulty" {
		t.Fatalf("partial text update lost data or did not trim: %+v", detail)
	}
	first = detail

	requestError("PATCH", firstPath, `{"name":" ","status":"active"}`, 400, "validation_error")
	request("GET", firstPath, "", 200, &detail)
	if detail != first {
		t.Fatalf("rejected update changed data: before=%+v after=%+v", first, detail)
	}
	missingPath := "/api/kiosks/9223372036854775807"
	requestError("GET", missingPath, "", 404, "kiosk_not_found")
	requestError("PATCH", missingPath, `{"status":"active"}`, 404, "kiosk_not_found")
	requestError("DELETE", missingPath, "", 404, "kiosk_not_found")
	request("GET", "/api/kiosks?limit=1&offset=0", "", 200, &list)
	if len(list.Items) != 1 || list.Items[0].ID != second.ID || list.Limit != 1 || list.Offset != 0 {
		t.Fatalf("unexpected first page: %+v", list)
	}
	request("GET", "/api/kiosks?limit=1&offset=1", "", 200, &list)
	if len(list.Items) != 1 || list.Items[0].ID != first.ID || list.Offset != 1 {
		t.Fatalf("unexpected second page: %+v", list)
	}
	request("POST", "/api/kiosks", `{"name":" ","location":"Stockholm"}`, 400, nil)
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM kiosks").Scan(&count); err != nil || count != 2 {
		t.Fatalf("invalid request changed data: count=%d error=%v", count, err)
	}

	_, err := pool.Exec(ctx, "INSERT INTO kiosks (name, location, status) VALUES ('Test', 'Test', 'invalid')")
	if pgErr, ok := err.(*pgconn.PgError); !ok || pgErr.Code != "23514" {
		t.Fatalf("expected check constraint violation, got %v", err)
	}

	request("DELETE", secondPath, "", 204, nil)
	request("GET", secondPath, "", 200, &detail)
	if detail.ArchivedAt == nil || detail.Name != second.Name || detail.Status != second.Status {
		t.Fatalf("archive did not preserve kiosk: %+v", detail)
	}
	archivedAt, updatedAt := *detail.ArchivedAt, detail.UpdatedAt
	request("DELETE", secondPath, "", 204, nil)
	request("GET", secondPath, "", 200, &detail)
	if detail.ArchivedAt == nil || !detail.ArchivedAt.Equal(archivedAt) || !detail.UpdatedAt.Equal(updatedAt) {
		t.Fatalf("repeated DELETE changed timestamps: %+v", detail)
	}
	requestError("PATCH", secondPath, `{"status":"inactive"}`, 409, "kiosk_archived")
	request("GET", secondPath, "", 200, &detail)
	if detail.Status != second.Status {
		t.Fatalf("archived kiosk was changed: %+v", detail)
	}
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM kiosks").Scan(&count); err != nil || count != 2 {
		t.Fatalf("archive physically removed a row: count=%d error=%v", count, err)
	}
	request("GET", "/api/kiosks", "", 200, &list)
	if len(list.Items) != 1 || list.Items[0].ID != first.ID {
		t.Fatalf("archived kiosk was included: %+v", list)
	}

	server.Close()
	pool.Close()
	pool, err = pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	server = httptest.NewServer(New(pool, slog.New(slog.NewTextHandler(io.Discard, nil)), localAuth(t)))
	t.Cleanup(server.Close)
	client = server.Client()
	request("GET", "/api/kiosks", "", 200, &list)
	if len(list.Items) != 1 || list.Items[0] != first {
		t.Fatalf("kiosk missing after API restart: %+v", list)
	}
	pool.Close()
	request("GET", "/healthz", "", 200, nil)
	request("GET", "/readyz", "", 503, nil)
	request("GET", "/api/kiosks", "", 503, nil)
	request("GET", firstPath, "", 503, nil)
	request("PATCH", firstPath, `{"status":"active"}`, 503, nil)
	request("DELETE", firstPath, "", 503, nil)
}
