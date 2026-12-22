package http

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/lib/pq"
	"io"
	"net/http"
	"time"

	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/http/middleware"
	"github.com/Notifuse/notifuse/pkg/analytics"
	"github.com/Notifuse/notifuse/pkg/logger"
)

// AnalyticsHandler handles HTTP requests related to analytics
type AnalyticsHandler struct {
	service      domain.AnalyticsService
	logger       logger.Logger
	getJWTSecret func() ([]byte, error)
}

// NewAnalyticsHandler creates a new analytics handler
func NewAnalyticsHandler(
	service domain.AnalyticsService,
	getJWTSecret func() ([]byte, error),
	logger logger.Logger,
) *AnalyticsHandler {
	return &AnalyticsHandler{
		service:      service,
		logger:       logger,
		getJWTSecret: getJWTSecret,
	}
}

// RegisterRoutes registers the analytics-related routes
func (h *AnalyticsHandler) RegisterRoutes(mux *http.ServeMux) {
	// Create auth middleware
	authMiddleware := middleware.NewAuthMiddleware(h.getJWTSecret)
	requireAuth := authMiddleware.RequireAuth()

	// Register RPC-style endpoints with dot notation
	mux.Handle("/api/analytics.query", requireAuth(http.HandlerFunc(h.handleQuery)))
	mux.Handle("/api/analytics.schemas", requireAuth(http.HandlerFunc(h.handleGetSchemas)))
}

// AnalyticsQueryRequest represents the request payload for analytics queries
type AnalyticsQueryRequest struct {
	WorkspaceID string          `json:"workspace_id"`
	Query       analytics.Query `json:"query"`
}

// AnalyticsSchemasRequest represents the request payload for getting schemas
type AnalyticsSchemasRequest struct {
	WorkspaceID string `json:"workspace_id"`
}

// handleQuery handles analytics query requests
func (h *AnalyticsHandler) handleQuery(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.writeErrorResponse(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req AnalyticsQueryRequest
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		h.writeErrorResponse(w, http.StatusRequestEntityTooLarge, "Query body exceeds 1 MiB")
		return
	}
	if err != nil || json.Unmarshal(body, &req) != nil {
		h.writeErrorResponse(w, http.StatusBadRequest, "Invalid request payload")
		return
	}

	// Validate required fields
	if req.WorkspaceID == "" {
		h.writeErrorResponse(w, http.StatusBadRequest, "workspace_id is required")
		return
	}

	// Execute the query
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	response, err := h.service.Query(ctx, req.WorkspaceID, req.Query)
	if err != nil {
		h.logger.WithField("workspace_id", req.WorkspaceID).WithField("error", err.Error()).Error("Analytics query failed")
		if writeServiceError(w, err, "You do not have access to this workspace") {
			return
		}
		var invalid *analytics.InputError
		var dbErr *pq.Error
		switch {
		case errors.As(err, &invalid):
			h.writeErrorResponse(w, 400, invalid.Error())
		case errors.Is(ctx.Err(), context.DeadlineExceeded), errors.Is(err, context.DeadlineExceeded):
			h.writeErrorResponse(w, 504, "Query timed out. Narrow the date range or add filters.")
		case errors.As(err, &dbErr) && (dbErr.Code.Class() == "22" || dbErr.Code == "42883"):
			h.writeErrorResponse(w, 400, "Check the filter operators and values against the dimension types.")
		default:
			h.writeErrorResponse(w, 500, "Query failed")
		}
		return
	}

	// Return the response
	h.writeJSONResponse(w, http.StatusOK, response)
}

// handleGetSchemas handles requests to get available analytics schemas
func (h *AnalyticsHandler) handleGetSchemas(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		h.writeErrorResponse(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var req AnalyticsSchemasRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.logger.WithField("error", err.Error()).Error("Failed to decode analytics schemas request")
		h.writeErrorResponse(w, http.StatusBadRequest, "Invalid request payload")
		return
	}

	// Validate required fields
	if req.WorkspaceID == "" {
		h.writeErrorResponse(w, http.StatusBadRequest, "workspace_id is required")
		return
	}

	// Get schemas
	schemas, err := h.service.GetSchemas(r.Context(), req.WorkspaceID)
	if err != nil {
		h.logger.WithField("workspace_id", req.WorkspaceID).WithField("error", err.Error()).Error("Failed to get analytics schemas")
		if writeServiceError(w, err, "You do not have access to this workspace") {
			return
		}
		h.writeErrorResponse(w, http.StatusInternalServerError, "Failed to get schemas")
		return
	}

	// Return the schemas
	h.writeJSONResponse(w, http.StatusOK, map[string]interface{}{
		"schemas": schemas,
	})
}

// writeJSONResponse writes a JSON response
func (h *AnalyticsHandler) writeJSONResponse(w http.ResponseWriter, statusCode int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	if err := json.NewEncoder(w).Encode(data); err != nil {
		h.logger.WithField("error", err.Error()).Error("Failed to encode JSON response")
	}
}

// writeErrorResponse writes an error response
func (h *AnalyticsHandler) writeErrorResponse(w http.ResponseWriter, statusCode int, message string) {
	h.writeJSONResponse(w, statusCode, map[string]interface{}{
		"error":   true,
		"message": message,
	})
}
