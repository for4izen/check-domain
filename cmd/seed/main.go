package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"domain-monitor/internal/config"
	"domain-monitor/internal/domain"
	"domain-monitor/internal/logging"
	"domain-monitor/internal/queue"
	"domain-monitor/internal/storage/mysql"
	"github.com/hibiken/asynq"
	_ "github.com/go-sql-driver/mysql"
)

var seedDomains = []struct {
	Domain      string
	MonitorType domain.MonitorType
	Priority    domain.DomainPriority
}{
	{Domain: "e-tweaks.pro", MonitorType: domain.MonitorWanted, Priority: domain.PriorityHigh},
	{Domain: "e-bio.pro", MonitorType: domain.MonitorWanted, Priority: domain.PriorityNormal},
	{Domain: "e-coins.pro", MonitorType: domain.MonitorWanted, Priority: domain.PriorityHigh},
	{Domain: "e-league.pro", MonitorType: domain.MonitorWanted, Priority: domain.PriorityNormal},
	{Domain: "e-hub.pro", MonitorType: domain.MonitorWanted, Priority: domain.PriorityNormal},
	{Domain: "elitehub.pro", MonitorType: domain.MonitorWanted, Priority: domain.PriorityCritical},
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}

	logger := logging.New(os.Stdout, logging.ParseLevel(cfg.LogLevel), "json")
	logging.SetDefault(logger)

	logging.Info("connecting to database for seeding...")

	db, err := mysql.NewDB(cfg)
	if err != nil {
		logging.Error("failed to connect to MySQL", logging.Fields{"error": err.Error()})
		os.Exit(1)
	}
	defer db.Close()

	// Initialize Asynq Client to enqueue initial checks if Redis is running
	asynqClient := asynq.NewClient(asynq.RedisClientOpt{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})
	defer asynqClient.Close()

	domainRepo := mysql.NewDomainRepository(db)
	checkRepo := mysql.NewCheckRepository(db)
	eventRepo := mysql.NewEventRepository(db)
	service := domain.NewDomainService(domainRepo, checkRepo, eventRepo)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	createdCount := 0
	skippedCount := 0

	for _, item := range seedDomains {
		d, err := service.Create(ctx, item.Domain, item.MonitorType, item.Priority, nil)
		if err != nil {
			if err == domain.ErrDomainDuplicate {
				logging.Info("domain already exists, skipping", logging.Fields{"domain": item.Domain})
				skippedCount++
				continue
			}
			logging.Error("failed to seed domain", logging.Fields{"domain": item.Domain, "error": err.Error()})
			continue
		}

		createdCount++
		logging.Info("domain seeded successfully", logging.Fields{
			"id":           d.ID,
			"domain":       d.Domain,
			"monitor_type": d.MonitorType,
			"priority":     d.Priority,
		})

		// Enqueue check immediately
		task, err := queue.NewCheckDomainTask(d.ID, d.Domain, d.TLD, true)
		if err == nil {
			_, _ = asynqClient.EnqueueContext(ctx, task)
		}
	}

	logging.Info("seeding completed!", logging.Fields{
		"created": createdCount,
		"skipped": skippedCount,
		"total":   len(seedDomains),
	})
}
