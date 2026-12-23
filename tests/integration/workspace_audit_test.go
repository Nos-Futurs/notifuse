package integration

import (
	"encoding/json"
	"github.com/Notifuse/notifuse/internal/audit"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
)

func TestWorkspaceAudit(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	f := suite.DataFactory
	u, err := f.CreateUser()
	require.NoError(t, err)
	ws, err := f.CreateWorkspace()
	require.NoError(t, err)
	other, err := f.CreateWorkspace()
	require.NoError(t, err)
	require.NoError(t, f.AddUserToWorkspace(u.ID, ws.ID, "owner"))
	client := suite.APIClient
	require.NoError(t, client.Login(u.Email, "password"))
	client.SetWorkspaceID(ws.ID)
	params := map[string]string{"workspace_id": ws.ID}
	res, err := client.Get("/api/lists.list", params)
	require.NoError(t, err)
	res.Body.Close()
	require.Equal(t, 200, res.StatusCode)
	id := res.Header.Get("X-Request-ID")
	require.NotEmpty(t, id)
	db := suite.DBManager.GetDB()
	var entry int
	require.NoError(t, db.QueryRow("SELECT id FROM audit_logs WHERE request_id=$1 AND actor_id=$2 AND action='lists.list' AND workspace_id=$3", id, u.ID, ws.ID).Scan(&entry))
	_, err = db.Exec("UPDATE audit_logs SET status=400 WHERE id=$1", entry)
	require.Error(t, err)
	_, err = db.Exec("DELETE FROM audit_logs WHERE id=$1", entry)
	require.Error(t, err)
	res, err = client.Get("/api/auditLogs.list", params)
	require.NoError(t, err)
	require.Equal(t, 200, res.StatusCode)
	var page struct {
		Logs []struct {
			Request string `json:"request_id"`
		}
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&page))
	res.Body.Close()
	require.NotEmpty(t, page.Logs)
	require.Equal(t, id, page.Logs[0].Request)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/blogThemes.create", func(w http.ResponseWriter, r *http.Request) {
		audit.Bind(r.Context(), u.ID, "user", "Owner", ws.ID)
		audit.ThemeCreated(r.Context(), 42)
		w.WriteHeader(http.StatusCreated)
	})
	audit.Record(db, mux).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/blogThemes.create", strings.NewReader(strings.Repeat("x", 2<<20))))
	var version string
	require.NoError(t, db.QueryRow("SELECT subject FROM audit_logs WHERE workspace_id=$1 AND action='blogThemes.create'", ws.ID).Scan(&version))
	require.Equal(t, "v42", version)
	mux.HandleFunc("/api/workspaces.inviteMember", func(w http.ResponseWriter, r *http.Request) {
		audit.Bind(r.Context(), u.ID, "user", "Owner", ws.ID)
		audit.Invited(r.Context(), "member@example.org")
		w.WriteHeader(http.StatusOK)
	})
	audit.Record(db, mux).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/workspaces.inviteMember", nil))
	res, err = client.Get("/api/auditLogs.list", map[string]string{"workspace_id": ws.ID, "action": "workspaces.inviteMember"})
	require.NoError(t, err)
	body, err := io.ReadAll(res.Body)
	res.Body.Close()
	require.NoError(t, err)
	require.Contains(t, string(body), `"subject":"member@example.org"`)
	res, err = client.Get("/api/auditLogs.list", map[string]string{"workspace_id": ws.ID, "from": "2025-01-02T00:00:00Z", "to": "2025-01-01T00:00:00Z"})
	require.NoError(t, err)
	res.Body.Close()
	require.Equal(t, 400, res.StatusCode)
	res, err = client.Post("/api/auditLogs.export", map[string]string{"workspace_id": ws.ID, "format": "csv", "resource": "lists", "actor_id": u.ID, "outcome": "success"})
	require.NoError(t, err)
	raw, err := io.ReadAll(res.Body)
	res.Body.Close()
	require.NoError(t, err)
	require.Contains(t, string(raw), id)
	require.NotContains(t, string(raw), "auditLogs.list")
	res, err = client.Post("/api/workspaces.setAuditLogSettings", map[string]any{"workspace_id": ws.ID, "settings": map[string]int{"retention_days": 30}})
	require.NoError(t, err)
	res.Body.Close()
	require.Equal(t, 200, res.StatusCode)
	_, err = db.Exec(`INSERT INTO audit_logs(workspace_id,workspace_created_at,actor_id,actor_type,actor_name,action,status,request_id,recorded_at)
 SELECT id,created_at,'old','user','Test','lists.list',200,'old-request',now()-interval '31 days' FROM workspaces WHERE id=$1`, ws.ID)
	require.NoError(t, err)
	var count int
	require.NoError(t, db.QueryRow("SELECT expire_audit()").Scan(&count))
	require.Equal(t, 1, count)
	client.SetWorkspaceID(other.ID)
	res, err = client.Get("/api/auditLogs.list", map[string]string{"workspace_id": other.ID})
	require.NoError(t, err)
	res.Body.Close()
	require.Equal(t, 403, res.StatusCode)
}
