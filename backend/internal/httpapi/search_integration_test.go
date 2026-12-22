//go:build integration

package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"
	"time"

	"kioskgo/backend/internal/kiosk"
	"kioskgo/backend/migrations"
)

func TestKioskSearchAndStatus(t *testing.T) {
	pool := newTestDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := migrations.Apply(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := kiosk.NewStore(pool)
	fixtures := []kiosk.CreateInput{
		{Name: "Entré Åland", Location: "Stockholm", Status: "active"},
		{Name: "Kiosk Södra", Location: "Stockholm, plan 2", Status: "faulty"},
		{Name: "Servicekiosk", Location: "Malmö", Status: "maintenance"},
		{Name: "Lagerkiosk", Location: "Uppsala", Status: "inactive"},
		{Name: `100%_klar\kiosk`, Location: "Göteborg's entré", Status: "faulty"},
		{Name: "Arkiverad Stockholm", Location: "Stockholm", Status: "faulty"},
	}
	ids := make([]int64, 0, len(fixtures))
	for _, input := range fixtures {
		item, err := store.Create(ctx, input)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, item.ID)
	}
	if err := store.Archive(ctx, ids[5]); err != nil {
		t.Fatal(err)
	}
	handler := New(pool, slog.New(slog.NewTextHandler(io.Discard, nil)), localAuth(t))
	all := []int64{ids[4], ids[3], ids[2], ids[1], ids[0]}

	tests := []struct {
		name   string
		query  url.Values
		want   []int64
		limit  int
		offset int
	}{
		{"unfiltered", nil, all, 50, 0},
		{"location substring", url.Values{"q": {"STOCKholm"}}, []int64{ids[1], ids[0]}, 50, 0},
		{"name substring", url.Values{"q": {"kiosk söDRA"}}, []int64{ids[1]}, 50, 0},
		{"Swedish letters", url.Values{"q": {"åLAND"}}, []int64{ids[0]}, 50, 0},
		{"apostrophe", url.Values{"q": {"GÖTEBORG'S"}}, []int64{ids[4]}, 50, 0},
		{"literal percent", url.Values{"q": {"%"}}, []int64{ids[4]}, 50, 0},
		{"literal underscore", url.Values{"q": {"_"}}, []int64{ids[4]}, 50, 0},
		{"literal backslash", url.Values{"q": {`\`}}, []int64{ids[4]}, 50, 0},
		{"SQL-like text", url.Values{"q": {"' OR 1=1 --"}}, []int64{}, 50, 0},
		{"faulty status", url.Values{"status": {"faulty"}}, []int64{ids[4], ids[1]}, 50, 0},
		{"active status", url.Values{"status": {"active"}}, []int64{ids[0]}, 50, 0},
		{"maintenance status", url.Values{"status": {"maintenance"}}, []int64{ids[2]}, 50, 0},
		{"inactive status", url.Values{"status": {"inactive"}}, []int64{ids[3]}, 50, 0},
		{"combined filters", url.Values{"q": {"stockholm"}, "status": {"faulty"}}, []int64{ids[1]}, 50, 0},
		{"combined no matches", url.Values{"q": {"stockholm"}, "status": {"inactive"}}, []int64{}, 50, 0},
		{"trimmed filters", url.Values{"q": {"  stockholm  "}, "status": {" faulty "}}, []int64{ids[1]}, 50, 0},
		{"blank filters", url.Values{"q": {"  "}, "status": {""}}, all, 50, 0},
		{"pagination after filtering", url.Values{"q": {"stockholm"}, "limit": {"1"}, "offset": {"1"}}, []int64{ids[0]}, 1, 1},
		{"past last page", url.Values{"status": {"faulty"}, "offset": {"10"}}, []int64{}, 50, 10},
		{"no matches", url.Values{"q": {"finns inte"}}, []int64{}, 50, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest("GET", "/api/kiosks?"+tt.query.Encode(), nil))
			if w.Code != 200 {
				t.Fatalf("status=%d: %s", w.Code, w.Body.String())
			}
			var page struct {
				Items  []kiosk.Kiosk `json:"items"`
				Limit  int           `json:"limit"`
				Offset int           `json:"offset"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
				t.Fatal(err)
			}
			got := make([]int64, 0, len(page.Items))
			for _, item := range page.Items {
				got = append(got, item.ID)
			}
			if page.Items == nil || !reflect.DeepEqual(got, tt.want) || page.Limit != tt.limit || page.Offset != tt.offset {
				t.Fatalf("unexpected page: IDs=%v want=%v page=%+v", got, tt.want, page)
			}
		})
	}
}
