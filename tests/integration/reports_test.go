package integration

import (
	"context"
	"encoding/json"
	"github.com/Notifuse/notifuse/config"
	"github.com/Notifuse/notifuse/internal/app"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/Notifuse/notifuse/internal/repository"
	"github.com/Notifuse/notifuse/internal/service"
	"github.com/Notifuse/notifuse/tests/testutil"
	"github.com/stretchr/testify/require"
	"net/http"
	"testing"
	"time"
)

func TestWorkspaceReports(t *testing.T) {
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
	db, err := suite.DBManager.GetWorkspaceDB(ws.ID)
	require.NoError(t, err)

	decode := func(res *http.Response, e error) map[string]any {
		require.NoError(t, e)
		defer res.Body.Close()
		var reply map[string]any
		require.NoError(t, json.NewDecoder(res.Body).Decode(&reply))
		require.Equal(t, 200, res.StatusCode, reply)
		return reply
	}
	get := func(op, filters string) map[string]any {
		return decode(client.Get("/api/" + op + "?workspace_id=" + ws.ID + filters))
	}
	list, err := f.CreateList(ws.ID)
	require.NoError(t, err)
	for _, state := range []domain.ContactListStatus{"active", "unsubscribed"} {
		c, e := f.CreateContact(ws.ID)
		require.NoError(t, e)
		_, e = f.CreateContactList(ws.ID, func(m *domain.ContactList) { m.ListID = list.ID; m.Email = c.Email; m.Status = state })
		require.NoError(t, e)
	}
	count := decode(client.Post("/api/broadcasts.estimateAudience", map[string]any{"workspace_id": ws.ID, "audience": map[string]string{"list": list.ID}}))
	require.EqualValues(t, 1, count["count"])
	_, err = f.CreateBroadcast(ws.ID, func(b *domain.Broadcast) {
		winner := "green"
		b.WinningTemplate = &winner
		b.Status = domain.BroadcastStatusWinnerSelected
		b.TestSettings.Variations = []domain.BroadcastVariation{{TemplateID: "green"}, {TemplateID: "red"}}
	})
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE lists SET is_double_optin=true,double_optin_template='{"id":"green","version":2}' WHERE id=$1`, list.ID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO transactional_notifications(id,name,channels) VALUES('welcome','Welcome','{"email":{"template_id":"green"}}');
 INSERT INTO blog_posts(slug,settings,published_at) VALUES('future','{"title":"100% Future"}',now()+interval '1 day'),('draft','{"title":"1000 drafts"}',null)`)
	require.NoError(t, err)
	summary := get("broadcasts.list", "&status=draft&with_status_counts=true")
	require.EqualValues(t, 0, summary["total_count"])
	require.EqualValues(t, 1, summary["status_counts"].(map[string]any)["winner_selected"])
	require.EqualValues(t, 0, get("broadcasts.list", "&started_after=2030-01-01T00:00:00Z")["total_count"])
	usage := get("templates.usage", "&template_id=green")
	require.Len(t, usage["references"], 3)
	require.Empty(t, get("templates.usage", "&template_id=red")["references"])
	hidden, e := repository.TemplateUsage(t.Context(), db, &domain.UserWorkspace{}, "green")
	require.NoError(t, e)
	require.Len(t, hidden["hidden_types"], 4)
	require.Empty(t, hidden["references"])
	page := get("blogPosts.list", "&limit=1&page=2")
	require.Equal(t, page["posts"], get("blogPosts.list", "&limit=1&offset=1")["posts"])
	require.Equal(t, "draft", page["posts"].([]any)[0].(map[string]any)["slug"])
	counts := get("blogPosts.counts", "&search=100%25")
	require.EqualValues(t, 2, counts["all_total"])
	require.EqualValues(t, 1, counts["scheduled"])
	require.EqualValues(t, 1, counts["total"])
	require.EqualValues(t, 1, get("blogPosts.list", "&status=scheduled&search=FUTURE")["total_count"])
	require.EqualValues(t, 0, get("messages.count", "&origin=other")["total"])
	wr := suite.ServerManager.GetApp().GetWorkspaceRepository()
	posts := repository.NewBlogPostRepository(wr)
	blog := service.NewBlogService(nil, repository.NewBlogCategoryRepository(wr), posts, nil, wr, nil, nil, nil, nil)
	blogctx := context.WithValue(t.Context(), domain.WorkspaceIDKey, ws.ID)
	_, err = db.Exec(`INSERT INTO blog_categories(slug,updated_at) VALUES('books',now()-interval '2 days');
 UPDATE blog_posts SET category_id=(SELECT id FROM blog_categories WHERE slug='books'),updated_at=now()-interval '1 day',published_at=(now() AT TIME ZONE 'UTC')+interval '2 minutes' WHERE slug='future'`)
	require.NoError(t, err)
	result, err := blog.ListPublicPosts(blogctx, &domain.ListBlogPostsRequest{})
	require.NoError(t, err)
	require.Empty(t, result.Posts)
	_, err = blog.GetPublicPostByCategoryAndSlug(blogctx, "books", "future")
	require.Error(t, err)
	cutoff := blog.BlogCacheUntil(blogctx, ws.ID)
	require.WithinDuration(t, time.Now().Add(2*time.Minute), cutoff, 10*time.Second)
	_, err = db.Exec("UPDATE blog_posts SET published_at=(now() AT TIME ZONE 'UTC')-interval '1 minute' WHERE slug='future'")
	require.NoError(t, err)
	result, err = blog.ListPublicPosts(blogctx, &domain.ListBlogPostsRequest{})
	require.NoError(t, err)
	require.Len(t, result.Posts, 1)
	_, err = blog.GetPublicPostByCategoryAndSlug(blogctx, "books", "future")
	require.NoError(t, err)
	modified, _, err := posts.GetFeedFingerprint(blogctx, nil, 10)
	require.NoError(t, err)
	require.WithinDuration(t, time.Now().Add(-time.Minute), modified, 10*time.Second)
	for _, path := range []string{"templates.usage?template_id=%00", "blogPosts.list?page=0", "blogPosts.list?page=2&offset=1", "blogPosts.list?category_id=bad", "blogPosts.list?search=%FF", "messages.count?origin=unknown"} {
		res, e := client.Get("/api/" + path + "&workspace_id=" + ws.ID)
		require.NoError(t, e)
		res.Body.Close()
		require.Equal(t, 400, res.StatusCode, path)
	}
}
