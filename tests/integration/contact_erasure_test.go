package integration

import (
	"testing"

	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
)

func TestContactErasure(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	f := suite.DataFactory
	ws, err := f.CreateWorkspace()
	require.NoError(t, err)
	u, err := f.CreateUser()
	require.NoError(t, err)
	require.NoError(t, f.AddUserToWorkspace(u.ID, ws.ID, "owner"))
	client := suite.APIClient
	require.NoError(t, client.Login(u.Email, "password"))
	client.SetWorkspaceID(ws.ID)
	const email = "gone@example.org"
	_, err = f.CreateContact(ws.ID, func(c *domain.Contact) { c.Email = email })
	require.NoError(t, err)
	db, err := suite.DBManager.GetWorkspaceDB(ws.ID)
	require.NoError(t, err)
	_, err = db.Exec(`
 INSERT INTO message_attachments(checksum,content,size_bytes) VALUES ('shared','x',1),('private','x',1),('unrelated','x',1);
 INSERT INTO message_history(id,contact_email,template_id,template_version,channel,sent_at,channel_options,status_info,message_data,attachments) VALUES
 ('old','gone@example.org','a',1,'email',now(),'{"subject":"private"}','sensitive','{}','[{"checksum":"private"},{"checksum":"shared"}]'),
 ('other','safe@example.org','a',1,'email',now(),'{}','ok','{}','[{"checksum":"shared"}]');
 INSERT INTO inbound_webhook_events(id,type,source,integration_id,recipient_email,timestamp,raw_payload,bounce_diagnostic,created_at)
 VALUES(gen_random_uuid(),'bounce','test','a','gone@example.org',now(),'{}','private',now());
 INSERT INTO automations(id,workspace_id,name,trigger_config) VALUES('flow','a','Example','{}');
 INSERT INTO contact_automations(id,automation_id,contact_email) VALUES ('journey','flow','gone@example.org');
 INSERT INTO automation_trigger_log(id,automation_id,contact_email) VALUES ('entered','flow','gone@example.org');
 INSERT INTO webhook_subscriptions(id,name,url,secret,settings) VALUES ('hook','test','https://invalid.invalid','example','{"event_types":["contact.deleted"]}');
 INSERT INTO webhook_deliveries(id,subscription_id,event_type,payload) VALUES
 ('old','hook','contact.created','{"contact":{"email":"gone@example.org"}}'),
 ('safe','hook','contact.created','{"contact":{"email":"safe@example.org"}}'),
 ('event','hook','custom_event.created','{"custom_event":{"email":"Gone@example.org"}}');`)
	require.NoError(t, err)
	res, err := client.Post("/api/contacts.delete", map[string]string{"email": email, "workspace_id": ws.ID})
	require.NoError(t, err)
	res.Body.Close()
	require.Equal(t, 200, res.StatusCode)
	for condition, want := range map[string]int{
		"message_attachments WHERE checksum IN ('shared','unrelated')": 2,
		"message_attachments WHERE checksum='private'":                 0,
		"message_history WHERE id='old' AND attachments IS NULL AND channel_options IS NULL AND status_info IS NULL AND contact_email='DELETED_EMAIL'": 1,
		"message_history WHERE id='other' AND status_info='ok' AND attachments IS NOT NULL":                                                            1,
		"inbound_webhook_events WHERE bounce_diagnostic IS NOT NULL":                                                                                   0,
		"contact_automations": 0, "automation_trigger_log": 0,
		"webhook_deliveries WHERE id IN ('old','event')":        0,
		"webhook_deliveries WHERE id='safe'":                    1,
		"webhook_deliveries WHERE event_type='contact.deleted'": 1,
	} {
		var n int
		require.NoError(t, db.QueryRow("SELECT count(*) FROM "+condition).Scan(&n))
		require.Equal(t, want, n, condition)
	}
}
