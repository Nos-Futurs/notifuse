package http

import (
	"encoding/json"
	"net/http"
	"strings"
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
	for _, path := range []string{"POST /api/broadcasts.estimateAudience", "GET /api/blogPosts.counts", "GET /api/templates.usage"} {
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
