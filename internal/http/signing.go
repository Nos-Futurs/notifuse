package http

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/http/middleware"
	"github.com/Notifuse/notifuse/internal/signing"
	"github.com/lib/pq"
)

type SigningHandler struct {
	Keys   signing.Manager
	Auth   domain.AuthService
	Secret func() ([]byte, error)
	Demo   bool
}

func (h SigningHandler) RegisterRoutes(mux *http.ServeMux) {
	protect := middleware.NewAuthMiddleware(h.Secret).RequireAuth()
	for _, op := range []string{"listDKIMDomains", "createDKIMDomain", "verifyDKIMDomain", "regenerateDKIMKey", "deleteDKIMDomain"} {
		method := "POST"
		if op == "listDKIMDomains" {
			method = "GET"
		}
		mux.Handle(method+" /api/workspaces."+op, protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			if err := h.handle(w, r, op); err != nil {
				var pg *pq.Error
				switch {
				case errors.Is(err, sql.ErrNoRows):
					WriteJSONError(w, "Unknown signing domain", 404)
				case errors.As(err, &pg) && pg.Code == "23505":
					WriteJSONError(w, "Domain already configured", 409)
				default:
					WriteJSONError(w, "Could not update signing domains", 500)
				}
			}
		})))
	}
}
func (h SigningHandler) handle(w http.ResponseWriter, r *http.Request, op string) error {
	var input struct {
		ID     string `json:"workspace_id"`
		Domain string `json:"domain"`
	}
	if r.Method == "GET" {
		input.ID = r.URL.Query().Get("workspace_id")
	} else if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input) != nil {
		WriteJSONError(w, "Invalid request", 400)
		return nil
	}
	if input.ID == "" {
		WriteJSONError(w, "Missing workspace", 400)
		return nil
	}
	ctx, user, member, err := h.Auth.AuthenticateUserForWorkspace(r.Context(), input.ID)
	if err != nil {
		if !writeServiceError(w, err, "Workspace access denied") {
			WriteJSONError(w, "Could not verify access", 500)
		}
		return nil
	}
	if user == nil || user.Type != domain.UserTypeUser || member == nil || member.Role != "owner" || (h.Demo && r.Method != "GET") {
		WriteJSONError(w, "Workspace owner required", 403)
		return nil
	}
	if op == "listDKIMDomains" {
		list, err := h.Keys.List(ctx, input.ID)
		if err != nil {
			return err
		}
		writeJSON(w, 200, map[string]any{"domains": list})
		return nil
	}
	name, err := signing.Normalize(input.Domain)
	if err != nil {
		WriteJSONError(w, "Invalid signing domain", 400)
		return nil
	}
	if op == "createDKIMDomain" || op == "regenerateDKIMKey" {
		rotate := op == "regenerateDKIMKey"
		d, err := h.Keys.Create(ctx, input.ID, name, rotate)
		if err != nil {
			return err
		}
		code := 201
		if rotate {
			code = 200
		}
		writeJSON(w, code, map[string]any{"domain": d})
		return nil
	}
	db, err := h.Keys.Workspaces.GetConnection(ctx, input.ID)
	if err != nil {
		return err
	}
	if op == "deleteDKIMDomain" {
		res, err := db.ExecContext(ctx, "DELETE FROM smtp_signing_domains WHERE domain=$1", name)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return sql.ErrNoRows
		}
		writeJSON(w, 200, map[string]bool{"success": true})
		return nil
	}
	match, err := h.Keys.Check(ctx, db, name, true)
	if errors.Is(err, sql.ErrNoRows) {
		return err
	}
	result := "mismatch"
	if err != nil {
		result = "dns_error"
	} else if match {
		result = "ok"
	}
	list, err := h.Keys.List(ctx, input.ID)
	if err != nil {
		return err
	}
	for _, d := range list {
		if d.Name == name {
			writeJSON(w, 200, map[string]any{"domain": d, "check": map[string]string{"result": result}})
			return nil
		}
	}
	return sql.ErrNoRows
}
