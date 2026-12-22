package httpapi

import (
	"net/http"
	"strings"
)


func (a *API) authConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	a.json(w, http.StatusOK, a.auth.PublicConfig())
}

func (a *API) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		if r.URL.Path != "/api" && !strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api/auth/config" {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if a.auth.PublicConfig().Mode == "local" {
			next.ServeHTTP(w, r)
			return
		}
		values := r.Header.Values("Authorization")
		var fields []string
		if len(values) == 1 {
			fields = strings.Fields(values[0])
		}
		if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") || a.auth.Verify(r.Context(), fields[1]) != nil {

			w.Header().Set("WWW-Authenticate", "Bearer")
			a.fail(w, http.StatusUnauthorized, "unauthorized", "Logga in igen för att fortsätta.")
			return
		}
		next.ServeHTTP(w, r)
	})
}
