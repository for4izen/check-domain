package main

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"domain-monitor/internal/config"
	"domain-monitor/internal/logging"
	_ "github.com/go-sql-driver/mysql"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}

	logger := logging.New(os.Stdout, logging.ParseLevel(cfg.LogLevel), "json")
	logging.SetDefault(logger)

	logging.Info("connecting to database for migrations...")

	db, err := sql.Open("mysql", cfg.DSN())
	if err != nil {
		logging.Error("failed to connect to MySQL", logging.Fields{"error": err.Error()})
		os.Exit(1)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		logging.Error("failed to ping MySQL", logging.Fields{"error": err.Error()})
		os.Exit(1)
	}

	// Create schema_migrations table if not exists
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version VARCHAR(255) PRIMARY KEY,
			applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
	`)
	if err != nil {
		logging.Error("failed to create schema_migrations table", logging.Fields{"error": err.Error()})
		os.Exit(1)
	}

	// Read migration directory
	migrationsDir := "migrations"
	if envDir := os.Getenv("MIGRATIONS_DIR"); envDir != "" {
		migrationsDir = envDir
	}

	files, err := os.ReadDir(migrationsDir)
	if err != nil {
		logging.Error("failed to read migrations dir", logging.Fields{"dir": migrationsDir, "error": err.Error()})
		os.Exit(1)
	}

	var upFiles []string
	for _, f := range files {
		if !f.IsDir() && strings.HasSuffix(f.Name(), ".up.sql") {
			upFiles = append(upFiles, f.Name())
		}
	}
	sort.Strings(upFiles)

	for _, file := range upFiles {
		version := strings.TrimSuffix(file, ".up.sql")

		var count int
		err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations WHERE version = ?", version).Scan(&count)
		if err != nil {
			logging.Error("failed to check migration status", logging.Fields{"file": file, "error": err.Error()})
			os.Exit(1)
		}

		if count > 0 {
			logging.Info("migration already applied, skipping", logging.Fields{"version": version})
			continue
		}

		logging.Info("applying migration", logging.Fields{"file": file})
		content, err := os.ReadFile(filepath.Join(migrationsDir, file))
		if err != nil {
			logging.Error("failed to read migration file", logging.Fields{"file": file, "error": err.Error()})
			os.Exit(1)
		}

		// Execute SQL statement
		tx, err := db.Begin()
		if err != nil {
			logging.Error("failed to start transaction", logging.Fields{"error": err.Error()})
			os.Exit(1)
		}

		// Split on semicolons or execute whole block
		statements := strings.Split(string(content), ";")
		for _, stmt := range statements {
			cleanStmt := strings.TrimSpace(stmt)
			if cleanStmt == "" {
				continue
			}
			if _, err := tx.Exec(cleanStmt); err != nil {
				tx.Rollback()
				logging.Error("failed executing migration SQL", logging.Fields{"file": file, "error": err.Error(), "stmt": cleanStmt})
				os.Exit(1)
			}
		}

		if _, err := tx.Exec("INSERT INTO schema_migrations (version) VALUES (?)", version); err != nil {
			tx.Rollback()
			logging.Error("failed recording migration", logging.Fields{"version": version, "error": err.Error()})
			os.Exit(1)
		}

		if err := tx.Commit(); err != nil {
			logging.Error("failed committing migration transaction", logging.Fields{"file": file, "error": err.Error()})
			os.Exit(1)
		}

		logging.Info("migration applied successfully", logging.Fields{"version": version})
	}

	logging.Info("all database migrations completed successfully!")
}
