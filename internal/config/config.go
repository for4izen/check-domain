package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	AppEnv   string
	AppPort  string
	LogLevel string

	// Database
	DBHost            string
	DBPort            string
	DBDatabase        string
	DBUsername        string
	DBPassword        string
	DBMaxOpenConns    int
	DBMaxIdleConns    int
	DBConnMaxLifetime time.Duration

	// Redis
	RedisAddr     string
	RedisPassword string
	RedisDB       int

	// Discord
	DiscordWebhookURL string

	// Worker & Concurrency
	WorkerConcurrency        int
	ConfirmationDelaySeconds int

	// RDAP & HTTP
	RDAPTimeout           time.Duration
	RDAPBootstrapCacheTTL time.Duration
	HTTPMaxIdleConns      int
	HTTPMaxIdleConnsHost  int
	HTTPIdleConnTimeout   time.Duration

	// Scheduler
	SchedulerInterval  time.Duration
	SchedulerBatchSize int
}

func Load() (*Config, error) {
	cfg := &Config{
		AppEnv:   getEnv("APP_ENV", "development"),
		AppPort:  getEnv("APP_PORT", "8080"),
		LogLevel: getEnv("LOG_LEVEL", "info"),

		DBHost:            getEnv("DB_HOST", "127.0.0.1"),
		DBPort:            getEnv("DB_PORT", "3306"),
		DBDatabase:        getEnv("DB_DATABASE", "domain_monitor"),
		DBUsername:        getEnv("DB_USERNAME", "root"),
		DBPassword:        getEnv("DB_PASSWORD", ""),
		DBMaxOpenConns:    getEnvAsInt("DB_MAX_OPEN_CONNS", 25),
		DBMaxIdleConns:    getEnvAsInt("DB_MAX_IDLE_CONNS", 10),
		DBConnMaxLifetime: getEnvAsDuration("DB_CONN_MAX_LIFETIME", 5*time.Minute),

		RedisAddr:     getEnv("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword: getEnv("REDIS_PASSWORD", ""),
		RedisDB:       getEnvAsInt("REDIS_DB", 0),

		DiscordWebhookURL: getEnv("DISCORD_WEBHOOK_URL", ""),

		WorkerConcurrency:        getEnvAsInt("WORKER_CONCURRENCY", 20),
		ConfirmationDelaySeconds: getEnvAsInt("CONFIRMATION_DELAY_SECONDS", 30),

		RDAPTimeout:           getEnvAsDuration("RDAP_TIMEOUT", 10*time.Second),
		RDAPBootstrapCacheTTL: getEnvAsDuration("RDAP_BOOTSTRAP_CACHE_TTL", 24*time.Hour),
		HTTPMaxIdleConns:      getEnvAsInt("HTTP_MAX_IDLE_CONNS", 100),
		HTTPMaxIdleConnsHost:  getEnvAsInt("HTTP_MAX_IDLE_CONNS_PER_HOST", 20),
		HTTPIdleConnTimeout:   getEnvAsDuration("HTTP_IDLE_CONN_TIMEOUT", 90*time.Second),

		SchedulerInterval:  getEnvAsDuration("SCHEDULER_INTERVAL", 30*time.Second),
		SchedulerBatchSize: getEnvAsInt("SCHEDULER_BATCH_SIZE", 100),
	}

	return cfg, nil
}

func (c *Config) DSN() string {
	return fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=UTC",
		c.DBUsername,
		c.DBPassword,
		c.DBHost,
		c.DBPort,
		c.DBDatabase,
	)
}

func getEnv(key, defaultVal string) string {
	if val, exists := os.LookupEnv(key); exists && val != "" {
		return val
	}
	return defaultVal
}

func getEnvAsInt(key string, defaultVal int) int {
	valStr := getEnv(key, "")
	if val, err := strconv.Atoi(valStr); err == nil {
		return val
	}
	return defaultVal
}

func getEnvAsDuration(key string, defaultVal time.Duration) time.Duration {
	valStr := getEnv(key, "")
	if val, err := time.ParseDuration(valStr); err == nil {
		return val
	}
	return defaultVal
}
