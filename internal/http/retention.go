package http

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/http/middleware"
	"github.com/Notifuse/notifuse/internal/retention"
)

type RetentionHandler struct {
	Manager retention.Manager
	Auth    domain.AuthService
	Config  *config.Config
	Secret  func() ([]byte, error)
}

func (h RetentionHandler) RegisterRoutes(mux *http.ServeMux) {
	protect := middleware.NewAuthMiddleware(h.Secret).RequireAuth()
	for _, op := range []string{"get", "getDefaults", "runs", "preview", "set", "setDefaults", "cancelPending", "exportRuns", "retryBackfill"} {
		method := "POST"
		if op == "get" || op == "getDefaults" || op == "runs" {
			method = "GET"
		}
		mux.Handle(method+" /api/dataRetention."+op, protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			if err := h.handle(w, r, op); err != nil {
				switch {
				case errors.Is(err, retention.ErrInvalid):
					WriteJSONError(w, err.Error(), 400)
				case errors.Is(err, retention.ErrNotice):
					WriteJSONError(w, "Could not notify all owners. The policy was not changed.", 503)
				default:
					WriteJSONError(w, "Cannot access retention settings", 500)
				}
			}
		})))
	}
}
func (h RetentionHandler) handle(w http.ResponseWriter, r *http.Request, op string) error {
	var in struct {
		ID     string            `json:"workspace_id"`
		Policy *retention.Policy `json:"policy"`
		Days   retention.Days    `json:"categories"`
	}
	ctx := r.Context()
	if r.Method == "POST" {
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&in) != nil {
			return retention.ErrInvalid
		}
		if h.Config.IsDemo() && op != "preview" {
			WriteJSONError(w, "Unavailable in demo mode", 403)
			return nil
		}
	} else {
		in.ID = r.URL.Query().Get("workspace_id")
	}
	root := op == "getDefaults" || op == "setDefaults"
	var user *domain.User
	var err error
	var ok bool
	if root {
		in.ID = ""
		user, err = h.Auth.AuthenticateUserFromContext(ctx)
		ok = user != nil && h.Config.IsRootEmail(user.Email)
	} else {
		if in.ID == "" {
			return retention.ErrInvalid
		}
		var member *domain.UserWorkspace
		ctx, user, member, err = h.Auth.AuthenticateUserForWorkspace(ctx, in.ID)
		ok = member != nil && member.Role == "owner"
	}
	if err != nil {
		if !writeServiceError(w, err, "Access denied") {
			WriteJSONError(w, "Could not verify access", 500)
		}
		return nil
	}
	if !ok || user == nil || user.Type != domain.UserTypeUser {
		WriteJSONError(w, "Access denied", 403)
		return nil
	}
	m := h.Manager
	switch op {
	case "get", "getDefaults":
	case "runs", "exportRuns":
		limit := 10000
		if op == "runs" {
			limit, _ = strconv.Atoi(r.URL.Query().Get("limit"))
			if limit < 1 || limit > 100 {
				limit = 20
			}
		}
		db, e := m.Workspaces.GetConnection(ctx, in.ID)
		if e != nil {
			return e
		}
		runs, e := retention.History(ctx, db, limit)
		if e != nil {
			return e
		}
		if op == "runs" {
			writeJSON(w, 200, map[string]any{"runs": runs})
			return nil
		}
		w.Header().Set("Content-Type", "text/csv")
		w.Header().Set("Content-Disposition", "attachment; filename=retention.csv")
		out := csv.NewWriter(w)
		defer out.Flush()
		out.Write([]string{"started_at", "status", "category", "days", "affected", "opt_outs_kept"})
		for _, run := range runs {
			for k, res := range run.Results {
				out.Write([]string{run.Start.Format(time.RFC3339), run.Status, k, strconv.Itoa(res.Days), strconv.FormatInt(res.Count, 10), strconv.FormatInt(res.Kept, 10)})
			}
		}
		return nil
	case "retryBackfill":
		// Engagement is calculated from live records and preserved when expiring history.
		if _, err = m.Get(ctx, in.ID); err != nil {
			return err
		}
		writeJSON(w, 200, map[string]bool{"success": true})
		return nil
	case "preview":
		if in.Policy == nil {
			return retention.ErrInvalid
		}
		counts, delay, e := m.Preview(ctx, in.ID, *in.Policy)
		if e != nil {
			return e
		}
		result := map[string]any{"categories": counts, "pending": delay}
		if delay {
			result["pending_at"] = time.Now().UTC().Add(168 * time.Hour)
		}
		writeJSON(w, 200, result)
		return nil
	default:
		if op == "setDefaults" {
			in.Policy = &retention.Policy{Days: in.Days}
		}
		if op == "cancelPending" {
			in.Policy = nil
		} else if in.Policy == nil {
			return retention.ErrInvalid
		}
		if err = m.Set(ctx, in.ID, user.ID, in.Policy); err != nil {
			return err
		}
	}
	v, err := m.Get(ctx, in.ID)
	if err != nil {
		return err
	}
	if root {
		writeJSON(w, 200, map[string]any{"defaults": v.Current, "stored": map[string]any{"categories": v.Policy.Days, "pending": v.Pending}, "categories": v.Specs})
	} else if op == "get" {
		writeJSON(w, 200, v)
	} else {
		writeJSON(w, 200, map[string]any{"data_retention": v.State})
	}
	return nil
}
