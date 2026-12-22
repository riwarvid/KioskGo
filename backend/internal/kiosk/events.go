package kiosk

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)


type Event struct {
	ID          int64     `json:"id"`
	KioskID     int64     `json:"kiosk_id"`
	Type        string    `json:"type"`
	Description string    `json:"description"`
	OccurredAt  time.Time `json:"occurred_at"`
	CreatedAt   time.Time `json:"created_at"`
}

type CreateEventInput struct {
	Type        string    `json:"type"`
	Description string    `json:"description"`
	OccurredAt  time.Time `json:"occurred_at"`
}


func (s *Store) CreateEvent(ctx context.Context, kioskID int64, input CreateEventInput) (Event, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Event{}, err
	}
	defer tx.Rollback(ctx)

	var archivedAt *time.Time
	err = tx.QueryRow(ctx, "SELECT archived_at FROM kiosks WHERE id = $1 FOR UPDATE", kioskID).Scan(&archivedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Event{}, ErrNotFound
	}
	if err != nil {
		return Event{}, err
	}
	if archivedAt != nil {
		return Event{}, ErrArchived
	}

	item, err := scanEvent(tx.QueryRow(ctx, `
		INSERT INTO kiosk_events (kiosk_id, type, description, occurred_at)
		VALUES ($1, $2, $3, $4)
		RETURNING id, kiosk_id, type, description, occurred_at, created_at
	`, kioskID, input.Type, input.Description, input.OccurredAt))
	if err != nil {
		return Event{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Event{}, err
	}
	return item, nil
}


func (s *Store) ListEvents(ctx context.Context, kioskID int64, limit, offset int) ([]Event, error) {
	if _, err := s.Get(ctx, kioskID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, kiosk_id, type, description, occurred_at, created_at
		FROM kiosk_events
		WHERE kiosk_id = $1
		ORDER BY occurred_at ASC, id ASC
		LIMIT $2 OFFSET $3
	`, kioskID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Event, 0)
	for rows.Next() {
		item, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func scanEvent(row pgx.Row) (Event, error) {
	var event Event
	err := row.Scan(&event.ID, &event.KioskID, &event.Type, &event.Description, &event.OccurredAt, &event.CreatedAt)

	event.OccurredAt = event.OccurredAt.UTC()
	event.CreatedAt = event.CreatedAt.UTC()
	return event, err
}
