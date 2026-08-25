package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"domain-monitor/internal/config"
	_ "github.com/go-sql-driver/mysql"
)

// NewDB initializes MySQL connection pool with production settings
func NewDB(cfg *config.Config) (*sql.DB, error) {
	db, err := sql.Open("mysql", cfg.DSN())
	if err != nil {
		return nil, fmt.Errorf("failed to open mysql connection: %w", err)
	}

	db.SetMaxOpenConns(cfg.DBMaxOpenConns)
	db.SetMaxIdleConns(cfg.DBMaxIdleConns)
	db.SetConnMaxLifetime(cfg.DBConnMaxLifetime)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("failed to ping mysql database: %w", err)
	}

	return db, nil
}
