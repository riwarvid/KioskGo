package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"kioskgo/backend/internal/kiosk"
)

func (a *API) createKiosk(w http.ResponseWriter, r *http.Request) {
	var input kiosk.CreateInput
	if !a.decodeJSON(w, r, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	input.Location = strings.TrimSpace(input.Location)
	if message := validateInput(&input); message != "" {
		a.fail(w, http.StatusBadRequest, "validation_error", message)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()
	item, err := a.store.Create(ctx, input)
	if err != nil {
		a.databaseError(w, err)
		return
	}
	a.json(w, http.StatusCreated, item)
}


func validateInput(input *kiosk.CreateInput) string {
	if message := validateText(input.Name, "Namn", 120); message != "" {
		return message
	}
	if message := validateText(input.Location, "Plats", 255); message != "" {
		return message
	}
	if input.Status == "" {
		input.Status = "inactive"
	}
	return validateStatus(input.Status)
}


func validateText(value, label string, max int) string {
	if n := utf8.RuneCountInString(value); n < 1 || n > max {
		return fmt.Sprintf("%s måste innehålla 1–%d tecken.", label, max)
	}
	if strings.ContainsRune(value, '\x00') {
		return label + " får inte innehålla nulltecken."
	}
	return ""
}

func validateStatus(status string) string {
	switch status {
	case "active", "faulty", "maintenance", "inactive":
		return ""
	default:
		return "Status måste vara active, faulty, maintenance eller inactive."
	}
}


func (a *API) kioskFilters(w http.ResponseWriter, r *http.Request) (kiosk.ListFilter, bool) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		a.fail(w, http.StatusBadRequest, "validation_error", "Frågeparametrarna har ogiltigt URL-format.")
		return kiosk.ListFilter{}, false
	}

	if len(query["q"]) > 1 || len(query["status"]) > 1 {
		a.fail(w, http.StatusBadRequest, "validation_error", "q och status får anges högst en gång vardera.")
		return kiosk.ListFilter{}, false
	}
	filter := kiosk.ListFilter{
		Query:  strings.TrimSpace(query.Get("q")),
		Status: strings.TrimSpace(query.Get("status")),
	}
	if !utf8.ValidString(filter.Query) {
		a.fail(w, http.StatusBadRequest, "validation_error", "Söktext måste vara giltig UTF-8.")
		return kiosk.ListFilter{}, false
	}
	if filter.Query != "" {
		if message := validateText(filter.Query, "Söktext", 255); message != "" {
			a.fail(w, http.StatusBadRequest, "validation_error", message)
			return kiosk.ListFilter{}, false
		}
	}
	if filter.Status != "" {
		if message := validateStatus(filter.Status); message != "" {
			a.fail(w, http.StatusBadRequest, "validation_error", message)
			return kiosk.ListFilter{}, false
		}
	}
	return filter, true
}

func (a *API) listKiosks(w http.ResponseWriter, r *http.Request) {
	filter, ok := a.kioskFilters(w, r)
	if !ok {
		return
	}
	limit, offset, ok := a.pagination(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()
	items, err := a.store.List(ctx, filter, limit, offset)
	if err != nil {
		a.databaseError(w, err)
		return
	}
	a.json(w, http.StatusOK, struct {
		Items  []kiosk.Kiosk `json:"items"`
		Limit  int           `json:"limit"`
		Offset int           `json:"offset"`
	}{Items: items, Limit: limit, Offset: offset})
}

func (a *API) kioskID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		a.fail(w, http.StatusBadRequest, "validation_error", "Kioskens ID måste vara ett positivt heltal.")
		return 0, false
	}
	return id, true
}


func (a *API) getKiosk(w http.ResponseWriter, r *http.Request) {
	id, ok := a.kioskID(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()
	item, err := a.store.Get(ctx, id)
	if err != nil {
		a.databaseError(w, err)
		return
	}
	a.json(w, http.StatusOK, item)
}


func (a *API) updateKiosk(w http.ResponseWriter, r *http.Request) {
	id, ok := a.kioskID(w, r)
	if !ok {
		return
	}
	var fields map[string]json.RawMessage
	if !a.decodeJSON(w, r, &fields) {
		return
	}
	if len(fields) == 0 {
		a.fail(w, http.StatusBadRequest, "validation_error", "Skicka minst ett av fälten name, location eller status.")
		return
	}
	var input kiosk.UpdateInput
	for field, raw := range fields {

		if field != "name" && field != "location" && field != "status" {
			a.fail(w, http.StatusBadRequest, "invalid_json", "Tillåtna fält är name, location och status.")
			return
		}
		var value *string
		if err := json.Unmarshal(raw, &value); err != nil || value == nil {
			a.fail(w, http.StatusBadRequest, "validation_error", "Skickade fält måste vara text och får inte vara null.")
			return
		}
		switch field {
		case "name":
			*value = strings.TrimSpace(*value)
			if message := validateText(*value, "Namn", 120); message != "" {
				a.fail(w, http.StatusBadRequest, "validation_error", message)
				return
			}
			input.Name = value
		case "location":
			*value = strings.TrimSpace(*value)
			if message := validateText(*value, "Plats", 255); message != "" {
				a.fail(w, http.StatusBadRequest, "validation_error", message)
				return
			}
			input.Location = value
		case "status":
			if message := validateStatus(*value); message != "" {
				a.fail(w, http.StatusBadRequest, "validation_error", message)
				return
			}
			input.Status = value
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()
	item, err := a.store.Update(ctx, id, input)
	if err != nil {
		a.databaseError(w, err)
		return
	}
	a.json(w, http.StatusOK, item)
}


func (a *API) archiveKiosk(w http.ResponseWriter, r *http.Request) {
	id, ok := a.kioskID(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()
	if err := a.store.Archive(ctx, id); err != nil {
		a.databaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
