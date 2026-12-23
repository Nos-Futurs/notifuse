package http

import (
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/http/middleware"
	"github.com/lib/pq"
)

type AuditHandler struct {
	DB     *sql.DB
	Auth   domain.AuthService
	Secret func() ([]byte, error)
}

type auditFilter struct {
	Workspace string     `json:"workspace_id"`
	Actions   []string   `json:"actions"`
	Resource  string     `json:"resource"`
	Actor     string     `json:"actor_id"`
	Kind      string     `json:"actor_type"`
	Outcome   string     `json:"outcome"`
	From      *time.Time `json:"from"`
	To        *time.Time `json:"to"`
	Format    string     `json:"format"`
	Settings  struct {
		Days *int `json:"retention_days"`
	} `json:"settings"`
}

type auditEntry struct {
	Subject   string    `json:"subject,omitempty"`
	ID        string    `json:"id"`
	At        time.Time `json:"occurred_at"`
	Workspace string    `json:"workspace_id"`
	ActorID   string    `json:"actor_id"`
	Type      string    `json:"actor_type"`
	Name      string    `json:"actor_name"`
	Action    string    `json:"action"`
	Category  string    `json:"category"`
	Status    int       `json:"status_code"`
	Outcome   string    `json:"outcome"`
	Request   string    `json:"request_id"`
}

func (h AuditHandler) RegisterRoutes(mux *http.ServeMux) {
	protect := middleware.NewAuthMiddleware(h.Secret).RequireAuth()
	for _, op := range []string{"auditLogs.list", "auditLogs.get", "auditLogs.actions", "auditLogs.export", "workspaces.setAuditLogSettings"} {
		mux.Handle("/api/"+op, protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			if err := h.handle(w, r, op); err != nil {
				WriteJSONError(w, "Could not access the audit log", 500)
			}
		})))
	}
}

