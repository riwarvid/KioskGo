//go:build integration

package migrations

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)


func TestApplicationRolePermissions(t *testing.T) {
	if os.Getenv("TEST_ROLE_BOOTSTRAP") != "isolated-cluster" {
		t.Skip("rollprovet kräver TEST_ROLE_BOOTSTRAP=isolated-cluster mot ett separat provkluster")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal("invalid test configuration")
	}
	defer admin.Close()
	name := fmt.Sprintf("kioskgo_roles_%d", time.Now().UnixNano())
	identifier := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+identifier); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE "+identifier+" WITH (FORCE)"); err != nil {
			t.Error(err)
		}
		if _, err := admin.Exec(context.Background(), "DROP ROLE IF EXISTS kioskgo_app"); err != nil {
			t.Error(err)
		}
	}()
	cfg := admin.Config()
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := Apply(ctx, pool); err != nil {
		t.Fatal(err)
	}

	password := "test-password-'with-special-characters\\-0123456789"
	for range 2 {
		if err := EnsureApplicationRole(ctx, pool, password); err != nil {
			t.Fatal("role bootstrap failed:", err)
		}
	}
	cfg = pool.Config()
	cfg.ConnConfig.User = "kioskgo_app"
	cfg.ConnConfig.Password = password
	app, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	var id int64
	if err := app.QueryRow(ctx, "INSERT INTO kiosks(name,location) VALUES('test','test') RETURNING id").Scan(&id); err != nil {
		t.Fatal("app must be able to create kiosks:", err)
	}
	if _, err := app.Exec(ctx, "UPDATE kiosks SET status='active' WHERE id=$1", id); err != nil {
		t.Fatal("app must be able to update kiosks:", err)
	}
	if _, err := app.Exec(ctx, "INSERT INTO kiosk_events(kiosk_id,type,description,occurred_at) VALUES($1,'service','test',now())", id); err != nil {
		t.Fatal("app must be able to append history:", err)
	}
	for _, query := range []string{
		"CREATE TABLE forbidden(id int)",
		"DROP TABLE kiosks",
		"UPDATE kiosk_events SET description='forbidden'",
		"DELETE FROM kiosk_events",
		"SELECT * FROM schema_migrations",
		"CREATE ROLE forbidden_role",
	} {
		if _, err := app.Exec(ctx, query); err == nil {
			t.Fatalf("app must not be allowed to execute %q", query)
		}
	}
}
