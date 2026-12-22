package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/signing"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/emersion/go-msgauth/dkim"
	"github.com/stretchr/testify/require"
	"io"
	"testing"
)

func TestSigningDomain(t *testing.T) {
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
	require.NoError(t, f.AddUserToWorkspace(u.ID, ws.ID, "owner"))
	client := suite.APIClient
	require.NoError(t, client.Login(u.Email, "password"))
	client.SetWorkspaceID(ws.ID)
	post := func(op string, code int) signing.Domain {
		res, err := client.Post("/api/workspaces."+op, map[string]string{"workspace_id": ws.ID, "domain": "Example.ORG"})
		require.NoError(t, err)
		defer res.Body.Close()
		raw, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		require.Equal(t, code, res.StatusCode, string(raw))
		require.NotContains(t, string(raw), "encrypted_key")
		var view struct {
			Domain signing.Domain `json:"domain"`
		}
		require.NoError(t, json.Unmarshal(raw, &view))
		return view.Domain
	}
	d := post("createDKIMDomain", 201)
	require.Equal(t, "example.org", d.Name)
	require.Equal(t, "pending", d.Status)
	require.Contains(t, d.DNS.Value, "v=DKIM1")
	ctx := t.Context()
	manager := signing.Manager{Workspaces: suite.ServerManager.GetApp().GetWorkspaceRepository()}
	db, err := manager.Workspaces.GetConnection(ctx, ws.ID)
	require.NoError(t, err)
	raw := []byte("From: Test <mail@example.org>\r\nTo: hello@example.net\r\nSubject: test\r\nDate: Wed, 23 Dec 2026 10:30:00 +0000\r\n\r\nhello\r\n")
	lookup := func(name string) ([]string, error) { return []string{d.DNS.Value}, nil }
	manager.Lookup = func(_ context.Context, name string) ([]string, error) {
		require.Equal(t, d.DNS.Name+".", name)
		return lookup(name)
	}
	signed, err := manager.Sign(ctx, ws.ID, "mail@example.org", raw)
	require.NoError(t, err)
	require.Contains(t, string(signed), "DKIM-Signature:")
	results, err := dkim.VerifyWithOptions(bytes.NewReader(signed), &dkim.VerifyOptions{LookupTXT: lookup})
	require.NoError(t, err)
	require.Len(t, results, 1)
	require.NoError(t, results[0].Err)
	list, err := manager.List(ctx, ws.ID)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, "published", list[0].Status)
	unchanged, err := manager.Sign(ctx, ws.ID, "mail@other.org", raw)
	require.NoError(t, err)
	require.Equal(t, raw, unchanged)
	replacement := post("regenerateDKIMKey", 200)
	require.NotEqual(t, d.Selector, replacement.Selector)
	manager.Lookup = func(context.Context, string) ([]string, error) { return lookup("") }
	verified, err := manager.Check(ctx, db, d.Name, true)
	require.NoError(t, err)
	require.False(t, verified)
	_, err = db.ExecContext(ctx, "UPDATE smtp_signing_domains SET checked_at=NULL")
	require.NoError(t, err)
	manager.Lookup = func(context.Context, string) ([]string, error) { return []string{replacement.DNS.Value}, nil }
	require.NoError(t, manager.Refresh(ctx, db))
	list, err = manager.List(ctx, ws.ID)
	require.NoError(t, err)
	require.Equal(t, "published", list[0].Status)
	post("deleteDKIMDomain", 200)
	list, err = manager.List(ctx, ws.ID)
	require.NoError(t, err)
	require.Empty(t, list)
}
