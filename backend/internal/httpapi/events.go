
package httpapi

import (
	"context"
	"net/http"
	"strings"

	"kioskgo/backend/internal/kiosk"
)


func (a *API) createEvent(w http.ResponseWriter, r *http.Request) {
	id, ok := a.kioskID(w, r)
	if !ok {
		return
	}
	var input kiosk.CreateEventInput
	if !a.decodeJSON(w, r, &input) {
		return
	}
	input.Description = strings.TrimSpace(input.Description)
	if message := validateEvent(input); message != "" {
		a.fail(w, http.StatusBadRequest, "validation_error", message)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()
	item, err := a.store.CreateEvent(ctx, id, input)
	if err != nil {
		a.databaseError(w, err)
		return
	}
	a.json(w, http.StatusCreated, item)
}


func validateEvent(input kiosk.CreateEventInput) string {
	switch input.Type {
	case "fault", "service", "configuration_change", "component_replacement":
	default:
		return "Typ måste vara fault, service, configuration_change eller component_replacement."
	}
	if message := validateText(input.Description, "Beskrivning", 4000); message != "" {
		return message
	}
	if input.OccurredAt.IsZero() {
		return "Ange occurred_at som en tidpunkt med tidszon i RFC 3339-format."
	}
	return ""
}


func (a *API) listEvents(w http.ResponseWriter, r *http.Request) {
	id, ok := a.kioskID(w, r)
	if !ok {
		return
	}
	limit, offset, ok := a.pagination(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()
	items, err := a.store.ListEvents(ctx, id, limit, offset)
	if err != nil {
		a.databaseError(w, err)
		return
	}
	a.json(w, http.StatusOK, struct {
		Items  []kiosk.Event `json:"items"`
		Limit  int           `json:"limit"`
		Offset int           `json:"offset"`
	}{Items: items, Limit: limit, Offset: offset})
}
