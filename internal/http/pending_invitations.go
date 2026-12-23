package http

import (
	"database/sql"
	"encoding/json"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/http/middleware"
	"github.com/google/uuid"
	"net/http"
	"time"
)

type PendingInvitations struct {
	DB    *sql.DB
	Users domain.UserServiceInterface
	Demo  bool
	Limit int
}

func (h PendingInvitations) Register(mux *http.ServeMux, secret func() ([]byte, error)) {
	auth := middleware.NewAuthMiddleware(secret).RequireAuth()
	mux.Handle("GET /api/workspaces.pendingInvitations", auth(http.HandlerFunc(h.serve)))
	for _, path := range []string{"workspaces.join", "workspaces.joinInvitation"} {
		mux.Handle("POST /api/"+path, middleware.RestrictedInDemo(h.Demo)(auth(http.HandlerFunc(h.serve))))
	}
}
func (h PendingInvitations) serve(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid, _ := ctx.Value(domain.UserIDKey).(string)
	sid, _ := ctx.Value(domain.SessionIDKey).(string)
	if uid == "" || sid == "" {
		WriteJSONError(w, "User session required", 403)
		return
	}
	u, err := h.Users.VerifyUserSession(ctx, uid, sid)
	if err != nil {
		if !writeServiceError(w, err, "Access denied") {
			WriteJSONError(w, "Could not verify session", 500)
		}
		return
	}
	if u == nil || u.Type != domain.UserTypeUser {
		WriteJSONError(w, "User session required", 403)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	fail := func() { WriteJSONError(w, "Unable to load invitations", 500) }
	if r.Method == http.MethodGet {
		rows, err := h.DB.QueryContext(ctx, `SELECT i.id,w.id,w.name,coalesce(u.name,''),i.expires_at FROM workspace_invitations i LEFT JOIN users u ON u.id=i.inviter_id JOIN workspaces w ON w.id=i.workspace_id WHERE lower(i.email)=lower($1) AND i.expires_at>now() AND NOT EXISTS(SELECT FROM user_workspaces m WHERE m.user_id=$2 AND m.workspace_id=w.id) ORDER BY i.created_at`, u.Email, uid)
		if err != nil {
			fail()
			return
		}
		defer rows.Close()
		type entry struct {
			ID        string    `json:"id"`
			Workspace string    `json:"workspace_id"`
			Name      string    `json:"workspace_name"`
			Inviter   string    `json:"inviter_name,omitempty"`
			Expires   time.Time `json:"expires_at"`
		}
		out := []entry{}
		for rows.Next() {
			var e entry
			if rows.Scan(&e.ID, &e.Workspace, &e.Name, &e.Inviter, &e.Expires) != nil {
				fail()
				return
			}
			out = append(out, e)
		}
		if rows.Err() != nil {
			fail()
			return
		}
		writeJSON(w, 200, map[string]any{"invitations": out})
		return
	}
	var req struct {
		Invitation uuid.UUID `json:"invitation_id"`
		ID         uuid.UUID `json:"id"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil {
		WriteJSONError(w, "Invalid invitation", 400)
		return
	}
	if r.URL.Path == "/api/workspaces.joinInvitation" {
		req.ID = req.Invitation
	}
	if req.ID == uuid.Nil {
		WriteJSONError(w, "Invalid invitation", 400)
		return
	}
	tx, err := h.DB.BeginTx(ctx, nil)
	if err != nil {
		fail()
		return
	}
	defer tx.Rollback()
	var ws string
	err = tx.QueryRowContext(ctx, `SELECT w.id FROM workspaces w JOIN workspace_invitations i ON w.id=i.workspace_id WHERE i.id=$1 AND lower(i.email)=lower($2) AND i.expires_at>now() FOR UPDATE OF w,i`, req.ID, u.Email).Scan(&ws)
	if err == sql.ErrNoRows {
		WriteJSONError(w, "Invitation unavailable", 404)
		return
	}
	if err != nil {
		fail()
		return
	}
	if h.Limit > 0 {
		var count int
		if tx.QueryRowContext(ctx, `SELECT count(*) FROM user_workspaces m JOIN users u ON u.id=m.user_id WHERE m.workspace_id=$1 AND u.type='user'`, ws).Scan(&count) != nil {
			fail()
			return
		}
		if count >= h.Limit {
			WriteJSONError(w, "Team limit reached", 403)
			return
		}
	}
	_, err = tx.ExecContext(ctx, `WITH accepted AS (DELETE FROM workspace_invitations WHERE id=$1 RETURNING workspace_id,permissions)
 INSERT INTO user_workspaces(user_id,workspace_id,role,permissions,created_at,updated_at)
 SELECT $2,workspace_id,'member',permissions,now(),now() FROM accepted ON CONFLICT DO NOTHING`, req.ID, uid)
	if err != nil || tx.Commit() != nil {
		fail()
		return
	}
	writeJSON(w, 200, map[string]string{"workspace_id": ws, "status": "success"})
}
