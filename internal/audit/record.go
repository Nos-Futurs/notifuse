// Package audit records the authenticated workspace and route without retaining
// request bodies, URL parameters, credentials or response data.
package audit

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/felixge/httpsnoop"
)

type key struct{}
type identity struct{ actor, kind, name, workspace string }
type scope struct {
	sync.Mutex
	id           identity
	ambiguous    bool
	resubscribed bool
	member       string
	themeVersion int
}

// Bind is called only after the service has verified workspace membership.
func Bind(ctx context.Context, actor, kind, name, workspace string) {
	s, _ := ctx.Value(key{}).(*scope)
	if s == nil {
		return
	}
	s.Lock()
	defer s.Unlock()
	id := identity{actor, kind, name, workspace}
	if s.id.workspace != "" && s.id != id {
		s.ambiguous = true
	}
	s.id = id
}

// Resubscribed marks a successful explicit change to a previously suppressed membership.
func Resubscribed(ctx context.Context) {
	if s, _ := ctx.Value(key{}).(*scope); s != nil {
		s.Lock()
		s.resubscribed = true
		s.Unlock()
	}
}

// Invited records only the address accepted by the membership service.
func Invited(ctx context.Context, email string) {
	if s, _ := ctx.Value(key{}).(*scope); s != nil {
		s.Lock()
		s.member = email
		s.Unlock()
	}
}

// ThemeCreated takes the persisted version directly, regardless of upload size.
func ThemeCreated(ctx context.Context, version int) {
	if s, _ := ctx.Value(key{}).(*scope); s != nil {
		s.Lock()
		s.themeVersion = version
		s.Unlock()
	}
}

func Record(db *sql.DB, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if db == nil || !strings.HasPrefix(r.URL.Path, "/api/") || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		s := &scope{}
		request := r.WithContext(context.WithValue(r.Context(), key{}, s))
		metrics := httpsnoop.CaptureMetrics(next, w, request)
		s.Lock()
		subject, version := s.member, s.themeVersion
		id, ambiguous, restored := s.id, s.ambiguous, s.resubscribed
		s.Unlock()
		if ambiguous || id.workspace == "" || request.Pattern == "" {
			return
		}
		action := strings.TrimPrefix(request.Pattern, "/api/")
		if metrics.Code >= 400 || action != "workspaces.inviteMember" {
			subject = ""
		}
		if metrics.Code == http.StatusCreated && action == "blogThemes.create" && version > 0 {
			subject = "v" + strconv.Itoa(version)
		}
		if restored {
			action = strings.SplitN(action, ".", 2)[0] + ".resubscribe"
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Second)
		defer cancel()
		reqID := w.Header().Get("X-Request-ID")
		_, err := db.ExecContext(ctx, `INSERT INTO audit_logs(workspace_id,workspace_created_at,actor_id,actor_type,actor_name,action,status,request_id,subject)
 SELECT id,created_at,$2,$3,$4,$5,$6,$7,$8 FROM workspaces WHERE id=$1`, id.workspace, id.actor, id.kind, id.name, action, metrics.Code, reqID, subject)
		if err != nil {
			log.Printf("audit insert failed for request %q: %v", reqID, err)
		}
	})
}

// Entries are kept indefinitely until the owner configures a retention period.
func Expire(ctx context.Context, db *sql.DB) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		q, done := context.WithTimeout(ctx, time.Minute)
		for q.Err() == nil {
			var removed int
			err := db.QueryRowContext(q, "SELECT expire_audit()").Scan(&removed)
			if err != nil {
				if ctx.Err() == nil {
					log.Printf("audit retention failed: %v", err)
				}
				break
			}
			if removed < 5000 {
				break
			}
		}
		done()

	}
}
