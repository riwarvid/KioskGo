
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"kioskgo/backend/internal/auth"
	"kioskgo/backend/internal/kiosk"
)

const queryTimeout = 3 * time.Second

type API struct {
	pool   *pgxpool.Pool
	store  *kiosk.Store
	logger *slog.Logger
	auth   *auth.Auth
}


func New(pool *pgxpool.Pool, logger *slog.Logger, authentication *auth.Auth) http.Handler {
	if authentication == nil {
		panic("HTTP API kräver explicit auth-konfiguration")
	}
	a := &API{pool: pool, store: kiosk.NewStore(pool), logger: logger, auth: authentication}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.health)
	mux.HandleFunc("GET /readyz", a.ready)
	mux.HandleFunc("GET /api/auth/config", a.authConfig)
	mux.HandleFunc("GET /api/kiosks", a.listKiosks)
	mux.HandleFunc("POST /api/kiosks", a.createKiosk)
	mux.HandleFunc("GET /api/kiosks/{id}", a.getKiosk)
	mux.HandleFunc("PATCH /api/kiosks/{id}", a.updateKiosk)
	mux.HandleFunc("DELETE /api/kiosks/{id}", a.archiveKiosk)
	mux.HandleFunc("GET /api/kiosks/{id}/events", a.listEvents)
	mux.HandleFunc("POST /api/kiosks/{id}/events", a.createEvent)
	mux.HandleFunc("/healthz", a.methodNotAllowed("GET, HEAD"))
	mux.HandleFunc("/readyz", a.methodNotAllowed("GET, HEAD"))
	mux.HandleFunc("/api/kiosks", a.methodNotAllowed("GET, POST, HEAD"))
	mux.HandleFunc("/api/kiosks/{id}", a.methodNotAllowed("GET, PATCH, DELETE, HEAD"))
	mux.HandleFunc("/api/kiosks/{id}/events", a.methodNotAllowed("GET, POST, HEAD"))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		a.fail(w, http.StatusNotFound, "not_found", "Sökvägen finns inte.")
	})
	return a.logRequests(a.cors(a.requireAuth(mux)))
}

func (a *API) methodNotAllowed(allow string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", allow)
		a.fail(w, http.StatusMethodNotAllowed, "method_not_allowed", "HTTP-metoden stöds inte.")
	}
}


func (a *API) health(w http.ResponseWriter, r *http.Request) {
	a.json(w, http.StatusOK, map[string]string{"status": "ok"})
}


func (a *API) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()
	for _, query := range []string{"SELECT id FROM kiosks LIMIT 0", "SELECT id FROM kiosk_events LIMIT 0"} {
		if _, err := a.pool.Exec(ctx, query); err != nil {
			a.logger.Error("databasen är inte redo", "error", err)
			a.fail(w, http.StatusServiceUnavailable, "not_ready", "Databasen är inte tillgänglig eller migrerad.")
			return
		}
	}
	a.json(w, http.StatusOK, map[string]string{"status": "ready"})
}


func (a *API) decodeJSON(w http.ResponseWriter, r *http.Request, input any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		a.fail(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Använd Content-Type: application/json.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(input); err != nil {
		a.invalidJSON(w, err)
		return false
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		a.invalidJSON(w, err)
		return false
	}
	return true
}


func queryInt(r *http.Request, key string, fallback, min, max int) (int, error) {
	values, ok := r.URL.Query()[key]
	if !ok {
		return fallback, nil
	}
	if len(values) != 1 {
		return 0, errors.New("duplicate query parameter")
	}
	n, err := strconv.Atoi(values[0])
	if err != nil || n < min || n > max {
		return 0, errors.New("invalid query parameter")
	}
	return n, nil
}

func (a *API) pagination(w http.ResponseWriter, r *http.Request) (limit, offset int, ok bool) {
	limit, err := queryInt(r, "limit", 50, 1, 100)
	if err != nil {
		a.fail(w, http.StatusBadRequest, "validation_error", "limit måste vara ett heltal mellan 1 och 100.")
		return 0, 0, false
	}
	offset, err = queryInt(r, "offset", 0, 0, 2147483647)
	if err != nil {
		a.fail(w, http.StatusBadRequest, "validation_error", "offset måste vara ett heltal mellan 0 och 2147483647.")
		return 0, 0, false
	}
	return limit, offset, true
}

func (a *API) invalidJSON(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		a.fail(w, http.StatusRequestEntityTooLarge, "body_too_large", "Anropets innehåll får vara högst 16 KiB.")
		return
	}
	a.fail(w, http.StatusBadRequest, "invalid_json", "Skicka ett giltigt JSON-objekt med tillåtna fält.")
}


func (a *API) databaseError(w http.ResponseWriter, err error) {
	if errors.Is(err, kiosk.ErrNotFound) {
		a.fail(w, http.StatusNotFound, "kiosk_not_found", "Kiosken finns inte.")
		return
	}
	if errors.Is(err, kiosk.ErrArchived) {
		a.fail(w, http.StatusConflict, "kiosk_archived", "En arkiverad kiosk kan inte ändras eller få nya händelser.")
		return
	}
	a.logger.Error("databasfråga misslyckades", "error", err)
	a.fail(w, http.StatusServiceUnavailable, "database_unavailable", "Databasoperationen kunde inte slutföras.")
}

func (a *API) fail(w http.ResponseWriter, status int, code, message string) {
	a.json(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func (a *API) json(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		a.logger.Error("kunde inte skriva HTTP-svar", "error", err)
	}
}

type responseWriter struct {
	http.ResponseWriter
	status int
}

func (w *responseWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(p)
}


func (a *API) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rw := &responseWriter{ResponseWriter: w}
		defer func() {
			if recovered := recover(); recovered != nil {
				a.logger.Error("oväntat fel i HTTP-hantering", "error", recovered)
				if rw.status == 0 {
					a.fail(rw, http.StatusInternalServerError, "internal_error", "Ett oväntat fel inträffade.")
				}
			}
			a.logger.Info("http_request", "method", r.Method, "path", r.URL.Path, "status", rw.status, "duration_ms", time.Since(start).Milliseconds())
		}()
		next.ServeHTTP(rw, r)
	})
}
