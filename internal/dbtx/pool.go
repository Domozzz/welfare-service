package dbtx

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// NewDB opens a GORM connection over Postgres (gorm.io/driver/postgres uses
// pgx under the hood). Logger is silenced: GORM's default logger would print
// full SQL statements, which can carry OTP hashes, session tokens, or other
// sensitive query args — the app's own RedactingLogger is the only logger
// that should ever see request-shaped data.
func NewDB(ctx context.Context, databaseURL string) (*gorm.DB, error) {
	if !strings.Contains(databaseURL, "sslmode=require") {
		return nil, fmt.Errorf("DATABASE_URL must require TLS (sslmode=require)")
	}

	db, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get underlying sql.DB: %w", err)
	}
	// Mirrors the previous pgxpool.MaxConns=10/MinConns=1 sizing as closely as
	// database/sql's pooling model allows (it has no direct MinConns knob).
	sqlDB.SetMaxOpenConns(10)
	sqlDB.SetMaxIdleConns(1)

	if err := sqlDB.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return db, nil
}
