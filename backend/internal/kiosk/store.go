
package kiosk

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound = errors.New("kiosk not found")
	ErrArchived = errors.New("kiosk archived")
)


type Kiosk struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Location   string     `json:"location"`
	Status     string     `json:"status"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
	ArchivedAt *time.Time `json:"archived_at"`
}


type CreateInput struct {
	Name     string `json:"name"`
	Location string `json:"location"`
	Status   string `json:"status"`
}


type UpdateInput struct {
	Name     *string
	Location *string
	Status   *string
}


type ListFilter struct {
	Query  string
	Status string
}


type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) Create(ctx context.Context, input CreateInput) (Kiosk, error) {
	return scanKiosk(s.pool.QueryRow(ctx, `
		INSERT INTO kiosks (name, location, status)
		VALUES ($1, $2, $3)
		RETURNING id, name, location, status, created_at, updated_at, archived_at
	`, input.Name, input.Location, input.Status))
}


func (s *Store) List(ctx context.Context, filter ListFilter, limit, offset int) ([]Kiosk, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, location, status, created_at, updated_at, archived_at
		FROM kiosks
		WHERE archived_at IS NULL
		  AND ($1 = '' OR strpos(lower(name), lower($1)) > 0
		               OR strpos(lower(location), lower($1)) > 0)
		  AND ($2 = '' OR status = $2)
		ORDER BY created_at DESC, id DESC
		LIMIT $3 OFFSET $4
	`, filter.Query, filter.Status, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()


	items := make([]Kiosk, 0)
	for rows.Next() {
		item, err := scanKiosk(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}


func (s *Store) Get(ctx context.Context, id int64) (Kiosk, error) {
	item, err := scanKiosk(s.pool.QueryRow(ctx, `
		SELECT id, name, location, status, created_at, updated_at, archived_at
		FROM kiosks WHERE id = $1
	`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Kiosk{}, ErrNotFound
	}
	return item, err
}


func (s *Store) Update(ctx context.Context, id int64, input UpdateInput) (Kiosk, error) {
	item, err := scanKiosk(s.pool.QueryRow(ctx, `
		UPDATE kiosks
		SET name = COALESCE($2, name),
		    location = COALESCE($3, location),
		    status = COALESCE($4, status),
		    updated_at = now()
		WHERE id = $1 AND archived_at IS NULL
		RETURNING id, name, location, status, created_at, updated_at, archived_at
	`, id, input.Name, input.Location, input.Status))
	if !errors.Is(err, pgx.ErrNoRows) {
		return item, err
	}

	if _, err := s.Get(ctx, id); err != nil {
		return Kiosk{}, err
	}
	return Kiosk{}, ErrArchived
}


func (s *Store) Archive(ctx context.Context, id int64) error {
	var savedID int64
	err := s.pool.QueryRow(ctx, `
		UPDATE kiosks
		SET archived_at = COALESCE(archived_at, now()),
		    updated_at = CASE WHEN archived_at IS NULL THEN now() ELSE updated_at END
		WHERE id = $1
		RETURNING id
	`, id).Scan(&savedID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}


func scanKiosk(row pgx.Row) (Kiosk, error) {
	var k Kiosk
	err := row.Scan(&k.ID, &k.Name, &k.Location, &k.Status, &k.CreatedAt, &k.UpdatedAt, &k.ArchivedAt)
	return k, err
}
