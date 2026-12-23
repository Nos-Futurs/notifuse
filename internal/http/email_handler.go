package http

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/http/middleware"
	"github.com/Notifuse/notifuse/pkg/botdetection"
	"github.com/Notifuse/notifuse/pkg/crypto"
	"github.com/Notifuse/notifuse/pkg/logger"
)

// Encode the transparent pixel once with the standard library, including
// a complete compressed stream and valid chunk checksums.
var trackingPixel = func() []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		panic(err)
	}
	return buf.Bytes()
}()

// EmailHandler handles HTTP requests for email operations
type EmailHandler struct {
	workspaces   domain.WorkspaceRepository
	apiEndpoint  string
	emailService domain.EmailServiceInterface
	getJWTSecret func() ([]byte, error)
	logger       logger.Logger
	secretKey    string
}

// NewEmailHandler creates a new email handler
func NewEmailHandler(
	emailService domain.EmailServiceInterface,
	getJWTSecret func() ([]byte, error),
	logger logger.Logger,
	secretKey string,
) *EmailHandler {
	return &EmailHandler{
		emailService: emailService,
		getJWTSecret: getJWTSecret,
		logger:       logger,
		secretKey:    secretKey,
	}
}

// RegisterRoutes registers all workspace RPC-style routes with authentication middleware
func (h *EmailHandler) RegisterRoutes(mux *http.ServeMux) {
	// Create auth middleware
	authMiddleware := middleware.NewAuthMiddleware(h.getJWTSecret)
	requireAuth := authMiddleware.RequireAuth()

	// New encrypted tracking endpoints
	mux.Handle("/t/", http.HandlerFunc(h.handleEncryptedOpen))
	mux.Handle("/r/", http.HandlerFunc(h.handleEncryptedClick))

	// Legacy tracking endpoints (backward compat for already-sent emails)
	mux.Handle("/visit", http.HandlerFunc(h.handleClickRedirection))
	mux.Handle("/opens", http.HandlerFunc(h.handleOpens))

	mux.Handle("/api/email.testProvider", requireAuth(http.HandlerFunc(h.handleTestEmailProvider)))
}

