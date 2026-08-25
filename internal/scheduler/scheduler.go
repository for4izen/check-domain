package scheduler

import (
	"context"
	"time"

	"domain-monitor/internal/domain"
	"domain-monitor/internal/logging"
	"domain-monitor/internal/queue"
	"github.com/hibiken/asynq"
)

type Scheduler struct {
	repo        domain.DomainRepository
	asynqClient *asynq.Client
	interval    time.Duration
	batchSize   int
}

func NewScheduler(repo domain.DomainRepository, asynqClient *asynq.Client, interval time.Duration, batchSize int) *Scheduler {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	if batchSize <= 0 {
		batchSize = 100
	}
	return &Scheduler{
		repo:        repo,
		asynqClient: asynqClient,
		interval:    interval,
		batchSize:   batchSize,
	}
}

// Start runs the periodic scheduling loop until context is canceled
func (s *Scheduler) Start(ctx context.Context) {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	logging.Info("domain scheduler started", logging.Fields{
		"interval":   s.interval.String(),
		"batch_size": s.batchSize,
	})

	// Run once immediately on start
	s.dispatchDueChecks(ctx)

	for {
		select {
		case <-ctx.Done():
			logging.Info("domain scheduler stopped")
			return
		case <-ticker.C:
			s.dispatchDueChecks(ctx)
		}
	}
}

func (s *Scheduler) dispatchDueChecks(ctx context.Context) {
	now := time.Now().UTC()
	domains, err := s.repo.GetDueForCheck(ctx, now, s.batchSize)
	if err != nil {
		logging.Error("scheduler query failed", logging.Fields{"error": err.Error()})
		return
	}

	if len(domains) == 0 {
		return
	}

	enqueued := 0
	for _, d := range domains {
		task, err := queue.NewCheckDomainTask(d.ID, d.Domain, d.TLD, false)
		if err != nil {
			logging.Error("failed to create check task", logging.Fields{"domain": d.Domain, "error": err.Error()})
			continue
		}

		info, err := s.asynqClient.EnqueueContext(ctx, task)
		if err != nil {
			logging.Error("failed to enqueue task to Redis", logging.Fields{"domain": d.Domain, "error": err.Error()})
			continue
		}

		enqueued++
		logging.Debug("domain enqueued for check", logging.Fields{
			"domain":   d.Domain,
			"task_id":  info.ID,
			"priority": d.Priority,
		})
	}

	logging.Info("scheduler batch enqueued", logging.Fields{
		"total_due": len(domains),
		"enqueued":  enqueued,
	})
}
