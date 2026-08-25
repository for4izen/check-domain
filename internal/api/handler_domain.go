package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"domain-monitor/internal/domain"
	"domain-monitor/internal/queue"
	"github.com/hibiken/asynq"
)

type DomainHandler struct {
	service     *domain.DomainService
	asynqClient *asynq.Client
}

func NewDomainHandler(service *domain.DomainService, asynqClient *asynq.Client) *DomainHandler {
	return &DomainHandler{
		service:     service,
		asynqClient: asynqClient,
	}
}

type CreateDomainRequest struct {
	Domain            string                `json:"domain"`
	MonitorType       domain.MonitorType    `json:"monitor_type"`
	Priority          domain.DomainPriority `json:"priority"`
	DiscordWebhookURL *string               `json:"discord_webhook_url,omitempty"`
}

type UpdateDomainRequest struct {
	MonitorType                 *domain.MonitorType    `json:"monitor_type"`
	Priority                    *domain.DomainPriority `json:"priority"`
	MonitoringEnabled           *bool                  `json:"monitoring_enabled"`
	DiscordNotificationsEnabled *bool                  `json:"discord_notifications_enabled"`
	DiscordWebhookURL           *string                `json:"discord_webhook_url"`
}

func (h *DomainHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req CreateDomainRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ErrorJSON(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	d, err := h.service.Create(r.Context(), req.Domain, req.MonitorType, req.Priority, req.DiscordWebhookURL)
	if err != nil {
		if errors.Is(err, domain.ErrDomainDuplicate) {
			ErrorJSON(w, http.StatusConflict, "Domain is already monitored")
			return
		}
		ErrorJSON(w, http.StatusBadRequest, err.Error())
		return
	}

	// Immediately enqueue first check task
	if h.asynqClient != nil {
		task, err := queue.NewCheckDomainTask(d.ID, d.Domain, d.TLD, true)
		if err == nil {
			_, _ = h.asynqClient.EnqueueContext(r.Context(), task)
		}
	}

	JSON(w, http.StatusCreated, d)
}

func (h *DomainHandler) Import(w http.ResponseWriter, r *http.Request) {
	var req domain.ImportRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ErrorJSON(w, http.StatusBadRequest, "Invalid import payload")
		return
	}

	if len(req.Domains) == 0 {
		ErrorJSON(w, http.StatusBadRequest, "Domain list cannot be empty")
		return
	}

	result, err := h.service.ImportBatch(r.Context(), req)
	if err != nil {
		ErrorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}

	JSON(w, http.StatusOK, result)
}

func (h *DomainHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))

	filter := domain.ListFilter{
		Search: q.Get("search"),
		Limit:  limit,
		Offset: offset,
	}

	if statusStr := q.Get("status"); statusStr != "" {
		st := domain.DomainStatus(strings.ToUpper(statusStr))
		filter.Status = &st
	}
	if typeStr := q.Get("monitor_type"); typeStr != "" {
		mt := domain.MonitorType(strings.ToUpper(typeStr))
		filter.MonitorType = &mt
	}
	if priorityStr := q.Get("priority"); priorityStr != "" {
		pr := domain.DomainPriority(strings.ToUpper(priorityStr))
		filter.Priority = &pr
	}
	if enabledStr := q.Get("monitoring_enabled"); enabledStr != "" {
		val := enabledStr == "true" || enabledStr == "1"
		filter.MonitoringEnabled = &val
	}

	domains, total, err := h.service.List(r.Context(), filter)
	if err != nil {
		ErrorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}

	JSON(w, http.StatusOK, map[string]interface{}{
		"total":   total,
		"limit":   filter.Limit,
		"offset":  filter.Offset,
		"domains": domains,
	})
}

func (h *DomainHandler) GetByID(w http.ResponseWriter, r *http.Request, id uint64) {
	d, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrDomainNotFound) {
			ErrorJSON(w, http.StatusNotFound, "Domain not found")
			return
		}
		ErrorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}

	JSON(w, http.StatusOK, d)
}

func (h *DomainHandler) Update(w http.ResponseWriter, r *http.Request, id uint64) {
	d, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrDomainNotFound) {
			ErrorJSON(w, http.StatusNotFound, "Domain not found")
			return
		}
		ErrorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}

	var req UpdateDomainRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		ErrorJSON(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.MonitorType != nil {
		d.MonitorType = *req.MonitorType
	}
	if req.Priority != nil {
		d.Priority = *req.Priority
	}
	if req.MonitoringEnabled != nil {
		d.MonitoringEnabled = *req.MonitoringEnabled
	}
	if req.DiscordNotificationsEnabled != nil {
		d.DiscordNotificationsEnabled = *req.DiscordNotificationsEnabled
	}
	if req.DiscordWebhookURL != nil {
		d.DiscordWebhookURL = req.DiscordWebhookURL
	}

	if err := h.service.Update(r.Context(), d); err != nil {
		ErrorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}

	JSON(w, http.StatusOK, d)
}

func (h *DomainHandler) Delete(w http.ResponseWriter, r *http.Request, id uint64) {
	if err := h.service.Delete(r.Context(), id); err != nil {
		ErrorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}

	JSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (h *DomainHandler) CheckNow(w http.ResponseWriter, r *http.Request, id uint64) {
	d, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrDomainNotFound) {
			ErrorJSON(w, http.StatusNotFound, "Domain not found")
			return
		}
		ErrorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}

	if h.asynqClient == nil {
		ErrorJSON(w, http.StatusServiceUnavailable, "Queue service not available")
		return
	}

	task, err := queue.NewCheckDomainTask(d.ID, d.Domain, d.TLD, true)
	if err != nil {
		ErrorJSON(w, http.StatusInternalServerError, "Failed to create check task")
		return
	}

	info, err := h.asynqClient.EnqueueContext(r.Context(), task)
	if err != nil {
		ErrorJSON(w, http.StatusInternalServerError, "Failed to enqueue task")
		return
	}

	JSON(w, http.StatusAccepted, map[string]interface{}{
		"queued":  true,
		"task_id": info.ID,
	})
}

func (h *DomainHandler) GetChecks(w http.ResponseWriter, r *http.Request, id uint64) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))

	checks, err := h.service.GetChecks(r.Context(), id, limit, offset)
	if err != nil {
		ErrorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}

	JSON(w, http.StatusOK, map[string]interface{}{
		"domain_id": id,
		"checks":    checks,
	})
}

func (h *DomainHandler) GetEvents(w http.ResponseWriter, r *http.Request, id uint64) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))

	events, err := h.service.GetEvents(r.Context(), id, limit, offset)
	if err != nil {
		ErrorJSON(w, http.StatusInternalServerError, err.Error())
		return
	}

	JSON(w, http.StatusOK, map[string]interface{}{
		"domain_id": id,
		"events":    events,
	})
}