// Add the handler for testEmailProvider
func (h *EmailHandler) handleTestEmailProvider(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		WriteJSONError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req domain.TestEmailProviderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteJSONError(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.To == "" {
		WriteJSONError(w, "Missing recipient email (to)", http.StatusBadRequest)
		return
	}

	if req.WorkspaceID == "" {
		WriteJSONError(w, "Missing workspace ID", http.StatusBadRequest)
		return
	}

	err := h.emailService.TestEmailProvider(r.Context(), req.WorkspaceID, req.IntegrationID, req.Provider, req.To)
	// A denial is answered with the status, not folded into the success payload:
	// the provider was never contacted, so reporting it as a failed test would
	// point the caller at their credentials instead of their permissions.
	if err != nil && writeServiceError(w, err, "You do not have access to this workspace") {
		return
	}
	resp := domain.TestEmailProviderResponse{Success: err == nil}
	if err != nil {
		resp.Error = err.Error()
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *EmailHandler) handleClickRedirection(w http.ResponseWriter, r *http.Request) {
	// Get the message id (mid) and workspace id (wid) from the query parameters
	messageID := r.URL.Query().Get("mid")
	workspaceID := r.URL.Query().Get("wid")
	redirectTo := r.URL.Query().Get("url")

	// Check if URL is provided, show error if missing
	if redirectTo == "" {
		http.Error(w, "Missing redirect URL", http.StatusBadRequest)
		return
	}

	// redirect to the url if mid and wid are present
	if messageID == "" || workspaceID == "" {
		h.followLink(w, r, redirectTo, false, nil)
		return
	}

	// Bot detection: check time and user agent before recording
	shouldRecord := true
	userAgent := r.Header.Get("User-Agent")

	// Check if bot based on user agent
	if botdetection.IsBotUserAgent(userAgent) {
		shouldRecord = false
		h.logger.WithField("user_agent", userAgent).Debug("Bot detected by user agent - not recording click")
	}

	// Check if click is too fast (< 7 seconds) using timestamp from URL
	if shouldRecord {
		tsParam := r.URL.Query().Get("ts")
		if tsParam != "" {
			sentTimestamp, err := strconv.ParseInt(tsParam, 10, 64)
			if err == nil {
				sentAt := time.Unix(sentTimestamp, 0)
				timeSinceSent := time.Since(sentAt)
				if timeSinceSent < 7*time.Second {
					shouldRecord = false
					h.logger.WithFields(map[string]interface{}{
						"time_since_sent": timeSinceSent.Seconds(),
						"message_id":      messageID,
					}).Debug("Click too fast - not recording (likely bot)")
				}
			}
		}
	}

	// Record click only if it passes bot detection.
	// The legacy /visit URL comes from forgeable query params, so the clicked
	// URL is never recorded per-link (aggregate-only).
	if shouldRecord {
		_ = h.emailService.VisitLink(r.Context(), messageID, workspaceID, "", r.Host)
	}

	// Always redirect regardless of whether we recorded
	h.followLink(w, r, redirectTo, false, nil)
}

func (h *EmailHandler) handleOpens(w http.ResponseWriter, r *http.Request) {
	// Get the message id (mid) and workspace id (wid) from the query parameters
	messageID := r.URL.Query().Get("mid")
	workspaceID := r.URL.Query().Get("wid")

	// Check if URL is provided, show error if missing
	if messageID == "" || workspaceID == "" {
		http.Error(w, "Missing message ID or workspace ID", http.StatusBadRequest)
		return
	}

	// Bot detection: check time and user agent before recording
	shouldRecord := true
	userAgent := r.Header.Get("User-Agent")

	// Check if bot based on user agent
	if botdetection.IsBotUserAgent(userAgent) {
		shouldRecord = false
		h.logger.WithField("user_agent", userAgent).Debug("Bot detected by user agent - not recording open")
	}

	// Check if open is too fast (< 7 seconds) using timestamp from URL
	if shouldRecord {
		tsParam := r.URL.Query().Get("ts")
		if tsParam != "" {
			sentTimestamp, err := strconv.ParseInt(tsParam, 10, 64)
			if err == nil {
				sentAt := time.Unix(sentTimestamp, 0)
				timeSinceSent := time.Since(sentAt)
				if timeSinceSent < 7*time.Second {
					shouldRecord = false
					h.logger.WithFields(map[string]interface{}{
						"time_since_sent": timeSinceSent.Seconds(),
						"message_id":      messageID,
					}).Debug("Open too fast - not recording (likely bot)")
				}
			}
		}
	}

	// Record open only if it passes bot detection
	if shouldRecord {
		_ = h.emailService.OpenEmail(r.Context(), messageID, workspaceID)
	}

	// Always return pixel regardless of whether we recorded
	writeTrackingPixel(w)
}

// writeTrackingPixel writes the padded tracking pixel PNG with cache-prevention headers.
func writeTrackingPixel(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(trackingPixel)
}

// handleEncryptedOpen handles open tracking via encrypted path tokens: GET /t/{token}
func (h *EmailHandler) handleEncryptedOpen(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimPrefix(r.URL.Path, "/t/")
	if token == "" {
		writeTrackingPixel(w)
		return
	}

	decrypted, err := crypto.DecryptTrackingToken(token)
	if err != nil {
		// Invalid token — return pixel silently, don't leak errors
		writeTrackingPixel(w)
		return
	}

	parts := strings.SplitN(decrypted, "\n", 3)
	if len(parts) != 3 {
		writeTrackingPixel(w)
		return
	}

	messageID := parts[0]
	workspaceID := parts[1]
	tsParam, _, _ := strings.Cut(parts[2], ".")

	// Bot detection: check user agent
	shouldRecord := true
	userAgent := r.Header.Get("User-Agent")

	if botdetection.IsBotUserAgent(userAgent) {
		shouldRecord = false
		h.logger.WithField("user_agent", userAgent).Debug("Bot detected by user agent - not recording open")
	}

	// Check if open is too fast (< 7 seconds)
	if shouldRecord && tsParam != "" {
		sentTimestamp, err := strconv.ParseInt(tsParam, 10, 64)
		if err == nil {
			timeSinceSent := time.Since(time.Unix(sentTimestamp, 0))
			if timeSinceSent < 7*time.Second {
				shouldRecord = false
				h.logger.WithFields(map[string]interface{}{
					"time_since_sent": timeSinceSent.Seconds(),
					"message_id":      messageID,
				}).Debug("Open too fast - not recording (likely bot)")
			}
		}
	}

	if shouldRecord {
		_ = h.emailService.OpenEmail(r.Context(), messageID, workspaceID)
	}

	writeTrackingPixel(w)
}

// handleEncryptedClick handles click tracking via encrypted path tokens: GET /r/{token}
func (h *EmailHandler) handleEncryptedClick(w http.ResponseWriter, r *http.Request) {
	token, proof, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/r/"), ".")
	if token == "" {
		http.Error(w, "Missing token", http.StatusBadRequest)
		return
	}

	decrypted, err := crypto.DecryptTrackingToken(token)
	if err != nil {
		http.Error(w, "Invalid token", http.StatusBadRequest)
		return
	}

	parts := strings.SplitN(decrypted, "\n", 4)
	if len(parts) != 4 {
		http.Error(w, "Invalid token format", http.StatusBadRequest)
		return
	}

	messageID := parts[0]
	workspaceID := parts[1]
	tsParam, _, _ := strings.Cut(parts[2], ".")
	redirectTo := parts[3]

	if redirectTo == "" {
		http.Error(w, "Missing redirect URL", http.StatusBadRequest)
		return
	}

	// Bot detection: check user agent
	shouldRecord := true
	userAgent := r.Header.Get("User-Agent")

	if botdetection.IsBotUserAgent(userAgent) {
		shouldRecord = false
		h.logger.WithField("user_agent", userAgent).Debug("Bot detected by user agent - not recording click")
	}

	// Check if click is too fast (< 7 seconds)
	if shouldRecord && tsParam != "" {
		sentTimestamp, err := strconv.ParseInt(tsParam, 10, 64)
		if err == nil {
			timeSinceSent := time.Since(time.Unix(sentTimestamp, 0))
			if timeSinceSent < 7*time.Second {
				shouldRecord = false
				h.logger.WithFields(map[string]interface{}{
					"time_since_sent": timeSinceSent.Seconds(),
					"message_id":      messageID,
				}).Debug("Click too fast - not recording (likely bot)")
			}
		}
	}

	var workspace *domain.Workspace
	if h.workspaces != nil && workspaceID != "" {
		workspace, _ = h.workspaces.GetByID(r.Context(), workspaceID)
	}
	verified := false
	if workspace != nil {
		if strings.Contains(r.URL.Path, ".") {
			verified = crypto.ValidClick(workspace.Settings.SecretKey, token, proof)
		} else {
			verified = crypto.VerifyDeliveredLink(workspace.Settings.SecretKey, "r", parts)
		}
	}
	if shouldRecord {
		ctx := r.Context()
		if verified {
			ctx = domain.VerifiedClick(ctx)
		}
		_ = h.emailService.VisitLink(ctx, messageID, workspaceID, h.reportableLink(r, workspace, redirectTo), r.Host)
	}
	h.followLink(w, r, redirectTo, verified, workspace)
}
