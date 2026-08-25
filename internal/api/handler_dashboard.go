package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	"domain-monitor/internal/discord"
	"domain-monitor/internal/domain"
	"github.com/redis/go-redis/v9"
)

type DashboardHandler struct {
	service *domain.DomainService
}

func NewDashboardHandler(service *domain.DomainService) *DashboardHandler {
	return &DashboardHandler{service: service}
}

func (h *DashboardHandler) GetStats(w http.ResponseWriter, r *http.Request) {
	stats, err := h.service.GetDashboardStats(r.Context())
	if err != nil {
		ErrorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}

	JSON(w, http.StatusOK, stats)
}

type HealthHandler struct {
	db          *sql.DB
	redisClient *redis.Client
}

func NewHealthHandler(db *sql.DB, redisClient *redis.Client) *HealthHandler {
	return &HealthHandler{
		db:          db,
		redisClient: redisClient,
	}
}

func (h *HealthHandler) Health(w http.ResponseWriter, r *http.Request) {
	JSON(w, http.StatusOK, map[string]string{
		"status": "ok",
		"time":   time.Now().UTC().Format(time.RFC3339),
	})
}

func (h *HealthHandler) Ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	mysqlStatus := "ok"
	if err := h.db.PingContext(ctx); err != nil {
		mysqlStatus = "error: " + err.Error()
	}

	redisStatus := "ok"
	if h.redisClient != nil {
		if err := h.redisClient.Ping(ctx).Err(); err != nil {
			redisStatus = "error: " + err.Error()
		}
	}

	isHealthy := mysqlStatus == "ok" && redisStatus == "ok"
	statusCode := http.StatusOK
	if !isHealthy {
		statusCode = http.StatusServiceUnavailable
	}

	JSON(w, statusCode, map[string]string{
		"status": func() string {
			if isHealthy {
				return "ok"
			}
			return "degraded"
		}(),
		"mysql": mysqlStatus,
		"redis": redisStatus,
	})
}

type SettingsHandler struct {
	discordClient    *discord.Client
	globalWebhookURL string
}

func NewSettingsHandler(discordClient *discord.Client, globalWebhookURL string) *SettingsHandler {
	return &SettingsHandler{
		discordClient:    discordClient,
		globalWebhookURL: globalWebhookURL,
	}
}

type TestDiscordRequest struct {
	WebhookURL string `json:"webhook_url"`
}

func (h *SettingsHandler) TestDiscord(w http.ResponseWriter, r *http.Request) {
	var req TestDiscordRequest
	_ = json.NewDecoder(r.Body).Decode(&req)

	targetURL := req.WebhookURL
	if targetURL == "" {
		targetURL = h.globalWebhookURL
	}

	if targetURL == "" {
		ErrorJSON(w, http.StatusBadRequest, "No webhook URL provided or configured")
		return
	}

	if err := h.discordClient.TestWebhook(r.Context(), targetURL); err != nil {
		ErrorJSON(w, http.StatusBadRequest, "Failed to send test message: "+err.Error())
		return
	}

	JSON(w, http.StatusOK, map[string]string{
		"message": "Discord test notification sent successfully",
	})
}