func (h AuditHandler) handle(w http.ResponseWriter, r *http.Request, op string) error {
	export := op == "auditLogs.export"
	setting := op == "workspaces.setAuditLogSettings"
	q := r.URL.Query()
	f := auditFilter{Workspace: q.Get("workspace_id"), Actions: q["action"], Actor: q.Get("actor_id"), Resource: q.Get("resource"), Kind: q.Get("actor_type"), Outcome: q.Get("outcome")}
	fail := func(code int, msg string) error { WriteJSONError(w, msg, code); return nil }
	if export || setting {
		if r.Method != "POST" {
			return fail(405, "POST required")
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&f); err != nil {
			return fail(400, "Invalid request")
		}
	} else if r.Method != "GET" {
		return fail(405, "GET required")
	} else {
		for key, ptr := range map[string]**time.Time{"from": &f.From, "to": &f.To} {
			if v := q.Get(key); v != "" {
				at, err := time.Parse(time.RFC3339, v)
				if err != nil {
					return fail(400, "Use RFC3339 timestamps")
				}
				*ptr = &at
			}
		}
	}
	if f.From != nil && f.To != nil && f.From.After(*f.To) {
		return fail(400, "Invalid date range")
	}
	if f.Workspace == "" {
		return fail(400, "workspace_id is required")
	}
	ctx, _, membership, err := h.Auth.AuthenticateUserForWorkspace(r.Context(), f.Workspace)
	if err != nil {
		if !writeServiceError(w, err, "Workspace access denied") {
			return fail(500, "Could not verify access")
		}
		return nil
	}
	if setting {
		if !membership.HasPermission(domain.PermissionResourceAuditLogs, domain.PermissionTypeWrite) {
			return fail(403, "Audit write permission required")
		}
		days := f.Settings.Days
		if days == nil || *days < 0 || *days > 36500 {
			return fail(400, "Specify retention_days between 0 and 36500")
		}
		if *days == 0 {
			_, err = h.DB.ExecContext(ctx, "DELETE FROM audit_retention USING workspaces w WHERE w.id=$1 AND workspace_id=w.id AND workspace_created_at=w.created_at", f.Workspace)
		} else {
			_, err = h.DB.ExecContext(ctx, `INSERT INTO audit_retention SELECT id,created_at,$2 FROM workspaces WHERE id=$1
 ON CONFLICT (workspace_id,workspace_created_at) DO UPDATE SET days=EXCLUDED.days`, f.Workspace, *days)
		}
		if err != nil {
			return err
		}
		writeJSON(w, 200, map[string]bool{"success": true})
		return nil
	}
	if !membership.HasPermission(domain.PermissionResourceAuditLogs, domain.PermissionTypeRead) {
		return fail(403, "Audit read permission required")
	}
	where := " FROM audit_logs a JOIN workspaces w ON w.id=a.workspace_id AND w.created_at=a.workspace_created_at WHERE w.id=$1"
	args := []any{f.Workspace}
	if op == "auditLogs.actions" {
		rows, err := h.DB.QueryContext(ctx, "SELECT DISTINCT action"+where+" ORDER BY action", args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		actions := []map[string]string{}
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return err
			}
			actions = append(actions, map[string]string{"action": name, "category": strings.SplitN(name, ".", 2)[0]})
		}
		if err = rows.Err(); err != nil {
			return err
		}
		categories := []string{}
		seen := map[string]bool{}
		for _, a := range actions {
			c := a["category"]
			if !seen[c] {
				categories = append(categories, c)
				seen[c] = true
			}
		}
		sort.Strings(categories)
		writeJSON(w, 200, map[string]any{"actions": actions, "categories": categories})
		return nil
	}
	add := func(clause string, value any) {
		args = append(args, value)
		where += " AND " + fmt.Sprintf(clause, len(args))
	}
	if len(f.Actions) > 0 {
		add("a.action=ANY($%d)", pq.Array(f.Actions))
	}
	if f.Resource != "" {
		add("split_part(a.action,'.',1)=$%d", f.Resource)
	}
	if f.Actor != "" {
		add("a.actor_id=$%d", f.Actor)
	}
	if f.Kind != "" {
		add("a.actor_type=$%d", f.Kind)
	}
	if f.From != nil {
		add("a.recorded_at >= $%d", *f.From)
	}
	if f.To != nil {
		add("a.recorded_at <= $%d", *f.To)
	}
	switch f.Outcome {
	case "":
	case "success":
		where += " AND a.status<400"
	case "failure":
		where += " AND a.status>=400"
	default:
		return fail(400, "Unknown outcome")
	}
	if op == "auditLogs.get" {
		id, err := strconv.ParseInt(q.Get("id"), 10, 64)
		if err != nil || id < 1 {
			return fail(400, "Invalid id")
		}
		add("a.id=$%d", id)
	}
	if cursor := q.Get("cursor"); cursor != "" {
		id, err := strconv.ParseInt(cursor, 10, 64)
		if err != nil || id < 1 {
			return fail(400, "Invalid cursor")
		}
		add("a.id<$%d", id)
	}
	limit := 50
	if raw := q.Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 200 {
			return fail(400, "Limit must be between 1 and 200")
		}
	}
	where += " ORDER BY a.id DESC"
	if !export {
		where += " LIMIT " + strconv.Itoa(limit+1)
	} else if f.Format != "csv" && f.Format != "ndjson" {
		return fail(400, "Use csv or ndjson")
	}
	rows, err := h.DB.QueryContext(ctx, "SELECT a.id,a.recorded_at,a.workspace_id,a.actor_id,a.actor_type,a.actor_name,a.action,a.status,a.request_id,a.subject"+where, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	var writer *csv.Writer
	if export {
		w.Header().Set("Content-Disposition", "attachment; filename=audit."+f.Format)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Type", "application/x-ndjson")
		if f.Format == "csv" {
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
			writer = csv.NewWriter(w)
			defer writer.Flush()
			if writer.Write([]string{"id", "occurred_at", "workspace_id", "actor_id", "actor_type", "actor_name", "action", "status_code", "request_id", "subject"}) != nil {
				return nil
			}
		}
	}
	logs := make([]auditEntry, 0, limit)
	cursor := ""
	for rows.Next() {
		var e auditEntry
		if err := rows.Scan(&e.ID, &e.At, &e.Workspace, &e.ActorID, &e.Type, &e.Name, &e.Action, &e.Status, &e.Request, &e.Subject); err != nil {
			return err
		}
		e.Category = strings.SplitN(e.Action, ".", 2)[0]
		e.Outcome = "success"
		if e.Status >= 400 {
			e.Outcome = "failure"
		}
		if writer != nil {
			fields := []string{e.ID, e.At.UTC().Format(time.RFC3339Nano), e.Workspace, e.ActorID, e.Type, e.Name, e.Action, strconv.Itoa(e.Status), e.Request, e.Subject}
			for i, s := range fields {
				if strings.IndexAny(strings.TrimSpace(s), "=+-@") == 0 {
					fields[i] = "'" + s
				}
			}
			if writer.Write(fields) != nil {
				return nil
			}
		} else if export {
			if json.NewEncoder(w).Encode(e) != nil {
				return nil
			}
		} else {
			if len(logs) == limit {
				cursor = logs[len(logs)-1].ID
				break
			}
			logs = append(logs, e)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if export {
		return nil
	}
	if op == "auditLogs.get" {
		if len(logs) == 0 {
			return fail(404, "Entry not found")
		}
		writeJSON(w, 200, map[string]any{"log": logs[0]})
		return nil
	}
	rows.Close()
	days := 0
	err = h.DB.QueryRowContext(ctx, "SELECT days FROM audit_retention p JOIN workspaces w ON w.id=p.workspace_id AND w.created_at=p.workspace_created_at WHERE w.id=$1", f.Workspace).Scan(&days)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	writeJSON(w, 200, map[string]any{"logs": logs, "has_more": cursor != "", "next_cursor": cursor, "retention_days": days})
	return nil
}
