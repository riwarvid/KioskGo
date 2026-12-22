package migrations

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)



func EnsureApplicationRole(ctx context.Context, pool *pgxpool.Pool, password string) error {
	if len(password) < 32 {
		return errors.New("appens databaslösenord är för kort")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(74109261008)"); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, "SELECT set_config('kioskgo.app_password', $1, true)", password); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `DO $bootstrap$
	BEGIN
		IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'kioskgo_app') THEN
			CREATE ROLE kioskgo_app LOGIN;
		END IF;
		-- Standardvärdena för en ny roll är utan dessa administratörsrättigheter.
		-- Vägra återanvända en befintlig privilegierad roll eller rollmedlemskap.
		-- RDS-administratören är inte PostgreSQL-superuser och ska inte försöka
		-- ändra superuser-/replication-flaggor i en vanlig migrering.
		IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'kioskgo_app'
			AND (rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls))
			OR EXISTS (SELECT 1 FROM pg_auth_members m JOIN pg_roles r ON r.oid = m.member
				WHERE r.rolname = 'kioskgo_app') THEN
			RAISE EXCEPTION 'kioskgo_app har oväntade privilegier';
		END IF;
		ALTER ROLE kioskgo_app LOGIN NOINHERIT;
		EXECUTE format('ALTER ROLE kioskgo_app PASSWORD %L', current_setting('kioskgo.app_password'));
		EXECUTE format('GRANT CONNECT ON DATABASE %I TO kioskgo_app', current_database());
	END $bootstrap$;
	REVOKE CREATE ON SCHEMA public FROM PUBLIC;
	GRANT USAGE ON SCHEMA public TO kioskgo_app;
	GRANT SELECT, INSERT, UPDATE ON kiosks TO kioskgo_app;
	GRANT SELECT, INSERT ON kiosk_events TO kioskgo_app;
	GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO kioskgo_app;`)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
