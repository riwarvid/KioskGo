
package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"kioskgo/backend/internal/database"
	"kioskgo/backend/migrations"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	config, err := database.PoolConfigFromEnv()
	if err != nil {
		logger.Error("databaskonfiguration saknas eller är ogiltig", "error", err)
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		logger.Error("DATABASE_URL har ogiltigt format")
		os.Exit(1)
	}
	defer pool.Close()
	applied, err := migrations.Apply(ctx, pool)
	if err != nil {
		logger.Error("migrering misslyckades", "error", err)
		os.Exit(1)
	}

	if password := os.Getenv("APP_DB_PASSWORD"); password != "" {
		if err := migrations.EnsureApplicationRole(ctx, pool, password); err != nil {

			logger.Error("kunde inte förbereda appens databasroll")
			os.Exit(1)
		}
	}
	logger.Info("migrering klar", "applied", applied)
}
