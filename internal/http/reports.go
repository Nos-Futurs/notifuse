package http

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"github.com/google/uuid"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/http/middleware"
	"github.com/Notifuse/notifuse/internal/repository"
)

type ReportHandler struct {
	Auth       domain.AuthService
	Workspaces domain.WorkspaceRepository
	Contacts   domain.ContactRepository
	Secret     func() ([]byte, error)
}

func (h ReportHandler) RegisterRoutes(mux *http.ServeMux) {
	protect := middleware.NewAuthMiddleware(h.Secret).RequireAuth()
	for _, path := range []string{"POST /api/broadcasts.estimateAudience", "GET /api/blogPosts.counts", "GET /api/templates.usage", "GET /api/webAnalytics.contactVisits", "GET /api/webAnalytics.contactSessionPages"} {
		mux.Handle(path, protect(http.HandlerFunc(h.report)))
	}
}

func (h ReportHandler) report(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	workspace := q.Get("workspace_id")
	var draft domain.CreateBroadcastRequest
	var posts domain.ListBlogPostsRequest
	var permissions []domain.PermissionResource
	template := q.Get("template_id")
	switch r.URL.Path {
	case "/api/broadcasts.estimateAudience":
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&draft); err != nil || draft.Audience.List == "" {
			WriteJSONError(w, "Provide an audience with a list", 400)
			return
		}
		workspace = draft.WorkspaceID
		permissions = []domain.PermissionResource{domain.PermissionResourceBroadcasts, domain.PermissionResourceLists}
		if len(draft.Audience.Segments) > 0 {
			permissions = append(permissions, domain.PermissionResourceSegments)
		}
	case "/api/blogPosts.counts":
		var err error
		posts, err = parseListBlogPostsParams(q)
		if err != nil {
			WriteJSONError(w, err.Error(), 400)
			return
		}
		permissions = []domain.PermissionResource{domain.PermissionResourceBlog}
	case "/api/webAnalytics.contactVisits", "/api/webAnalytics.contactSessionPages":
		permissions = []domain.PermissionResource{domain.PermissionResourceContacts, domain.PermissionResourceWebAnalytics}
	case "/api/templates.usage":
		if !utf8.ValidString(template) || strings.ContainsRune(template, 0) {
			WriteJSONError(w, "Invalid template ID", 400)
			return
		}
		permissions = []domain.PermissionResource{domain.PermissionResourceTemplates}
	}
	if workspace == "" {
		WriteJSONError(w, "workspace_id is required", 400)
		return
	}
	ctx, _, access, err := h.Auth.AuthenticateUserForWorkspace(r.Context(), workspace)
	if err != nil {
		if !writeServiceError(w, err, "Access denied") {
			WriteJSONError(w, "Could not check access", 500)
		}
		return
	}
	for _, resource := range permissions {
		if !access.HasPermission(resource, domain.PermissionTypeRead) {
			WriteJSONError(w, "Read permission required for "+string(resource), 403)
			return
		}
	}
	var result any
	if r.Method == http.MethodPost {
		var n int
		n, err = h.Contacts.CountContactsForBroadcast(ctx, workspace, draft.Audience)
		result = map[string]int{"count": n}
	} else {
		db, e := h.Workspaces.GetConnection(ctx, workspace)
		if e != nil {
			WriteJSONError(w, "Workspace unavailable", 500)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/webAnalytics.") {
			h.visits(w, r.WithContext(ctx), db, workspace)
			return
		}
		if r.URL.Path == "/api/templates.usage" {
			result, err = repository.TemplateUsage(ctx, db, access, template)
		} else {
			result, err = repository.PostCounts(ctx, db, posts)
		}
	}
	if err != nil {
		WriteJSONError(w, "Could not load report", 500)
		return
	}
	writeJSON(w, 200, result)
}

func (h ReportHandler) visits(w http.ResponseWriter, r *http.Request, db *sql.DB, workspace string) {
	q := r.URL.Query()
	email := domain.NormalizeEmail(q.Get("email"))
	bad := func() { WriteJSONError(w, "Invalid visit parameters", 400) }
	if len(email) > 254 || !strings.Contains(email, "@") || strings.ContainsAny(email, "\x00\r\n") || !utf8.ValidString(email) {
		bad()
		return
	}
	ctx := r.Context()
	ws, err := h.Workspaces.GetByID(ctx, workspace)
	if err != nil {
		WriteJSONError(w, "Workspace unavailable", 500)
		return
	}
	if ws.Settings.WebAnalytics == nil || !ws.Settings.WebAnalytics.Enabled {
		WriteJSONError(w, "Web analytics disabled", 400)
		return
	}
	var result any
	if r.URL.Path == "/api/webAnalytics.contactSessionPages" {
		date := q.Get("session_date")
		id, e := uuid.Parse(q.Get("session_id"))
		if _, d := time.Parse(time.DateOnly, date); e != nil || d != nil {
			bad()
			return
		}
		result, err = repository.ContactSession(ctx, db, email, date, id)
	} else {
		filter := q.Get("filter")
		switch filter {
		case "", "all", "email", "goal":
		default:
			bad()
			return
		}
		limit := 20
		if raw := q.Get("limit"); raw != "" {
			n, e := strconv.Atoi(raw)
			if e != nil || n < 1 || n > 50 {
				bad()
				return
			}
			limit = n
		}
		var pos *repository.VisitPosition
		if raw := q.Get("cursor"); raw != "" {
			if len(raw) > 256 {
				bad()
				return
			}
			b, e := base64.RawURLEncoding.DecodeString(raw)
			if e != nil || json.Unmarshal(b, &pos) != nil || pos == nil || pos.Created.IsZero() || pos.ID == uuid.Nil {
				bad()
				return
			}
		}
		var data map[string]any
		var next *repository.VisitPosition
		data, next, err = repository.ContactVisits(ctx, db, email, filter, limit, pos)
		if err == nil && next != nil {
			var encoded []byte
			encoded, err = json.Marshal(next)
			data["next_cursor"] = base64.RawURLEncoding.EncodeToString(encoded)
		}
		result = data
	}
	if err != nil {
		WriteJSONError(w, "Unable to load contact visits", 500)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, 200, result)
}
