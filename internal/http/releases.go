package http

import (
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/http/middleware"
	"golang.org/x/mod/semver"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
)

type ReleaseNotices struct {
	DB     *sql.DB
	Auth   domain.AuthService
	Config *config.Config
}
type releaseNotice struct {
	Version  string `json:"version"`
	Summary  string `json:"summary"`
	Before   string `json:"before,omitempty"`
	Security bool   `json:"security"`
}

// Only the operator's release manifest is consulted. No installation detail
// or version is sent to a registry, updater or third-party service.
func newerReleases(path, current string) ([]releaseNotice, error) {
	entries := []releaseNotice{}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return entries, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const max = 256 << 10
	data, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil || len(data) > max {
		return nil, errors.New("invalid release catalogue")
	}
	var rows []releaseNotice
	if err = json.Unmarshal(data, &rows); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, row := range rows {
		version := "v" + strings.TrimPrefix(row.Version, "v")
		if !semver.IsValid(version) || semver.Compare(version, "v"+current) <= 0 || strings.TrimSpace(row.Summary) == "" {
			continue
		}
		key := semver.Canonical(version)
		if seen[key] {
			return nil, errors.New("duplicate release")
		}
		seen[key] = true
		row.Version = strings.TrimPrefix(key, "v")
		entries = append(entries, row)
	}
	sort.Slice(entries, func(i, j int) bool { return semver.Compare("v"+entries[i].Version, "v"+entries[j].Version) > 0 })
	return entries, nil
}
func (h ReleaseNotices) Register(mux *http.ServeMux, secret func() ([]byte, error)) {
	auth := middleware.NewAuthMiddleware(secret).RequireAuth()
	mux.Handle("GET /api/releases.available", auth(http.HandlerFunc(h.available)))
}
func (h ReleaseNotices) available(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	u, err := h.Auth.AuthenticateUserFromContext(ctx)
	if err != nil {
		if !writeServiceError(w, err, "Access denied") {
			WriteJSONError(w, "Unable to verify session", 500)
		}
		return
	}
	empty := []releaseNotice{}
	if !h.Config.CheckForUpdates || u == nil || u.Type != domain.UserTypeUser {
		writeJSON(w, 200, empty)
		return
	}
	if !h.Config.IsRootEmail(u.Email) {
		var owner bool
		err = h.DB.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM user_workspaces WHERE user_id=$1 AND role='owner')", u.ID).Scan(&owner)
		if err != nil {
			WriteJSONError(w, "Unable to verify ownership", 500)
			return
		}
		if !owner {
			writeJSON(w, 200, empty)
			return
		}
	}
	path := os.Getenv("NOTIFUSE_RELEASE_FILE")
	if path == "" {
		path = "data/releases.json"
	}
	entries, err := newerReleases(path, config.VERSION)
	if err != nil {
		WriteJSONError(w, "Unable to read release notices", 503)
		return
	}
	writeJSON(w, 200, entries)
}
