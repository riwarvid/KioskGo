

package database

import (
	"errors"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
)

func PoolConfigFromEnv() (*pgxpool.Config, error) {
	connectionURL := os.Getenv("DATABASE_URL")
	if connectionURL == "" {

		for _, key := range []string{"PGHOST", "PGDATABASE", "PGUSER", "PGPASSWORD", "PGSSLROOTCERT"} {
			if os.Getenv(key) == "" {
				return nil, errors.New("ange DATABASE_URL lokalt eller fullständig PG-konfiguration för AWS")
			}
		}
		if os.Getenv("PGSSLMODE") != "verify-full" {
			return nil, errors.New("PG-konfigurationen kräver PGSSLMODE=verify-full")
		}
	}
	config, err := pgxpool.ParseConfig(connectionURL)
	if err != nil {


		return nil, errors.New("databaskonfigurationen har ogiltigt format eller CA-certifikat")
	}
	return config, nil
}
