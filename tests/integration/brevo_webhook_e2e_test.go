package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/repository"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBrevoWebhookE2E(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	factory := suite.DataFactory
	workspace, err := factory.CreateWorkspace()
	require.NoError(t, err)
	integration, err := factory.CreateIntegration(workspace.ID, testutil.WithIntegrationEmailProvider(domain.EmailProvider{
		Kind: domain.EmailProviderKindBrevo, Brevo: &domain.BrevoSettings{APIKey: "test-only"},
	}))
	require.NoError(t, err)
	db, err := suite.DBManager.GetWorkspaceDB(workspace.ID)
	require.NoError(t, err)
	template, err := factory.CreateTemplate(workspace.ID)
	require.NoError(t, err)
	endpoint := fmt.Sprintf("/webhooks/email?provider=brevo&workspace_id=%s&integration_id=%s", workspace.ID, integration.ID)
	application := suite.ServerManager.GetApp()

	t.Run("count distinct attempts and ignore administrative reports", func(t *testing.T) {
		repo := repository.NewInboundWebhookEventRepository(application.GetWorkspaceRepository())
		const address = "attempt@example.org"
		for i, recipient := range []string{address, "different@example.org"} {
			_, err := factory.CreateContact(workspace.ID, testutil.WithContactEmail(recipient))
			require.NoError(t, err)
			for n := 1; n <= 5; n++ {
				id := fmt.Sprintf("m%d", n)
				if i == 1 {
					id = "m6"
				}
				_, err = factory.CreateMessageHistory(workspace.ID, testutil.WithMessageHistoryContactEmail(recipient), testutil.WithMessageTemplate(template.ID), func(m *domain.MessageHistory) { m.ID = id })
				require.NoError(t, err)
				if i == 1 {
					break
				}
			}
		}
		_, err := db.Exec(`INSERT INTO inbound_webhook_events(id,type,source,integration_id,recipient_email,message_id,timestamp,raw_payload,bounce_type,created_at)
 SELECT gen_random_uuid(),'bounce',src,'test',$1,msg,now(),'{}',kind,now() FROM (VALUES
 ('mailgun','unknown','temporary'),('mailgun','m6','temporary'),('mailgun','m1','temporary'),('mailgun','m1','temporary'),('postmark','m2','Blocked'),
 ('postmark','m3','AutoResponder'),('postmark','m4','DMARCPolicy'),('postmark','m5','SpamNotification')) AS v(src,msg,kind)`, address)
		require.NoError(t, err)
		counts, err := repo.CountConsecutiveSoftBounces(t.Context(), workspace.ID, []string{address})
		require.NoError(t, err)
		require.Equal(t, 2, counts[address])
	})

	send := func(t *testing.T, payload domain.BrevoWebhookEvent, status int) {
		t.Helper()
		body, err := json.Marshal(payload)
		require.NoError(t, err)
		resp, err := suite.APIClient.PostRaw(endpoint, string(body))
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, status, resp.StatusCode)
		require.NotEmpty(t, resp.Header.Get("X-Request-ID"))
		if status == http.StatusTooManyRequests {
			assert.Equal(t, "60", resp.Header.Get("Retry-After"))
		}
	}

	t.Run("mismatched recipient leaves both contacts untouched", func(t *testing.T) {
		original, err := factory.CreateContact(workspace.ID)
		require.NoError(t, err)
		other, err := factory.CreateContact(workspace.ID)
		require.NoError(t, err)
		list, err := factory.CreateList(workspace.ID)
		require.NoError(t, err)
		for _, addr := range []string{original.Email, other.Email} {
			_, err = factory.CreateContactList(workspace.ID, testutil.WithContactListEmail(addr), testutil.WithContactListListID(list.ID), testutil.WithContactListStatus(domain.ContactListStatusActive))
			require.NoError(t, err)
		}
		msg, err := factory.CreateMessageHistory(workspace.ID, testutil.WithMessageHistoryContactEmail(original.Email), testutil.WithMessageTemplate(template.ID), func(m *domain.MessageHistory) { m.ListID = &list.ID })
		require.NoError(t, err)
		send(t, domain.BrevoWebhookEvent{Event: "hard_bounce", Email: other.Email, MessageID: "<provider-" + msg.ID + ">", XMailinCustom: "notifuse_message_id:" + msg.ID, EventTime: time.Now().Unix()}, http.StatusOK)
		require.Nil(t, fetchMessageByID(t, application, workspace.ID, msg.ID).BouncedAt)
		for _, addr := range []string{original.Email, other.Email} {
			member, err := application.GetContactListRepository().GetContactListByIDs(context.Background(), workspace.ID, addr, list.ID)
			require.NoError(t, err)
			require.Equal(t, domain.ContactListStatusActive, member.Status)
			var count int
			require.NoError(t, db.QueryRow("SELECT count(*) FROM inbound_webhook_events WHERE recipient_email=$1", addr).Scan(&count))
			require.Zero(t, count)
		}
	})

	for _, eventName := range []string{"delivered", "hard_bounce", "invalid_email", "spam", "soft_bounce", "blocked"} {
		t.Run(eventName, func(t *testing.T) {
			contact, err := factory.CreateContact(workspace.ID)
			require.NoError(t, err)
			list, err := factory.CreateList(workspace.ID)
			require.NoError(t, err)
			_, err = factory.CreateContactList(workspace.ID, testutil.WithContactListEmail(contact.Email), testutil.WithContactListListID(list.ID), testutil.WithContactListStatus(domain.ContactListStatusActive))
			require.NoError(t, err)
			newMessage := func() *domain.MessageHistory {
				message, err := factory.CreateMessageHistory(workspace.ID, testutil.WithMessageHistoryContactEmail(contact.Email), testutil.WithMessageTemplate(template.ID), func(m *domain.MessageHistory) { m.ListID = &list.ID })
				require.NoError(t, err)
				return message
			}
			message := newMessage()
			payload := domain.BrevoWebhookEvent{Event: eventName, Email: contact.Email, MessageID: "<provider-" + message.ID + ">", XMailinCustom: "notifuse_message_id:" + message.ID, EventTime: time.Now().Unix(), Reason: "test diagnostic", WebhookID: 42}
			send(t, payload, http.StatusOK)
			// Retry through a different subscription and with a later callback time.
			payload.WebhookID = 99
			payload.EventTime++
			for i := 0; i < 5; i++ {
				send(t, payload, http.StatusOK)
			}
			var count int
			require.NoError(t, db.QueryRowContext(context.Background(), "SELECT count(*) FROM inbound_webhook_events WHERE recipient_email=$1", contact.Email).Scan(&count))
			assert.Equal(t, 1, count, "replays must not inflate bounce counts")
			updated := fetchMessageByID(t, application, workspace.ID, message.ID)
			member, err := application.GetContactListRepository().GetContactListByIDs(context.Background(), workspace.ID, contact.Email, list.ID)
			require.NoError(t, err)
			switch eventName {
			case "delivered":
				assert.NotNil(t, updated.DeliveredAt)
				assert.Equal(t, domain.ContactListStatusActive, member.Status)
			case "hard_bounce", "invalid_email":
				assert.NotNil(t, updated.BouncedAt)
				assert.Equal(t, domain.ContactListStatusBounced, member.Status)
			case "spam":
				assert.NotNil(t, updated.ComplainedAt)
				assert.Equal(t, domain.ContactListStatusComplained, member.Status)
			case "soft_bounce", "blocked":
				assert.NotNil(t, updated.FailedAt)
				require.NotNil(t, updated.StatusInfo)
				assert.Contains(t, *updated.StatusInfo, eventName)
				assert.Nil(t, updated.BouncedAt)
				assert.Equal(t, domain.ContactListStatusActive, member.Status)
				for i := 0; i < 4; i++ {
					next := newMessage()
					payload.MessageID = "provider-" + next.ID
					payload.XMailinCustom = "notifuse_message_id:" + next.ID
					send(t, payload, http.StatusOK)
				}
				member, err = application.GetContactListRepository().GetContactListByIDs(context.Background(), workspace.ID, contact.Email, list.ID)
				require.NoError(t, err)
				assert.Equal(t, domain.ContactListStatusBounced, member.Status, "distinct failed messages reach suppression threshold")
			}
			if eventName == "hard_bounce" || eventName == "soft_bounce" {
				_, err = db.Exec("UPDATE contact_lists SET status='active' WHERE email=$1 AND list_id=$2", contact.Email, list.ID)
				require.NoError(t, err)
				send(t, payload, http.StatusOK)
				member, err = application.GetContactListRepository().GetContactListByIDs(context.Background(), workspace.ID, contact.Email, list.ID)
				require.NoError(t, err)
				require.Equal(t, domain.ContactListStatusActive, member.Status)
			}
		})
	}

	t.Run("retry recovers failure after event storage", func(t *testing.T) {
		contact, err := factory.CreateContact(workspace.ID)
		require.NoError(t, err)
		message, err := factory.CreateMessageHistory(workspace.ID, testutil.WithMessageHistoryContactEmail(contact.Email), testutil.WithMessageTemplate(template.ID))
		require.NoError(t, err)
		_, err = db.Exec(`CREATE FUNCTION brevo_test_fail_update() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'simulated temporary failure'; END $$;
CREATE TRIGGER brevo_test_fail_update BEFORE UPDATE ON message_history FOR EACH ROW EXECUTE FUNCTION brevo_test_fail_update()`)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = db.Exec(`DROP TRIGGER IF EXISTS brevo_test_fail_update ON message_history; DROP FUNCTION IF EXISTS brevo_test_fail_update()`)
		})
		payload := domain.BrevoWebhookEvent{Event: "delivered", Email: contact.Email, MessageID: "provider-" + message.ID, XMailinCustom: "notifuse_message_id:" + message.ID, EventTime: time.Now().Unix()}
		send(t, payload, http.StatusTooManyRequests)
		var receipts int
		require.NoError(t, db.QueryRow("SELECT count(*) FROM inbound_webhook_events WHERE recipient_email=$1", contact.Email).Scan(&receipts))
		require.Zero(t, receipts)
		_, err = db.Exec(`DROP TRIGGER brevo_test_fail_update ON message_history; DROP FUNCTION brevo_test_fail_update()`)
		require.NoError(t, err)
		send(t, payload, http.StatusOK)
		assert.NotNil(t, fetchMessageByID(t, application, workspace.ID, message.ID).DeliveredAt)
		var count int
		require.NoError(t, db.QueryRow("SELECT count(*) FROM inbound_webhook_events WHERE recipient_email=$1", contact.Email).Scan(&count))
		assert.Equal(t, 1, count)
	})
}
