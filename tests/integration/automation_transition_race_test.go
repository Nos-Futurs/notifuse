package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lithammer/shortuuid/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/repository"
	"github.com/Notifuse/notifuse/internal/service"
	"github.com/Notifuse/notifuse/tests/testutil"
)

// TestAutomationTransitionRace covers the states an automation's row and its installed
// trigger can end up disagreeing in, and the guard that makes the disagreement harmless.
//
// The three transitions each read the row, decide, write the whole row back, and emit DDL,
// with no lock and — before this — no predicate on the write. Two admins acting at once can
// leave a paused automation with its trigger still installed; and Pause alone, dropping the
// trigger before writing the status and with no compensation, could leave a live automation
// with no trigger at all on nothing more than a client disconnect.
//
// Neither state is detectable after the fact: the scheduler and the executor filter on
// status, so nothing is ever sent, while the trigger keeps enrolling contacts whose journeys
// sit frozen until someone re-activates the automation and the whole backlog thaws at once.
// A unit test cannot show this — the enrolment happens inside PostgreSQL, in a function the
// Go code never calls directly.
func TestAutomationTransitionRace(t *testing.T) {
	testutil.SkipIfShort(t)
	testutil.SetupTestEnvironment()
	defer testutil.CleanupTestEnvironment()

	suite := testutil.NewIntegrationTestSuite(t, func(cfg *config.Config) testutil.AppInterface {
		return app.NewApp(cfg)
	})
	defer suite.Cleanup()

	factory := suite.DataFactory
	client := suite.APIClient

	workspace, err := factory.CreateWorkspace()
	require.NoError(t, err)
	workspaceID := workspace.ID

	user, err := factory.CreateUser()
	require.NoError(t, err)
	require.NoError(t, factory.AddUserToWorkspace(user.ID, workspaceID, "owner"))
	require.NoError(t, client.Login(user.Email, "password"))
	client.SetWorkspaceID(workspaceID)

	list, err := factory.CreateList(workspaceID)
	require.NoError(t, err)
	template, err := factory.CreateTemplate(workspaceID)
	require.NoError(t, err)

	workspaceDB, err := factory.GetWorkspaceDB(workspaceID)
	require.NoError(t, err)

	ctx := context.Background()
	const eventKind = "email.opened"

	// --- helpers -----------------------------------------------------------------------

	readBody := func(t *testing.T, resp *http.Response) string {
		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		require.NoError(t, readErr)
		return string(body)
	}

	newAutomation := func(name string) map[string]interface{} {
		automationID := shortuuid.New()
		triggerNodeID := shortuuid.New()
		emailNodeID := shortuuid.New()

		return map[string]interface{}{
			"id":           automationID,
			"workspace_id": workspaceID,
			"name":         name,
			"status":       "draft",
			"list_id":      list.ID,
			"trigger": map[string]interface{}{
				"event_kind": eventKind,
				"frequency":  "once",
			},
			"root_node_id": triggerNodeID,
			"nodes": []map[string]interface{}{
				{
					"id":            triggerNodeID,
					"automation_id": automationID,
					"type":          "trigger",
					"config":        map[string]interface{}{},
					"next_node_id":  emailNodeID,
					"position":      map[string]interface{}{"x": 0, "y": 0},
				},
				{
					"id":            emailNodeID,
					"automation_id": automationID,
					"type":          "email",
					"config":        map[string]interface{}{"template_id": template.ID},
					"position":      map[string]interface{}{"x": 0, "y": 100},
				},
			},
			"stats": map[string]interface{}{"enrolled": 0, "completed": 0, "exited": 0, "failed": 0},
		}
	}

	// activateLive creates the automation and activates it, so the trigger is installed by
	// the same code path production uses.
	activateLive := func(t *testing.T, name string) string {
		payload := newAutomation(name)
		automationID := payload["id"].(string)

		resp, createErr := client.CreateAutomation(map[string]interface{}{
			"workspace_id": workspaceID,
			"automation":   payload,
		})
		require.NoError(t, createErr)
		require.Equalf(t, http.StatusCreated, resp.StatusCode, "CreateAutomation: %s", readBody(t, resp))

		resp, activateErr := client.ActivateAutomation(map[string]interface{}{
			"workspace_id":  workspaceID,
			"automation_id": automationID,
		})
		require.NoError(t, activateErr)
		require.Equalf(t, http.StatusOK, resp.StatusCode, "ActivateAutomation: %s", readBody(t, resp))
		return automationID
	}

	pause := func(t *testing.T, automationID string) (int, string) {
		resp, pauseErr := client.PauseAutomation(map[string]interface{}{
			"workspace_id":  workspaceID,
			"automation_id": automationID,
		})
		require.NoError(t, pauseErr)
		return resp.StatusCode, readBody(t, resp)
	}

	triggerName := func(automationID string) string {
		// PostgreSQL folds unquoted identifiers to lower case, so the catalog name is the
		// lower-cased form of the mixed-case shortuuid used in the CREATE TRIGGER DDL.
		return strings.ToLower("automation_trigger_" + strings.ReplaceAll(automationID, "-", ""))
	}

	triggerInstalled := func(t *testing.T, automationID string) bool {
		var installed bool
		require.NoError(t, workspaceDB.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM pg_trigger
				WHERE tgrelid = to_regclass('contact_timeline')
				  AND NOT tgisinternal
				  AND tgname = $1
			)`, triggerName(automationID)).Scan(&installed))
		return installed
	}

	storedStatus := func(t *testing.T, automationID string) string {
		var status string
		require.NoError(t, workspaceDB.QueryRowContext(ctx,
			`SELECT status FROM automations WHERE id = $1`, automationID).Scan(&status))
		return status
	}

	enrolledStat := func(t *testing.T, automationID string) int {
		var enrolled int
		require.NoError(t, workspaceDB.QueryRowContext(ctx,
			`SELECT COALESCE((stats->>'enrolled')::int, 0) FROM automations WHERE id = $1`,
			automationID).Scan(&enrolled))
		return enrolled
	}

	countRows := func(t *testing.T, query string, args ...interface{}) int {
		var count int
		require.NoError(t, workspaceDB.QueryRowContext(ctx, query, args...).Scan(&count))
		return count
	}

	startEvents := func(t *testing.T, automationID string) int {
		return countRows(t, `SELECT COUNT(*) FROM contact_timeline
			WHERE kind = 'automation.start' AND entity_id = $1`, automationID)
	}

	triggerLogRows := func(t *testing.T, automationID string) int {
		return countRows(t, `SELECT COUNT(*) FROM automation_trigger_log WHERE automation_id = $1`, automationID)
	}

	journeys := func(t *testing.T, automationID string) int {
		return countRows(t, `SELECT COUNT(*) FROM contact_automations WHERE automation_id = $1`, automationID)
	}

	// fire inserts the event the automation triggers on. The enrolment, if any, is written
	// by automation_enroll_contact inside this very insert, so once it returns the answer is
	// final and a "did not enrol" assertion needs no waiting.
	fire := func(t *testing.T, email string) {
		require.NoError(t, factory.CreateContactTimelineEvent(workspaceID, email, eventKind,
			map[string]interface{}{"at": time.Now().UTC().Format(time.RFC3339)}))
	}

	newEmail := func() string { return strings.ToLower(shortuuid.New()) + "@example.com" }

	t.Run("UnknownAutomation", func(t *testing.T) {
		draft := newAutomation("not stored")
		id := draft["id"].(string)
		req := map[string]any{"workspace_id": workspaceID, "automation_id": id}
		check := func(resp *http.Response, err error) {
			t.Helper()
			require.NoError(t, err)
			assert.Equal(t, http.StatusNotFound, resp.StatusCode, readBody(t, resp))
		}
		check(client.GetAutomation(id))
		check(client.UpdateAutomation(map[string]any{"workspace_id": workspaceID, "automation": draft}))
		check(client.DeleteAutomation(req))
		check(client.ActivateAutomation(req))
		check(client.PauseAutomation(req))
	})
	t.Run("CustomEventOnlyEnrolsOnInsert", func(t *testing.T) {
		draft := newAutomation("purchase")
		id := draft["id"].(string)
		draft["trigger"] = map[string]any{"event_kind": "custom_event", "custom_event_name": "purchase", "frequency": "every_time"}
		resp, err := client.CreateAutomation(map[string]any{"workspace_id": workspaceID, "automation": draft})
		require.NoError(t, err)
		require.Equal(t, 201, resp.StatusCode, readBody(t, resp))
		resp, err = client.ActivateAutomation(map[string]any{"workspace_id": workspaceID, "automation_id": id})
		require.NoError(t, err)
		require.Equal(t, 200, resp.StatusCode, readBody(t, resp))
		email := newEmail()
		for i, op := range []string{"insert", "update", "delete", "update", "insert"} {
			_, err = workspaceDB.Exec(`INSERT INTO contact_timeline(email,operation,entity_type,kind,changes,created_at)
 VALUES($1,$2,'custom_event','custom_event.purchase','{}',now())`, email, op)
			require.NoError(t, err)
			require.Equal(t, []int{1, 1, 1, 1, 2}[i], enrolledStat(t, id))
		}
		_, err = workspaceDB.Exec(`INSERT INTO custom_events(event_name,external_id,email,properties,occurred_at) VALUES('purchase','sale-1',$1,'{"items":[{"name":"oak"}]}',now())`, email)
		require.NoError(t, err)
		_, err = workspaceDB.Exec(`UPDATE custom_events SET properties='{}' WHERE external_id='sale-1'`)
		require.NoError(t, err)
		require.Equal(t, 3, enrolledStat(t, id))
		var item string
		require.NoError(t, workspaceDB.QueryRow(`SELECT context #>> '{trigger,properties,items,0,name}' FROM contact_automations WHERE automation_id=$1 AND context #>> '{trigger,external_id}'='sale-1'`, id).Scan(&item))
		require.Equal(t, "oak", item)
		_, err = workspaceDB.Exec(`INSERT INTO custom_events(event_name,external_id,email,properties,occurred_at)
 SELECT 'purchase','batch-'||n,$1,'{}',now() FROM generate_series(1,100) n`, email)
		require.NoError(t, err)
		require.Equal(t, 103, enrolledStat(t, id))
	})

	// --- the residual states -----------------------------------------------------------

	// Each case leaves the trigger installed and moves the row out from under it — exactly
	// what the interleavings produce — then fires the event the trigger listens for.
	t.Run("GhostTriggerDoesNotEnrol", func(t *testing.T) {
		cases := []struct {
			name    string
			corrupt string
		}{
			{
				// Update's row write commits, Pause drops the trigger, Update reinstalls it,
				// Pause writes 'paused'.
				name:    "paused row with the trigger still installed",
				corrupt: `UPDATE automations SET status = 'paused' WHERE id = $1`,
			},
			{
				// The mirror interleaving against Activate: Update writes back the draft
				// status it read while the trigger Activate installed stays behind.
				name:    "draft row with the trigger still installed",
				corrupt: `UPDATE automations SET status = 'draft' WHERE id = $1`,
			},
			{
				// DeleteTx drops the trigger with its error discarded, so a failed drop
				// leaves a soft-deleted automation still enrolling.
				name:    "soft-deleted row with the trigger still installed",
				corrupt: `UPDATE automations SET deleted_at = NOW() WHERE id = $1`,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				automationID := activateLive(t, tc.name)
				require.True(t, triggerInstalled(t, automationID), "activation must install the trigger")

				_, execErr := workspaceDB.ExecContext(ctx, tc.corrupt, automationID)
				require.NoError(t, execErr)
				require.True(t, triggerInstalled(t, automationID), "the trigger must still be installed for this test to mean anything")

				fire(t, newEmail())

				assert.Equal(t, 0, journeys(t, automationID), "no contact may be enrolled")
				assert.Equal(t, 0, startEvents(t, automationID), "no automation.start event may be written")
				assert.Equal(t, 0, enrolledStat(t, automationID), "the enrolled stat may not move")
				// Permanent and never cleaned up: a ghost 'once' row would bar that contact
				// from the automation for good once it is live again.
				assert.Equal(t, 0, triggerLogRows(t, automationID), "no dedup row may be recorded")
			})
		}
	})

	// The guard must gate on the automation, not on the event: a live automation still
	// enrols exactly as before.
	t.Run("LiveAutomationStillEnrols", func(t *testing.T) {
		automationID := activateLive(t, "live automation")
		email := newEmail()

		fire(t, email)

		enrollment, findErr := factory.FindContactAutomation(workspaceID, automationID, email)
		require.NoError(t, findErr)
		require.NotNil(t, enrollment, "a live automation must still enrol")
		assert.Equal(t, domain.ContactAutomationStatusActive, enrollment.Status)
		assert.Equal(t, 1, startEvents(t, automationID))
		assert.Equal(t, 1, enrolledStat(t, automationID))
		assert.Equal(t, 1, triggerLogRows(t, automationID), "frequency 'once' still records its dedup row")
	})

	t.Run("ConcurrentOnceAndReply", func(t *testing.T) {
		id := activateLive(t, "simultaneous events")
		email := newEmail()
		_, err := workspaceDB.Exec("UPDATE automations SET exit_on_reply=true WHERE id=$1", id)
		require.NoError(t, err)
		done := make(chan error, 8)
		for range 8 {
			go func() {
				_, err := workspaceDB.Exec("SELECT automation_enroll_contact(id,$2,root_node_id,'once') FROM automations WHERE id=$1", id, email)
				done <- err
			}()
		}
		for range 8 {
			require.NoError(t, <-done)
		}
		require.Equal(t, 1, enrolledStat(t, id))
		_, err = workspaceDB.Exec("UPDATE contact_automations SET context='[]' WHERE automation_id=$1", id)
		require.NoError(t, err)
		repo := repository.NewAutomationRepositoryWithDB(workspaceDB, nil)
		ca, err := repo.GetContactAutomationByEmail(ctx, workspaceID, id, email)
		require.NoError(t, err)
		require.NotNil(t, ca.Context)
		type outcome struct {
			won bool
			err error
		}
		results := make(chan outcome, 8)
		for range 8 {
			go func() { won, err := repo.ClaimJourney(ctx, workspaceID, ca); results <- outcome{won, err} }()
		}
		wins := 0
		for range 8 {
			result := <-results
			require.NoError(t, result.err)
			if result.won {
				wins++
			}
		}
		require.Equal(t, 1, wins)
		_, err = workspaceDB.Exec("UPDATE contact_automations SET scheduled_at=now()-interval '1 second' WHERE id=$1", ca.ID)
		require.NoError(t, err)
		stale, err := repo.ClaimJourney(ctx, workspaceID, ca)
		require.NoError(t, err)
		require.False(t, stale)
		recovered, err := repo.GetContactAutomationByEmail(ctx, workspaceID, id, email)
		require.NoError(t, err)
		won, err := repo.ClaimJourney(ctx, workspaceID, recovered)
		require.NoError(t, err)
		require.True(t, won)
		for _, expected := range []int{1, 0} {
			n, err := repo.ExitContactJourneysOnReply(ctx, workspaceID, email, &id, "replied", time.Now().Add(time.Hour))
			require.NoError(t, err)
			require.Equal(t, expected, n)
		}
		var exited int
		require.NoError(t, workspaceDB.QueryRow("SELECT (stats->>'exited')::int FROM automations WHERE id=$1", id).Scan(&exited))
		require.Equal(t, 1, exited)
	})

	t.Run("CurrentPositionAndRetryStats", func(t *testing.T) {
		id := activateLive(t, "step counters")
		email := newEmail()
		fire(t, email)
		repo := repository.NewAutomationRepositoryWithDB(workspaceDB, nil)
		a, err := repo.GetByID(ctx, workspaceID, id)
		require.NoError(t, err)
		ca, err := repo.GetContactAutomationByEmail(ctx, workspaceID, id, email)
		require.NoError(t, err)
		step := a.Nodes[1].ID
		get := func(extra map[string]string, code int) domain.StepReport {
			t.Helper()
			extra["automation_id"] = id
			resp, err := client.Get("/api/automations.nodeStats", extra)
			require.NoError(t, err)
			body := readBody(t, resp)
			require.Equal(t, code, resp.StatusCode, body)
			var report domain.StepReport
			require.NoError(t, json.Unmarshal([]byte(body), &report))
			return report
		}
		get(map[string]string{"since": "bad"}, 400)
		report := get(map[string]string{}, 200)
		require.EqualValues(t, 1, report.Nodes[a.RootNodeID].InProgress)
		_, err = workspaceDB.Exec("UPDATE contact_automations SET current_node_id=$2 WHERE id=$1", ca.ID, step)
		require.NoError(t, err)
		for _, action := range []string{"failed", "failed", "completed"} {
			_, err = workspaceDB.Exec(`INSERT INTO automation_node_executions(id,contact_automation_id,automation_id,node_id,node_type,action,output)
 VALUES(gen_random_uuid(),$1,$2,$3,'email',$4,'{"message_id":"cancelled"}')`, ca.ID, id, step, action)
			require.NoError(t, err)
			report = get(map[string]string{}, 200)
			require.EqualValues(t, 0, report.Nodes[a.RootNodeID].InProgress)
			require.EqualValues(t, 1, report.Nodes[step].Visits)
			if action == "failed" {
				require.EqualValues(t, 1, report.Nodes[step].Retrying)
			}
		}
		require.EqualValues(t, 2, report.Nodes[step].FailedAttempts)
		require.EqualValues(t, 1, report.Nodes[step].Email.NotSent)
		historical := get(map[string]string{"since": "2020-01-01T00:00:00Z", "until": "2021-01-01T00:00:00Z"}, 200)
		require.EqualValues(t, 0, historical.Nodes[step].Visits)
		require.EqualValues(t, 1, historical.Nodes[step].InProgress)
		restricted, err := repo.StepReport(ctx, workspaceID, a, nil, nil, false)
		require.NoError(t, err)
		require.Nil(t, restricted.Nodes[step].Email)
	})

	t.Run("VerifiedLinks", func(t *testing.T) {
		draft := newAutomation("link")
		id := draft["id"].(string)
		draft["trigger"] = map[string]any{"event_kind": "email.link_clicked", "frequency": "every_time", "template_id": template.ID, "link_url": "ITEM_"}
		resp, err := client.CreateAutomation(map[string]any{"workspace_id": workspaceID, "automation": draft})
		require.NoError(t, err)
		require.Equal(t, 201, resp.StatusCode, readBody(t, resp))
		resp, err = client.ActivateAutomation(map[string]any{"workspace_id": workspaceID, "automation_id": id})
		require.NoError(t, err)
		require.Equal(t, 200, resp.StatusCode, readBody(t, resp))
		email := newEmail()
		_, err = factory.CreateContact(workspaceID, func(c *domain.Contact) { c.Email = email })
		require.NoError(t, err)
		m, err := factory.CreateMessageHistory(workspaceID, testutil.WithMessageTemplate(template.ID), testutil.WithMessageHistoryContactEmail(email))
		require.NoError(t, err)
		history := suite.ServerManager.GetApp().GetMessageHistoryRepository()
		hit := func(c context.Context, path string) error {
			return history.SetClicked(c, workspaceID, m.ID, time.Now().UTC(), "https://shop.example.org/"+path)
		}
		require.NoError(t, hit(ctx, "item_1"))
		verified := domain.VerifiedClick(ctx)
		require.NoError(t, hit(verified, "itemX1"))
		require.Equal(t, 0, enrolledStat(t, id))
		results := make(chan error, 8)
		for range 8 {
			go func() { results <- hit(verified, "item_1") }()
		}
		for range 8 {
			require.NoError(t, <-results)
		}
		require.Equal(t, 1, enrolledStat(t, id))
		require.NoError(t, hit(verified, "item_2"))
		require.Equal(t, 2, enrolledStat(t, id))
		_, err = workspaceDB.Exec("UPDATE message_history SET automation_id=$1 WHERE id=$2", id, m.ID)
		require.NoError(t, err)
		require.NoError(t, hit(verified, "item_3"))
		require.Equal(t, 2, enrolledStat(t, id))
	})

	// --- the transitions ---------------------------------------------------------------

	t.Run("PauseLeavesNoTriggerInstalled", func(t *testing.T) {
		automationID := activateLive(t, "pause end state")

		status, body := pause(t, automationID)
		require.Equalf(t, http.StatusOK, status, "PauseAutomation: %s", body)

		assert.Equal(t, string(domain.AutomationStatusPaused), storedStatus(t, automationID))
		assert.False(t, triggerInstalled(t, automationID), "a completed pause must leave no trigger behind")
	})

	// Pause writes the status first and drops second, so an interrupted pause leaves the
	// trigger installed. Retrying must be able to finish the job — otherwise the only way to
	// clear the orphan would be to activate the automation again first.
	t.Run("PauseRepairsOrphanTrigger", func(t *testing.T) {
		automationID := activateLive(t, "orphan trigger repair")
		_, execErr := workspaceDB.ExecContext(ctx,
			`UPDATE automations SET status = 'paused' WHERE id = $1`, automationID)
		require.NoError(t, execErr)
		require.True(t, triggerInstalled(t, automationID))

		status, body := pause(t, automationID)
		require.Equalf(t, http.StatusOK, status, "PauseAutomation: %s", body)

		assert.Equal(t, string(domain.AutomationStatusPaused), storedStatus(t, automationID))
		assert.False(t, triggerInstalled(t, automationID), "a retried pause must drop the orphan trigger")
	})

	// The predicate against a real database, where a sqlmock test can only assert the SQL it
	// was handed back: a write computed from a row another transition has already moved must
	// not land at all.
	t.Run("UpdateIfStatusRejectsStaleStatus", func(t *testing.T) {
		automationID := activateLive(t, "optimistic lock")

		repo := repository.NewAutomationRepositoryWithDB(
			workspaceDB, service.NewAutomationTriggerGenerator(service.NewQueryBuilder()))

		stored, getErr := repo.GetByID(ctx, workspaceID, automationID)
		require.NoError(t, getErr)
		require.Equal(t, domain.AutomationStatusLive, stored.Status)

		stored.Status = domain.AutomationStatusPaused
		updated, updateErr := repo.UpdateIfStatus(ctx, workspaceID, stored, domain.AutomationStatusLive)
		require.NoError(t, updateErr)
		assert.True(t, updated, "the write must land while the stored status still matches")
		assert.Equal(t, string(domain.AutomationStatusPaused), storedStatus(t, automationID))

		// Now replay the same stale decision, as a second admin's request would.
		stale := *stored
		stale.Name = "written from a stale read"
		stale.Status = domain.AutomationStatusLive
		updated, updateErr = repo.UpdateIfStatus(ctx, workspaceID, &stale, domain.AutomationStatusLive)
		require.NoError(t, updateErr, "losing the race is an outcome, not a failure")
		assert.False(t, updated)

		var name, status string
		require.NoError(t, workspaceDB.QueryRowContext(ctx,
			`SELECT name, status FROM automations WHERE id = $1`, automationID).Scan(&name, &status))
		assert.Equal(t, string(domain.AutomationStatusPaused), status, "the status must not be resurrected")
		assert.NotEqual(t, "written from a stale read", name, "no field of a stale write may land")
	})

	// The invariant that has to survive every interleaving. Which admin wins is not the
	// product's business — but a contact may only ever be enrolled by an automation whose
	// stored status says it is running.
	t.Run("ConcurrentUpdateAndPause", func(t *testing.T) {
		for i := 0; i < 5; i++ {
			t.Run(fmt.Sprintf("round-%d", i), func(t *testing.T) {
				automationID := activateLive(t, fmt.Sprintf("concurrent round %d", i))

				edited := newAutomation("edited concurrently")
				edited["id"] = automationID
				// A changed event kind is a changed trigger, which is what makes Update
				// regenerate the DDL and collide with the drop.
				edited["trigger"] = map[string]interface{}{
					"event_kind": eventKind,
					"frequency":  "once",
					"conditions": map[string]interface{}{
						"kind": "leaf",
						"leaf": map[string]interface{}{
							"table": "contacts",
							"contacts": map[string]interface{}{
								"filters": []map[string]interface{}{{
									"field_name":    "country",
									"field_type":    "string",
									"operator":      "equals",
									"string_values": []string{"US"},
								}},
							},
						},
					},
				}

				var wg sync.WaitGroup
				wg.Add(2)
				go func() {
					defer wg.Done()
					resp, updateErr := client.UpdateAutomation(map[string]interface{}{
						"workspace_id": workspaceID,
						"automation":   edited,
					})
					if updateErr == nil {
						resp.Body.Close()
					}
				}()
				go func() {
					defer wg.Done()
					resp, pauseErr := client.PauseAutomation(map[string]interface{}{
						"workspace_id":  workspaceID,
						"automation_id": automationID,
					})
					if pauseErr == nil {
						resp.Body.Close()
					}
				}()
				wg.Wait()

				email := newEmail()
				fire(t, email)

				enrollment, findErr := factory.FindContactAutomation(workspaceID, automationID, email)
				require.NoError(t, findErr)

				if storedStatus(t, automationID) == string(domain.AutomationStatusLive) {
					assert.NotNil(t, enrollment, "a live automation must still enrol after the race")
					return
				}
				assert.Nil(t, enrollment, "an automation that is not live may not enrol, whatever the trigger's state")
				assert.Equal(t, 0, startEvents(t, automationID))
				assert.Equal(t, 0, triggerLogRows(t, automationID))
			})
		}
	})
}
