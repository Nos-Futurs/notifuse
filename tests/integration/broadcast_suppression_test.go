package integration

import (
	"context"
	"encoding/json"
	"github.com/Notifuse/notifuse/internal/migrations"
	"github.com/Notifuse/notifuse/internal/service"
	"testing"
	"time"

	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
)

func TestBroadcastSuppression(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	f := suite.DataFactory
	ws, err := f.CreateWorkspace()
	require.NoError(t, err)
	list, err := f.CreateList(ws.ID)
	require.NoError(t, err)
	repo := suite.ServerManager.GetApp().GetContactRepository()
	db, err := suite.DBManager.GetWorkspaceDB(ws.ID)
	require.NoError(t, err)
	for _, status := range []domain.ContactListStatus{"active", "unsubscribed", "bounced", "complained"} {
		c, err := f.CreateContact(ws.ID)
		require.NoError(t, err)
		_, err = f.CreateContactList(ws.ID, func(m *domain.ContactList) { m.ListID = list.ID; m.Email = c.Email; m.Status = status })
		require.NoError(t, err)
		if status == "bounced" || status == "complained" {
			require.NoError(t, f.UpdateContactListStatus(ws.ID, c.Email, list.ID, "unsubscribed"))
			var actual string
			require.NoError(t, db.QueryRow("SELECT status FROM contact_lists WHERE email=$1 AND list_id=$2", c.Email, list.ID).Scan(&actual))
			require.Equal(t, string(status), actual)
		}
	}
	ctx := context.Background()
	// Exercise the additive migration on the isolated suite database with existing contacts.
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = tx.Exec("ALTER TABLE contact_lists DROP COLUMN confirmation_requested_at")
	require.NoError(t, err)
	migration := &migrations.MembershipMigration{}
	for range 2 {
		require.NoError(t, migration.UpdateWorkspace(ctx, suite.Config, ws, tx))
	}
	require.NoError(t, tx.Commit())
	memberships := suite.ServerManager.GetApp().GetContactListRepository()
	contact, err := f.CreateContact(ws.ID)
	require.NoError(t, err)
	_, err = f.CreateContactList(ws.ID, func(m *domain.ContactList) { m.ListID = list.ID; m.Email = contact.Email; m.Status = "pending" })
	require.NoError(t, err)
	type attempt struct {
		won bool
		err error
	}
	attempts := make(chan attempt, 8)
	for range cap(attempts) {
		go func() {
			won, err := memberships.ReserveConfirmation(ctx, ws.ID, contact.Email, list.ID)
			attempts <- attempt{won, err}
		}()
	}
	winners := 0
	for range cap(attempts) {
		a := <-attempts
		require.NoError(t, a.err)
		if a.won {
			winners++
		}
	}
	require.Equal(t, 1, winners)
	_, err = db.Exec("UPDATE contact_lists SET confirmation_requested_at=now()-interval '11 minutes' WHERE email=$1", contact.Email)
	require.NoError(t, err)
	won, err := memberships.ReserveConfirmation(ctx, ws.ID, contact.Email, list.ID)
	require.NoError(t, err)
	require.True(t, won)
	require.NoError(t, memberships.RemoveContactFromList(ctx, ws.ID, contact.Email, list.ID))
	require.NoError(t, f.UpdateContactListStatus(ws.ID, contact.Email, list.ID, "unsubscribed"))
	isolated, err := memberships.SubscriptionHistory(ctx, ws.ID, contact.Email, list.ID)
	require.NoError(t, err)
	require.NotNil(t, isolated.DeletedAt)
	require.Equal(t, domain.ContactListStatusUnsubscribed, isolated.Status)
	visible, e := repo.GetContactByEmail(ctx, ws.ID, contact.Email)
	require.NoError(t, e)
	require.Empty(t, visible.ContactLists)
	for op, expected := range map[string]bool{"in": false, "not_in": true} {
		tree := &domain.TreeNode{Kind: "leaf", Leaf: &domain.TreeNodeLeaf{Source: "contact_lists", ContactList: &domain.ContactListCondition{Operator: op, ListID: list.ID}}}
		query, args, e := service.NewQueryBuilder().BuildMembershipSQL(tree)
		require.NoError(t, e)
		var found bool
		require.NoError(t, db.QueryRow("SELECT EXISTS(SELECT FROM ("+query+") candidates WHERE email=$2)", append(args, contact.Email)...).Scan(&found))
		require.Equal(t, expected, found)
	}
	checkReservation := func(allowed bool) {
		_, err = db.Exec("UPDATE contact_lists SET confirmation_requested_at=NULL WHERE email=$1", contact.Email)
		require.NoError(t, err)
		reserved, e := memberships.ReserveConfirmation(ctx, ws.ID, contact.Email, list.ID)
		require.NoError(t, e)
		require.Equal(t, allowed, reserved)
	}
	checkReservation(true)
	require.NoError(t, repo.MarkEmailsAsBounced(ctx, ws.ID, []string{contact.Email}, time.Now()))
	checkReservation(false)
	isolated, err = memberships.SubscriptionHistory(ctx, ws.ID, contact.Email, list.ID)
	require.NoError(t, err)
	require.NotNil(t, isolated.DeletedAt)
	require.Equal(t, domain.ContactListStatusBounced, isolated.Status)
	var emitted int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM contact_timeline WHERE email=$1 AND kind IN ('list.bounced','list.unsubscribed')", contact.Email).Scan(&emitted))
	require.Zero(t, emitted)
	for payload, want := range map[string]int{`{"audience":{}}`: 1, `{"audience":{"exclude_unsubscribed":false}}`: 2} {
		var in domain.CreateBroadcastRequest
		require.NoError(t, json.Unmarshal([]byte(payload), &in))
		in.Audience.List = list.ID
		n, err := repo.CountContactsForBroadcast(context.Background(), ws.ID, in.Audience)
		require.NoError(t, err)
		require.Equal(t, want, n)
		contacts, err := repo.GetContactsForBroadcast(context.Background(), ws.ID, in.Audience, 100, "")
		require.NoError(t, err)
		require.Len(t, contacts, want)
	}
	_, err = db.Exec("INSERT INTO contact_segments(email,segment_id,version,matched_at) SELECT email,segment_id,1,now() FROM contacts CROSS JOIN (VALUES ('a'),('b')) AS segments(segment_id)")
	require.NoError(t, err)
	for _, listID := range []string{"", list.ID} {
		audience := domain.AudienceSettings{List: listID, Segments: []string{"a", "b"}, ExcludeUnsubscribed: true}
		expected := 5
		if listID != "" {
			expected = 1
		}
		count, err := repo.CountContactsForBroadcast(ctx, ws.ID, audience)
		require.NoError(t, err)
		require.Equal(t, expected, count)
		cursor := ""
		seen := map[string]bool{}
		for {
			page, e := repo.GetContactsForBroadcast(ctx, ws.ID, audience, 2, cursor)
			require.NoError(t, e)
			if len(page) == 0 {
				break
			}
			for _, row := range page {
				cursor = row.Contact.Email
				require.False(t, seen[cursor])
				seen[cursor] = true
			}
		}
		require.Len(t, seen, expected)
	}
	t.Run("FeedbackCreatesMissingMembership", func(t *testing.T) {
		temp, err := f.CreateList(ws.ID)
		require.NoError(t, err)
		tpl, err := f.CreateTemplate(ws.ID)
		require.NoError(t, err)
		c, err := f.CreateContact(ws.ID)
		require.NoError(t, err)
		for i, choice := range []string{"unsubscribed", "bounced", "complained", "unsubscribed"} {
			msg, err := f.CreateMessageHistory(ws.ID, testutil.WithMessageHistoryContactEmail(c.Email), testutil.WithMessageTemplate(tpl.ID), func(m *domain.MessageHistory) { m.ListID = &temp.ID })
			require.NoError(t, err)
			_, err = db.Exec("UPDATE message_history SET "+choice+"_at=now() WHERE id=$1", msg.ID)
			require.NoError(t, err)
			var got string
			require.NoError(t, db.QueryRow("SELECT status FROM contact_lists WHERE email=$1 AND list_id=$2", c.Email, temp.ID).Scan(&got))
			if i == 3 {
				choice = "complained"
			}
			require.Equal(t, choice, got)
		}

	})

}

