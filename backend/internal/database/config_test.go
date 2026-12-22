package database

import (
	"crypto/tls"
	"path/filepath"
	"strings"
	"testing"
)

func cleanEnvironment(t *testing.T) {
	t.Helper()
	for _, key := range []string{"DATABASE_URL", "PGHOST", "PGPORT", "PGDATABASE", "PGUSER", "PGPASSWORD", "PGSSLMODE", "PGSSLROOTCERT", "PGSERVICE", "PGSERVICEFILE"} {
		t.Setenv(key, "")
	}
}

func TestAWSConfigRequiresVerifiedTLS(t *testing.T) {
	cleanEnvironment(t)
	t.Setenv("PGHOST", "database.example.test")
	t.Setenv("PGDATABASE", "kioskgo")
	t.Setenv("PGUSER", "kioskgo_app")
	t.Setenv("PGPASSWORD", "private-password")
	t.Setenv("PGSSLROOTCERT", filepath.Join("..", "..", "certs", "rds-eu-north-1.pem"))
	t.Setenv("PGSSLMODE", "require")
	if _, err := PoolConfigFromEnv(); err == nil {
		t.Fatal("AWS config must reject TLS without hostname verification")
	}
	t.Setenv("PGSSLMODE", "verify-full")
	cfg, err := PoolConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	var secure *tls.Config = cfg.ConnConfig.TLSConfig
	if secure == nil || secure.InsecureSkipVerify || secure.ServerName != "database.example.test" || secure.RootCAs == nil || len(cfg.ConnConfig.Fallbacks) != 0 {
		t.Fatal("expected verified TLS, trusted CA and no insecure fallback")
	}
}

func TestLocalURLAndRedactedErrors(t *testing.T) {
	cleanEnvironment(t)
	t.Setenv("DATABASE_URL", "postgres://local:password@127.0.0.1/kioskgo?sslmode=disable")
	cfg, err := PoolConfigFromEnv()
	if err != nil || cfg.ConnConfig.Database != "kioskgo" {
		t.Fatal("local DATABASE_URL must continue working")
	}
	t.Setenv("DATABASE_URL", "postgres://local:private-password@127.0.0.1/kioskgo?sslmode=invalid")
	if _, err := PoolConfigFromEnv(); err == nil || strings.Contains(err.Error(), "private-password") {
		t.Fatal("invalid config must fail without exposing the password")
	}
	t.Setenv("DATABASE_URL", "")
	if _, err := PoolConfigFromEnv(); err == nil {
		t.Fatal("missing config must not fall back to default PostgreSQL credentials")
	}
}
