package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/http/middleware"
	"github.com/Notifuse/notifuse/internal/storage"
)

type StorageHandler struct {
	Auth       domain.AuthService
	Workspaces domain.WorkspaceRepository
	Secret     func() ([]byte, error)
	Demo       bool
}
type fileInput struct {
	Workspace string                     `json:"workspace_id"`
	Key       string                     `json:"key"`
	Keys      []string                   `json:"keys"`
	Prefix    string                     `json:"prefix"`
	Kind      string                     `json:"content_type"`
	Settings  domain.FileManagerSettings `json:"settings"`
}

func (h StorageHandler) RegisterRoutes(mux *http.ServeMux) {
	protect := middleware.NewAuthMiddleware(h.Secret).RequireAuth()
	for _, name := range []string{"files.list", "files.presignUpload", "files.createFolder", "files.delete", "files.deleteFolder", "workspaces.testFileManager"} {
		method := "POST"
		if name == "files.list" {
			method = "GET"
		}
		mux.Handle(method+" /api/"+name, protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h.handle(w, r, name) })))
	}
}
func (h StorageHandler) handle(w http.ResponseWriter, r *http.Request, name string) {
	w.Header().Set("Cache-Control", "no-store")
	var in fileInput
	if name == "files.list" {
		q := r.URL.Query()
		in.Workspace = q.Get("workspace_id")
		in.Prefix = q.Get("prefix")
	} else if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&in) != nil {
		WriteJSONError(w, "Invalid request body", 400)
		return
	}
	if in.Workspace == "" {
		WriteJSONError(w, "workspace_id is required", 400)
		return
	}
	ctx, user, member, e := h.Auth.AuthenticateUserForWorkspace(r.Context(), in.Workspace)
	if e != nil {
		if !writeServiceError(w, e, "Workspace access denied") {
			WriteJSONError(w, "Unable to verify access", 500)
		}
		return
	}
	test := name == "workspaces.testFileManager"
	write := name != "files.list"
	if !member.FilesAllowed(write) || (test && (member.Role != "owner" || user == nil || user.Type != domain.UserTypeUser)) || (h.Demo && write) {
		WriteJSONError(w, "File access denied", 403)
		return
	}
	workspace, e := h.Workspaces.GetByID(ctx, in.Workspace)
	if e != nil {
		WriteJSONError(w, "Unable to read storage settings", 500)
		return
	}
	f := workspace.Settings.FileManager
	if test {
		if in.Settings.SecretKey == "" && in.Settings.SameAccount(f) {
			in.Settings.SecretKey = f.SecretKey
		}
		f = in.Settings
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	output, err := in.execute(ctx, name, f)
	var invalid domain.ValidationError
	switch {
	case err == nil:
		writeJSON(w, 200, output)
	case errors.As(err, &invalid):
		WriteJSONError(w, invalid.Message, 400)
	case errors.Is(err, storage.Incomplete):
		WriteJSONError(w, "Cannot safely delete an incomplete folder listing", 409)
	default:
		WriteJSONError(w, "Storage request failed", 502)
	}
}

func (in fileInput) execute(ctx context.Context, name string, f domain.FileManagerSettings) (any, error) {
	bucket, err := storage.Open(f)
	if err != nil {
		return nil, err
	}
	switch name {
	case "files.list":
		return bucket.List(ctx, in.Prefix)
	case "files.createFolder":
		status, e := bucket.Folder(ctx, in.Key)
		return map[string]string{"status": status}, e
	case "files.presignUpload":
		return bucket.Upload(ctx, in.Key, in.Kind)
	case "files.delete":
		return bucket.Delete(ctx, in.Keys)
	case "files.deleteFolder":
		return bucket.DeleteFolder(ctx, in.Prefix)
	case "workspaces.testFileManager":
		return map[string]bool{"success": true}, bucket.Test(ctx)
	}
	return nil, domain.NewValidationError("Unknown file operation")
}
