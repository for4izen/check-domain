package main

import (
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"domain-monitor/internal/config"
	"domain-monitor/internal/discord"
	"domain-monitor/internal/lock"
	"domain-monitor/internal/logging"
	"domain-monitor/internal/providers"
	"domain-monitor/internal/queue"
	"domain-monitor/internal/ratelimit"
	"domain-monitor/internal/rdap"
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

	logging.Info("starting domain-worker...", logging.Fields{
		"concurrency": cfg.WorkerConcurrency,
		"env":         cfg.AppEnv,
	})

	// Initialize MySQL Connection Pool
	db, err := mysql.NewDB(cfg)
	if err != nil {
		logging.Error("failed to connect to MySQL", logging.Fields{"error": err.Error()})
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

	// Setup HTTP client with connection pooling
	httpTransport := &http.Transport{
		MaxIdleConns:        cfg.HTTPMaxIdleConns,
		MaxIdleConnsPerHost: cfg.HTTPMaxIdleConnsHost,
		IdleConnTimeout:     cfg.HTTPIdleConnTimeout,
	}
	httpClient := &http.Client{
		Transport: httpTransport,
		Timeout:   cfg.RDAPTimeout,
	}

	// Setup Rate Limiter & Distributed Locker
	rateLimiter := ratelimit.NewRateLimiter(redisClient)
	locker := lock.NewRedisLocker(redisClient)

	// Setup Providers
	bootstrapResolver := rdap.NewBootstrapResolver(redisClient, httpClient)
	rdapProvider := rdap.NewRDAPProvider(bootstrapResolver, httpClient, rateLimiter)
	registroBRProvider := providers.NewRegistroBRProvider(httpClient, rateLimiter)
	providerManager := providers.NewProviderManager(registroBRProvider, rdapProvider)

	// Setup Repositories & Discord Notifier
	domainRepo := mysql.NewDomainRepository(db)
	notifRepo := mysql.NewNotificationRepository(db)
	discordClient := discord.NewClient(httpClient)
	notifier := discord.NewNotifier(discordClient, cfg.DiscordWebhookURL, notifRepo)

	// Setup Task Handler
	taskHandler := queue.NewTaskHandler(
		domainRepo,
		providerManager,
		locker,
		notifier,
		asynqClient,
		cfg.ConfirmationDelaySeconds,
	)

	// Setup Asynq Server
	srv := asynq.NewServer(
		asynq.RedisClientOpt{
			Addr:     cfg.RedisAddr,
			Password: cfg.RedisPassword,
			DB:       cfg.RedisDB,
		},
		asynq.Config{
			Concurrency: cfg.WorkerConcurrency,
			Queues: map[string]int{
				"critical": 6,
				"default":  3,
				"low":      1,
			},
			RetryDelayFunc: func(n int, e error, t *asynq.Task) time.Duration {
				// Exponential backoff: 30s, 2m, 10m
				switch n {
				case 1:
					return 30 * time.Second
				case 2:
					return 2 * time.Minute
				default:
					return 10 * time.Minute
				}
			},
		},
	)

	mux := asynq.NewServeMux()
	mux.HandleFunc(queue.TypeCheckDomain, taskHandler.HandleCheckDomain)
	mux.HandleFunc(queue.TypeConfirmAvailability, taskHandler.HandleConfirmAvailability)

	// Graceful Shutdown Channel
	shutdownChan := make(chan os.Signal, 1)
	signal.Notify(shutdownChan, os.Interrupt, syscall.SIGTERM, syscall.SIGINT)

	go func() {
		if err := srv.Run(mux); err != nil {
			logging.Error("asynq server error", logging.Fields{"error": err.Error()})
		}
	}()

	sig := <-shutdownChan
	logging.Info("received shutdown signal, shutting down worker...", logging.Fields{"signal": sig.String()})

	srv.Shutdown()
	logging.Info("domain-worker stopped cleanly")
}
