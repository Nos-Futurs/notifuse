package integration

import (
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/pkg/notifuse_mjml"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestTrackingConsent(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	f := suite.DataFactory
	ws, err := f.CreateWorkspace()
	require.NoError(t, err)
	c, err := f.CreateContact(ws.ID, func(c *domain.Contact) { c.Email = "opt@example.org" })
	require.NoError(t, err)
	msg, err := f.CreateMessageHistory(ws.ID, func(m *domain.MessageHistory) { m.ContactEmail = c.Email; m.TemplateID = "consent" })
	require.NoError(t, err)
	ctx := t.Context()
	api := suite.ServerManager.GetApp()
	repo := api.GetContactRepository()
	history := api.GetMessageHistoryRepository()
	db, err := suite.DBManager.GetWorkspaceDB(ws.ID)
	require.NoError(t, err)
	campaign := "coverage"
	for i, coverage := range []*domain.TrackingCoverage{nil, {Clicks: true}, {}} {
		m := *msg
		m.ID = []string{"legacy", "clickonly", "neither"}[i]
		m.BroadcastID = &campaign
		m.Tracking = coverage
		require.NoError(t, history.Create(ctx, ws.ID, ws.Settings.SecretKey, &m))
		if coverage == nil {
			_, err = db.Exec("ALTER TABLE message_history ALTER COLUMN tracked_opens DROP NOT NULL,ALTER COLUMN tracked_clicks DROP NOT NULL;UPDATE message_history SET tracked_opens=NULL, tracked_clicks=NULL WHERE id='legacy'")
			require.NoError(t, err)
		}
		require.NoError(t, history.SetClicked(ctx, ws.ID, m.ID, time.Now(), "https://example.org"))
	}
	totals, err := history.GetBroadcastStats(ctx, ws.ID, campaign)
	require.NoError(t, err)
	variation, err := history.GetBroadcastVariationStats(ctx, ws.ID, campaign, msg.TemplateID)
	require.NoError(t, err)
	require.Equal(t, totals, variation)
	require.Equal(t, 3, totals.TotalSent)
	require.Equal(t, 1, totals.TrackedOpens)
	require.Equal(t, 2, totals.TrackedClicks)
	require.Equal(t, 1, totals.TotalOpened)
	require.Equal(t, 2, totals.TotalClicked)
	client := suite.APIClient
	change := func(opens, clicks string) {
		res, err := client.Post("/preferences", map[string]string{"email": c.Email, "email_hmac": domain.ComputeEmailHMAC(c.Email, ws.Settings.SecretKey), "workspace_id": ws.ID, "tracking_opens_consent": opens, "tracking_clicks_consent": clicks})
		require.NoError(t, err)
		res.Body.Close()
		require.Equal(t, 200, res.StatusCode)
	}
	change("denied", "denied")
	first, err := repo.GetContactByEmail(ctx, ws.ID, c.Email)
	require.NoError(t, err)
	require.Equal(t, "notification_center", first.TrackingConsentSource)
	require.NotNil(t, first.TrackingConsentUpdatedAt)
	require.Equal(t, "denied", domain.NullableStringValue(first.TrackingClicksConsent))
	change("denied", "denied")
	again, err := repo.GetContactByEmail(ctx, ws.ID, c.Email)
	require.NoError(t, err)
	require.Equal(t, first.TrackingConsentUpdatedAt, again.TrackingConsentUpdatedAt)
	check := func(clicked bool) {
		require.NoError(t, history.SetOpened(ctx, ws.ID, msg.ID, time.Now()))
		require.NoError(t, history.SetClicked(ctx, ws.ID, msg.ID, time.Now(), "https://example.org"))
		var open, click, links bool
		require.NoError(t, db.QueryRow("SELECT opened_at IS NOT NULL,clicked_at IS NOT NULL,clicked_links IS NOT NULL FROM message_history WHERE id=$1", msg.ID).Scan(&open, &click, &links))
		require.False(t, open)
		require.Equal(t, clicked, click)
		require.Equal(t, clicked, links)
	}
	check(false)
	_, err = repo.BulkUpsertContacts(ctx, ws.ID, []*domain.Contact{{Email: c.Email, TrackingClicksConsent: &domain.NullableString{String: "granted"}}})
	require.NoError(t, err)
	check(true)
	for i := 0; i < 2; i++ {
		_, err = db.Exec("DELETE FROM contact_segment_queue WHERE email=$1", c.Email)
		require.NoError(t, err)
		require.NoError(t, history.SetClicked(ctx, ws.ID, msg.ID, time.Now(), "https://example.org/second"))
		var queued bool
		require.NoError(t, db.QueryRow("SELECT EXISTS(SELECT 1 FROM contact_segment_queue WHERE email=$1)", c.Email).Scan(&queued))
		require.Equal(t, i == 0, queued)
	}
	orphan, err := f.CreateMessageHistory(ws.ID, func(m *domain.MessageHistory) { m.ContactEmail = "removed@example.org"; m.TemplateID = "consent" })
	require.NoError(t, err)
	_, err = db.Exec("DELETE FROM contacts WHERE email=$1", orphan.ContactEmail)
	require.NoError(t, err)
	require.NoError(t, history.SetOpened(ctx, ws.ID, orphan.ID, time.Now()))
	require.NoError(t, history.SetClicked(domain.VerifiedClick(ctx), ws.ID, orphan.ID, time.Now(), "https://example.org/gone"))
	var untouched bool
	require.NoError(t, db.QueryRow("SELECT opened_at IS NULL AND clicked_at IS NULL AND clicked_links IS NULL FROM message_history WHERE id=$1", orphan.ID).Scan(&untouched))
	require.True(t, untouched)
	saved, err := repo.GetContactByEmail(ctx, ws.ID, c.Email)
	require.NoError(t, err)
	require.Equal(t, "import", saved.TrackingConsentSource)
	require.Equal(t, "denied", domain.NullableStringValue(saved.TrackingOpensConsent))
	data, err := saved.ToMapOfAny()
	require.NoError(t, err)
	cfg := notifuse_mjml.TrackingSettings{EnableTracking: true}
	policy := domain.EmailTrackingSettings{OpensEnabled: true, ClicksEnabled: true, UnknownConsent: "no_track"}
	policy.ForRecipient(&cfg, map[string]any{"contact": data})
	require.True(t, cfg.SuppressOpen)
	require.False(t, cfg.SuppressClick)

	for _, filter := range []string{"granted", "unknown", "denied"} {
		page, err := repo.GetContacts(ctx, &domain.GetContactsRequest{WorkspaceID: ws.ID, TrackingClicks: filter, Limit: 10})
		require.NoError(t, err)
		if filter == "granted" {
			require.Len(t, page.Contacts, 1)
		} else {
			require.Empty(t, page.Contacts)
		}
	}
	list, err := f.CreateList(ws.ID)
	require.NoError(t, err)
	_, err = f.CreateContactList(ws.ID, func(m *domain.ContactList) { m.ListID = list.ID; m.Email = c.Email; m.Status = "active" })
	require.NoError(t, err)
	recipients, err := repo.GetContactsForBroadcast(ctx, ws.ID, domain.AudienceSettings{List: list.ID, ExcludeUnsubscribed: true}, 10, "")
	require.NoError(t, err)
	require.Len(t, recipients, 1)
	require.Equal(t, "denied", domain.NullableStringValue(recipients[0].Contact.TrackingOpensConsent))
	_, err = repo.UpsertContact(ctx, ws.ID, &domain.Contact{Email: c.Email, TrackingClicksConsent: &domain.NullableString{IsNull: true}})
	require.NoError(t, err)
	saved, err = repo.GetContactByEmail(ctx, ws.ID, c.Email)
	require.NoError(t, err)
	require.Nil(t, saved.TrackingClicksConsent)
	require.Equal(t, "denied", domain.NullableStringValue(saved.TrackingOpensConsent))
}
