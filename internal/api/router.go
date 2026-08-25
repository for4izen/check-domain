package api

import (
	"net/http"
	"strconv"
	"strings"
)

type Router struct {
	mux              *http.ServeMux
	domainHandler    *DomainHandler
	dashboardHandler *DashboardHandler
	healthHandler    *HealthHandler
	settingsHandler  *SettingsHandler
}

func NewRouter(
	domainHandler *DomainHandler,
	dashboardHandler *DashboardHandler,
	healthHandler *HealthHandler,
	settingsHandler *SettingsHandler,
) *Router {
	r := &Router{
		mux:              http.NewServeMux(),
		domainHandler:    domainHandler,
		dashboardHandler: dashboardHandler,
		healthHandler:    healthHandler,
		settingsHandler:  settingsHandler,
	}
	r.registerRoutes()
	return r
}

func (r *Router) registerRoutes() {
	// Health & readiness
	r.mux.HandleFunc("GET /health", r.healthHandler.Health)
	r.mux.HandleFunc("GET /ready", r.healthHandler.Ready)

	// Dashboard metrics
	r.mux.HandleFunc("GET /api/dashboard", r.dashboardHandler.GetStats)

	// Settings
	r.mux.HandleFunc("POST /api/settings/discord/test", r.settingsHandler.TestDiscord)

	// Domains collection
	r.mux.HandleFunc("GET /api/domains", r.domainHandler.List)
	r.mux.HandleFunc("POST /api/domains", r.domainHandler.Create)
	r.mux.HandleFunc("POST /api/domains/import", r.domainHandler.Import)

	// Specific domain routes
	r.mux.HandleFunc("/api/domains/", r.handleDomainSubRoutes)
}

func (r *Router) handleDomainSubRoutes(w http.ResponseWriter, req *http.Request) {
	// Pattern: /api/domains/{id} or /api/domains/{id}/action
	path := strings.TrimPrefix(req.URL.Path, "/api/domains/")
	parts := strings.Split(strings.Trim(path, "/"), "/")

	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, req)
		return
	}

	id, err := strconv.ParseUint(parts[0], 10, 64)
	if err != nil {
		ErrorJSON(w, http.StatusBadRequest, "Invalid domain ID")
		return
	}

	if len(parts) == 1 {
		switch req.Method {
		case http.MethodGet:
			r.domainHandler.GetByID(w, req, id)
		case http.MethodPatch, http.MethodPut:
			r.domainHandler.Update(w, req, id)
		case http.MethodDelete:
			r.domainHandler.Delete(w, req, id)
		default:
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		}
		return
	}

	// Sub-actions: /api/domains/{id}/check, /api/domains/{id}/checks, /api/domains/{id}/events
	action := parts[1]
	switch action {
	case "check":
		if req.Method == http.MethodPost {
			r.domainHandler.CheckNow(w, req, id)
		} else {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		}
	case "checks":
		if req.Method == http.MethodGet {
			r.domainHandler.GetChecks(w, req, id)
		} else {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		}
	case "events":
		if req.Method == http.MethodGet {
			r.domainHandler.GetEvents(w, req, id)
		} else {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		}
	default:
		http.NotFound(w, req)
	}
}

// BuildHandler wraps mux with CORS, logging, panic recovery, and body limits
func (r *Router) BuildHandler() http.Handler {
	var handler http.Handler = r.mux
	handler = LimitBodySize(2 * 1024 * 1024)(handler) // 2MB max request body
	handler = RequestLogger(handler)
	handler = Recoverer(handler)
	handler = CORS(handler)
	return handler
}
