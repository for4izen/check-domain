package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"domain-monitor/internal/config"
	"domain-monitor/internal/logging"
	"domain-monitor/internal/scheduler"
	"domain-monitor/internal/storage/mysql"
	"github.com/hibiken/asynq"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}

	logger := logging.New(os.Stdout, logging.ParseLevel(cfg.LogLevel), "json")
	logging.SetDefault(logger)

	logging.Info("starting domain-scheduler...", logging.Fields{
		"interval":   cfg.SchedulerInterval.String(),
		"batch_size": cfg.SchedulerBatchSize,
		"env":        cfg.AppEnv,
	})

	// Initialize MySQL Connection Pool
	db, err := mysql.NewDB(cfg)
	if err != nil {
		logging.Error("failed to connect to MySQL", logging.Fields{"error": err.Error()})
		os.Exit(1)
	}
	defer db.Close()

	// Initialize Asynq Client
	asynqClient := asynq.NewClient(asynq.RedisClientOpt{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})
	defer asynqClient.Close()

	// Setup Domain Repository & Scheduler
	domainRepo := mysql.NewDomainRepository(db)
	sched := scheduler.NewScheduler(domainRepo, asynqClient, cfg.SchedulerInterval, cfg.SchedulerBatchSize)

	// Context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	shutdownChan := make(chan os.Signal, 1)
	signal.Notify(shutdownChan, os.Interrupt, syscall.SIGTERM, syscall.SIGINT)

	go func() {
		sched.Start(ctx)
	}()

	sig := <-shutdownChan
	logging.Info("received shutdown signal, stopping scheduler...", logging.Fields{"signal": sig.String()})
	cancel()

	logging.Info("domain-scheduler stopped cleanly")
}
