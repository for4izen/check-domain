package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"domain-monitor/internal/api"
	"domain-monitor/internal/config"
	"domain-monitor/internal/discord"
	"domain-monitor/internal/domain"
	"domain-monitor/internal/logging"
	"domain-monitor/internal/storage/mysql"
	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}

	logger := logging.New(os.Stdout, logging.ParseLevel(cfg.LogLevel), "json")
	logging.SetDefault(logger)

	logging.Info("starting domain-api server...", logging.Fields{"port": cfg.AppPort, "env": cfg.AppEnv})

	// Initialize MySQL Connection Pool
	db, err := mysql.NewDB(cfg)
	if err != nil {
		logging.Error("failed to connect to MySQL database", logging.Fields{"error": err.Error()})
		os.Exit(1)
	}
	defer db.Close()

	// Initialize Redis Client
	redisClient := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})
	defer redisClient.Close()

	// Initialize Asynq Client
	asynqClient := asynq.NewClient(asynq.RedisClientOpt{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})
	defer asynqClient.Close()

	// Repositories & Services
	domainRepo := mysql.NewDomainRepository(db)
	checkRepo := mysql.NewCheckRepository(db)
	eventRepo := mysql.NewEventRepository(db)
	domainService := domain.NewDomainService(domainRepo, checkRepo, eventRepo)

	// Discord Client
	httpClient := &http.Client{
		Timeout: 10 * time.Second,
	}
	discordClient := discord.NewClient(httpClient)

	// HTTP Handlers
	domainHandler := api.NewDomainHandler(domainService, asynqClient)
	dashboardHandler := api.NewDashboardHandler(domainService)
	healthHandler := api.NewHealthHandler(db, redisClient)
	settingsHandler := api.NewSettingsHandler(discordClient, cfg.DiscordWebhookURL)

	router := api.NewRouter(domainHandler, dashboardHandler, healthHandler, settingsHandler)

	server := &http.Server{
		Addr:         ":" + cfg.AppPort,
		Handler:      router.BuildHandler(),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Server shutdown channel
	shutdownChan := make(chan os.Signal, 1)
	signal.Notify(shutdownChan, os.Interrupt, syscall.SIGTERM, syscall.SIGINT)

	go func() {
		logging.Info("HTTP server listening", logging.Fields{"addr": server.Addr})
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logging.Error("HTTP server failed", logging.Fields{"error": err.Error()})
			os.Exit(1)
		}
	}()

	// Wait for termination signal
	sig := <-shutdownChan
	logging.Info("received shutdown signal, shutting down gracefully...", logging.Fields{"signal": sig.String()})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		logging.Error("HTTP server shutdown error", logging.Fields{"error": err.Error()})
	}

	logging.Info("domain-api server stopped cleanly")
}
