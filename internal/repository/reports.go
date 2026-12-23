package repository

import (
	"context"
	"database/sql"
	"github.com/Notifuse/notifuse/internal/domain"
	"strings"
)

type usageSource struct {
	permission       domain.PermissionResource
	key, kind, query string
}

var sources = []usageSource{
	{domain.PermissionResourceBroadcasts, "broadcasts", "broadcast", `SELECT id,name,status,COALESCE(NULLIF(winning_template,''),variant->>'template_id') AS template FROM broadcasts
 CROSS JOIN LATERAL jsonb_array_elements(test_settings->'variations') AS variant
 WHERE status NOT IN ('failed','cancelled','processed')`},
	{domain.PermissionResourceTransactional, "transactional_notifications", "transactional_notification", `SELECT id,name,'' AS status,channels#>>'{email,template_id}' AS template FROM transactional_notifications WHERE deleted_at IS NULL`},
	{domain.PermissionResourceAutomations, "automations", "automation", `SELECT id,name,status,node#>>'{config,template_id}' AS template FROM automations
 CROSS JOIN LATERAL jsonb_array_elements(nodes) AS node WHERE deleted_at IS NULL AND node->>'type'='email'`},
	{domain.PermissionResourceLists, "lists", "list", `SELECT id,name,'' AS status,double_optin_template->>'id' AS template FROM lists WHERE deleted_at IS NULL AND is_double_optin`},
}

// Build only branches the caller may see. DISTINCT counts a resource once even
// when several steps or variations refer to the same template.
func TemplateUsage(ctx context.Context, db *sql.DB, access *domain.UserWorkspace, id string) (map[string]any, error) {
	counts := map[string]map[string]int{}
	refs := []map[string]string{}
	hidden := []string{}
	result := map[string]any{"usage": counts}
	if id != "" {
		result["references"] = refs
	}
	var queries []string
	for _, s := range sources {
		if !access.HasPermission(s.permission, domain.PermissionTypeRead) {
			hidden = append(hidden, s.key)
			continue
		}
		queries = append(queries, "SELECT DISTINCT '"+s.key+"' AS category,'"+s.kind+"' AS kind,id,name,status,template FROM ("+s.query+") entries WHERE template<>'' AND ($1='' OR template=$1)")
	}
	result["hidden_types"] = hidden
	if len(queries) == 0 {
		return result, nil
	}
	rows, err := db.QueryContext(ctx, strings.Join(queries, " UNION ALL ")+" ORDER BY category,name,id", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var category, kind, key, name, status, template string
		if err = rows.Scan(&category, &kind, &key, &name, &status, &template); err != nil {
			return nil, err
		}
		if counts[template] == nil {
			counts[template] = map[string]int{}
			for _, s := range sources {
				if access.HasPermission(s.permission, domain.PermissionTypeRead) {
					counts[template][s.key] = 0
				}
			}
		}
		counts[template][category]++
		if id != "" {
			ref := map[string]string{"type": kind, "id": key, "name": name}
			if status != "" {
				ref["status"] = status
			}
			refs = append(refs, ref)
		}
	}
	if id != "" {
		result["references"] = refs
	}
	return result, rows.Err()
}

func PostCounts(ctx context.Context, db *sql.DB, p domain.ListBlogPostsRequest) (map[string]any, error) {
	rows, err := db.QueryContext(ctx, `WITH visible AS (
 SELECT category_id,published_at, (($1='' OR category_id=nullif($1,'')::uuid) AND
 ($2='' OR strpos(lower(settings->>'title'),lower($2))>0)) AS matches FROM blog_posts WHERE deleted_at IS NULL
 ) SELECT coalesce(category_id::text,''),count(*),count(*) FILTER(WHERE matches),
 count(published_at) FILTER(WHERE matches),count(*) FILTER(WHERE matches AND published_at>now() AT TIME ZONE 'UTC')
 FROM visible GROUP BY category_id`, p.CategoryID, p.Search)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byCategory := map[string]int{}
	var all, total, published, scheduled int
	for rows.Next() {
		var key string
		var n, m, pub, future int
		if err = rows.Scan(&key, &n, &m, &pub, &future); err != nil {
			return nil, err
		}
		if key != "" {
			byCategory[key] = n
		}
		all += n
		total += m
		published += pub
		scheduled += future
	}
	return map[string]any{"all_total": all, "total": total, "published": published, "scheduled": scheduled, "draft": total - published, "by_category": byCategory}, rows.Err()
}
