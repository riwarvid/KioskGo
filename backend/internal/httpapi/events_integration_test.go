//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"kioskgo/backend/internal/kiosk"
	"kioskgo/backend/migrations"
)

func TestEventHistory(t *testing.T) {
	pool := newTestDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := migrations.Apply(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := kiosk.NewStore(pool)
	first, err := store.Create(ctx, kiosk.CreateInput{Name: "Historikkiosk", Location: "Stockholm", Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Create(ctx, kiosk.CreateInput{Name: "Annan kiosk", Location: "Göteborg", Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	handler := New(pool, slog.New(slog.NewTextHandler(io.Discard, nil)), localAuth(t))
	path := fmt.Sprintf("/api/kiosks/%d/events", first.ID)
	otherPath := fmt.Sprintf("/api/kiosks/%d/events", second.ID)

	request := func(method, path, body string, want int, output any) {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if method == http.MethodPost {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: status=%d, want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		if output != nil {
			if err := json.Unmarshal(w.Body.Bytes(), output); err != nil {
				t.Fatal(err)
			}
		}
	}
	var page struct {
		Items  []kiosk.Event `json:"items"`
		Limit  int           `json:"limit"`
		Offset int           `json:"offset"`
	}
	request("GET", path, "", 200, &page)
	if page.Items == nil || len(page.Items) != 0 || page.Limit != 50 || page.Offset != 0 {
		t.Fatalf("unexpected empty history: %+v", page)
	}


	fixtures := []struct{ kind, timestamp string }{
		{"fault", "2026-10-08T12:00:00Z"},
		{"service", "2026-10-07T15:00:00+02:00"},
		{"configuration_change", "2026-10-08T12:00:00Z"},
		{"component_replacement", "2026-10-09T09:00:00Z"},
	}
	created := make([]kiosk.Event, 0, len(fixtures))
	for _, fixture := range fixtures {
		body, err := json.Marshal(map[string]string{
			"type": fixture.kind, "description": "  Åtgärd vid entréns kiosk  ", "occurred_at": fixture.timestamp,
		})
		if err != nil {
			t.Fatal(err)
		}
		var event kiosk.Event
		request("POST", path, string(body), 201, &event)
		occurredAt, err := time.Parse(time.RFC3339, fixture.timestamp)
		if err != nil {
			t.Fatal(err)
		}
		if event.ID == 0 || event.KioskID != first.ID || event.Type != fixture.kind || event.Description != "Åtgärd vid entréns kiosk" || !event.OccurredAt.Equal(occurredAt) || event.CreatedAt.IsZero() || event.OccurredAt.Location() != time.UTC {
			t.Fatalf("unexpected event: %+v", event)
		}
		created = append(created, event)
	}
	want := []kiosk.Event{created[1], created[0], created[2], created[3]}
	request("GET", path, "", 200, &page)
	if !reflect.DeepEqual(page.Items, want) {
		t.Fatalf("history not chronological: got=%+v want=%+v", page.Items, want)
	}
	request("GET", path+"?limit=2&offset=1", "", 200, &page)
	if !reflect.DeepEqual(page.Items, want[1:3]) || page.Limit != 2 || page.Offset != 1 {
		t.Fatalf("unexpected history page: %+v", page)
	}
	request("GET", path+"?offset=100", "", 200, &page)
	if page.Items == nil || len(page.Items) != 0 {
		t.Fatalf("offset past end should return []: %+v", page)
	}
	request("GET", otherPath, "", 200, &page)
	if len(page.Items) != 0 {
		t.Fatalf("history leaked between kiosks: %+v", page)
	}
	validBody := `{"type":"service","description":"Kontrollerad","occurred_at":"2026-10-08T12:00:00Z"}`
	missingPath := "/api/kiosks/9223372036854775807/events"
	request("GET", missingPath, "", 404, nil)
	request("POST", missingPath, validBody, 404, nil)
	request("POST", path, `{"type":"fault","description":" ","occurred_at":"2026-10-08T12:00:00Z"}`, 400, nil)

	_, err = pool.Exec(ctx, `INSERT INTO kiosk_events (kiosk_id, type, description, occurred_at)
		VALUES ($1, 'invalid', 'Test', now())`, first.ID)
	if pgErr, ok := err.(*pgconn.PgError); !ok || pgErr.Code != "23514" {
		t.Fatalf("expected type constraint, got %v", err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO kiosk_events (kiosk_id, type, description, occurred_at)
		VALUES (9223372036854775807, 'fault', 'Test', now())`)
	if pgErr, ok := err.(*pgconn.PgError); !ok || pgErr.Code != "23503" {
		t.Fatalf("expected foreign key constraint, got %v", err)
	}
	_, err = pool.Exec(ctx, "DELETE FROM kiosks WHERE id = $1", first.ID)
	if pgErr, ok := err.(*pgconn.PgError); !ok || pgErr.Code != "23503" {
		t.Fatalf("physical kiosk deletion should preserve history, got %v", err)
	}

	unchanged, err := store.Get(ctx, first.ID)
	if err != nil || unchanged.Status != "active" {
		t.Fatalf("event changed kiosk status: %+v error=%v", unchanged, err)
	}
	if err := store.Archive(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	var apiError struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	request("POST", path, validBody, 409, &apiError)
	if apiError.Error.Code != "kiosk_archived" {
		t.Fatalf("unexpected archive error: %+v", apiError)
	}
	request("GET", path, "", 200, &page)
	if !reflect.DeepEqual(page.Items, want) {
		t.Fatalf("archive or rejected requests changed history: %+v", page.Items)
	}
	pool.Close()
	request("GET", path, "", 503, nil)
	request("POST", path, validBody, 503, nil)
}

func TestEventWaitsForArchive(t *testing.T) {
	pool := newTestDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := migrations.Apply(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := kiosk.NewStore(pool)
	item, err := store.Create(ctx, kiosk.CreateInput{Name: "Samtidighetsprov", Location: "Test", Status: "active"})
	if err != nil {
		t.Fatal(err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "UPDATE kiosks SET archived_at = now() WHERE id = $1", item.ID); err != nil {
		t.Fatal(err)
	}
	input := kiosk.CreateEventInput{Type: "service", Description: "Samtidigt försök", OccurredAt: time.Now().UTC()}
	lockCtx, lockCancel := context.WithTimeout(ctx, 150*time.Millisecond)
	_, err = store.CreateEvent(lockCtx, item.ID, input)
	lockCancel()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("creation must wait for archive lock until deadline, got %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateEvent(ctx, item.ID, input); !errors.Is(err, kiosk.ErrArchived) {
		t.Fatalf("expected archived kiosk error, got %v", err)
	}
	items, err := store.ListEvents(ctx, item.ID, 50, 0)
	if err != nil || len(items) != 0 {
		t.Fatalf("event inserted during archive: %+v error=%v", items, err)
	}
}