func TestUndoMembership(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	f := suite.DataFactory
	ws, err := f.CreateWorkspace()
	require.NoError(t, err)
	list, err := f.CreateList(ws.ID)
	require.NoError(t, err)
	require.False(t, list.IsPublic)
	c, err := f.CreateContact(ws.ID)
	require.NoError(t, err)
	_, err = f.CreateContactList(ws.ID, func(m *domain.ContactList) { m.ListID = list.ID; m.Email = c.Email; m.Status = "active" })
	require.NoError(t, err)
	db, err := suite.DBManager.GetWorkspaceDB(ws.ID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO webhook_subscriptions (id,name,url,secret,settings,enabled)
 VALUES ('undo','undo','https://example.invalid','local','{"event_types":["list.resubscribed"]}',true)`)
	require.NoError(t, err)
	client := suite.APIClient
	proof := domain.ComputeEmailHMAC(c.Email, ws.Settings.SecretKey)
	leave := func() string {
		res, e := client.Post("/unsubscribe", map[string]any{"wid": ws.ID, "email": c.Email, "email_hmac": proof, "lids": []string{list.ID}})
		require.NoError(t, e)
		defer res.Body.Close()
		require.Equal(t, 200, res.StatusCode)
		var body struct {
			Receipts []domain.UnsubscribeReceipt `json:"unsubscribed_lists"`
		}
		require.NoError(t, json.NewDecoder(res.Body).Decode(&body))
		if len(body.Receipts) == 0 {
			return ""
		}
		require.Equal(t, list.Name, body.Receipts[0].Name)
		return body.Receipts[0].Token
	}
	undo := func(token string) int {
		res, e := client.Post("/resubscribe", domain.UndoRequest{WorkspaceID: ws.ID, Email: c.Email, EmailHMAC: proof, ListID: list.ID, Token: token})
		require.NoError(t, e)
		defer res.Body.Close()
		return res.StatusCode
	}
	t.Run("public opt-outs survive stale links", func(t *testing.T) {
		temp, e := f.CreateList(ws.ID)
		require.NoError(t, e)
		tpl, e := f.CreateTemplate(ws.ID)
		require.NoError(t, e)
		other, e := f.CreateContact(ws.ID)
		require.NoError(t, e)
		msg, e := f.CreateMessageHistory(ws.ID, testutil.WithMessageHistoryContactEmail(other.Email), testutil.WithMessageTemplate(tpl.ID), func(m *domain.MessageHistory) { m.ListID = &temp.ID })
		require.NoError(t, e)
		post := func(addr string) {
			res, e := client.Post("/unsubscribe", map[string]any{"wid": ws.ID, "email": addr, "email_hmac": domain.ComputeEmailHMAC(addr, ws.Settings.SecretKey), "lids": []string{temp.ID}, "mid": msg.ID})
			require.NoError(t, e)
			defer res.Body.Close()
			require.Equal(t, 200, res.StatusCode)
		}
		post(c.Email)
		var n int
		require.NoError(t, db.QueryRow("SELECT count(*) FROM message_history WHERE id=$1 AND unsubscribed_at IS NOT NULL", msg.ID).Scan(&n))
		require.Zero(t, n)
		post(other.Email)
		require.NoError(t, db.QueryRow("SELECT count(*) FROM message_history WHERE id=$1 AND unsubscribed_at IS NOT NULL", msg.ID).Scan(&n))
		require.Equal(t, 1, n)
		_, e = db.Exec("UPDATE contact_lists SET deleted_at=now(),status='bounced' WHERE list_id=$1", temp.ID)
		require.NoError(t, e)
		post(other.Email)
		post("gone@example.org")
		require.NoError(t, db.QueryRow("SELECT count(*) FROM contact_lists WHERE list_id=$1 AND (deleted_at IS NULL OR status!='bounced')", temp.ID).Scan(&n))
		require.Zero(t, n)
		_, e = db.Exec("UPDATE lists SET deleted_at=now() WHERE id=$1", temp.ID)
		require.NoError(t, e)
		post(c.Email)
	})
	first := leave()
	require.NotEmpty(t, first)
	require.Equal(t, 400, undo(first+"x"))
	require.Equal(t, 200, undo(first))
	require.Equal(t, 409, undo(first))
	var n int
	for _, query := range []string{"SELECT count(*) FROM contact_timeline WHERE kind='list.resubscribed'", "SELECT count(*) FROM webhook_deliveries WHERE event_type='list.resubscribed'"} {
		require.NoError(t, db.QueryRow(query).Scan(&n))
		require.Equal(t, 1, n)
	}
	second := leave()
	require.NotEqual(t, first, second)
	require.Equal(t, 400, undo(first))
	_, err = db.Exec("UPDATE contact_lists SET updated_at=now()-interval '31 minutes' WHERE list_id=$1", list.ID)
	require.NoError(t, err)
	var past time.Time
	require.NoError(t, db.QueryRow("SELECT updated_at FROM contact_lists WHERE list_id=$1", list.ID).Scan(&past))
	restored, err := suite.ServerManager.GetApp().GetContactListRepository().RestoreMembership(t.Context(), ws.ID, c.Email, list.ID, past)
	require.NoError(t, err)
	require.False(t, restored)
	require.Empty(t, leave())
	require.NoError(t, f.UpdateContactListStatus(ws.ID, c.Email, list.ID, "complained"))
	require.Equal(t, 409, undo(second))
}

func TestRestoredMembershipEvents(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()
	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface { return app.NewApp(cfg) })
	defer suite.Cleanup()
	f := suite.DataFactory
	ws, err := f.CreateWorkspace()
	require.NoError(t, err)
	list, err := f.CreateList(ws.ID)
	require.NoError(t, err)
	repo := suite.ServerManager.GetApp().GetContactListRepository()
	db, err := suite.DBManager.GetWorkspaceDB(ws.ID)
	require.NoError(t, err)

	c, err := f.CreateContact(ws.ID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO webhook_subscriptions(id,name,url,secret,settings,enabled)
 VALUES('returning','membership','https://example.invalid','local','{"event_types":["list.subscribed","list.removed","list.pending"]}',true)`)
	require.NoError(t, err)
	add := func(status domain.ContactListStatus) {
		require.NoError(t, repo.BulkAddContactsToLists(t.Context(), ws.ID, []string{c.Email}, []string{list.ID}, status))
	}
	remove := func() {
		_, err := db.Exec("UPDATE contact_lists SET deleted_at=clock_timestamp() WHERE email=$1", c.Email)
		require.NoError(t, err)
	}
	add("active")
	remove()
	remove()
	add("active")
	add("active")
	remove()
	add("pending")
	remove()
	add("pending")
	for _, status := range []string{"unsubscribed", "pending"} {
		_, err = db.Exec("UPDATE contact_lists SET status=$2 WHERE email=$1", c.Email, status)
		require.NoError(t, err)
	}
	for kind, want := range map[string]int{"list.removed": 3, "list.subscribed": 2, "list.pending": 3} {
		var timeline, deliveries int
		require.NoError(t, db.QueryRow("SELECT count(*) FROM contact_timeline WHERE email=$1 AND kind=$2", c.Email, kind).Scan(&timeline))
		require.NoError(t, db.QueryRow("SELECT count(*) FROM webhook_deliveries WHERE subscription_id='returning' AND event_type=$1", kind).Scan(&deliveries))
		require.Equal(t, want, timeline, kind)
		require.Equal(t, want, deliveries, kind)
	}
	var previous int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM webhook_deliveries WHERE event_type='list.pending' AND payload->>'previous_status'='unsubscribed'").Scan(&previous))
	require.Equal(t, 1, previous)
}
