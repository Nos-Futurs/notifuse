package assistant

import (
	"context"
	"encoding/json"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"strings"
)

// Both discovery and execution use the same permission predicate. The underlying
// API still checks each operation, including access to the selected record.
func allowedTool(op operation, rights domain.UserPermissions) bool {
	prefix, _, _ := strings.Cut(op.route, ".")
	switch prefix {
	case "index", "analytics":
		return true
	case "overview":
		return rights["workspace"].Read && rights["lists"].Read
	case "blogCategories", "blogPosts":
		prefix = "blog"
	case "timeline", "customEvents":
		prefix = "contacts"
	case "contactLists":
		prefix = "lists"
	case "messages":
		prefix = "message_history"
	}
	r := rights[domain.PermissionResource(prefix)]
	if (op.write && !r.Write) || (!op.write && !r.Read) {
		return false
	}
	switch op.name {
	case "update_template", "update_segment", "update_list", "update_broadcast", "update_blog_post":
		return r.Read
	case "preview_segment":
		return rights["contacts"].Read
	case "get_broadcast_report":
		return rights["message_history"].Read
	case "send_broadcast_to_contact", "send_template_test", "create_transactional_notification":
		return rights["templates"].Read
	case "subscribe_contact_to_list", "remove_contact_from_list", "set_contact_list_status":
		return rights["contacts"].Write
	}
	return true
}

func (g Gateway) discovery(next mcp.MethodHandler) mcp.MethodHandler {
	byName := map[string]operation{}
	for _, op := range catalog() {
		byName[op.name] = op
	}
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		out, err := next(ctx, method, req)
		list, ok := out.(*mcp.ListToolsResult)
		if err != nil || !ok || method != "tools/list" {
			return out, err
		}
		p, _ := ctx.Value(principalKey{}).(principal)
		rows, err := g.DB.QueryContext(ctx, `SELECT m.permissions FROM user_workspaces m JOIN users u ON u.id=m.user_id JOIN workspaces w ON w.id=m.workspace_id LEFT JOIN assistant_controls a ON a.workspace_id=w.id WHERE m.user_id=$1 AND u.type='api_key' AND ($2='' OR w.id=$2) AND NOT coalesce(a.disabled,false)`, p.ID, p.scope)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var grants []domain.UserPermissions
		for rows.Next() {
			var raw []byte
			if err = rows.Scan(&raw); err != nil {
				return nil, err
			}
			var rights domain.UserPermissions
			if json.Unmarshal(raw, &rights) == nil {
				grants = append(grants, rights)
			}
		}
		if err = rows.Err(); err != nil {
			return nil, err
		}
		filtered := *list
		filtered.Tools = []*mcp.Tool{}
		for _, tool := range list.Tools {
			op, known := byName[tool.Name]
			if !known {
				continue
			}
			for _, rights := range grants {
				if allowedTool(op, rights) {
					filtered.Tools = append(filtered.Tools, tool)
					break
				}
			}
		}
		return &filtered, nil
	}
}

func (g Gateway) overview(ctx context.Context, ws string, summary object) *mcp.CallToolResult {
	w, e := g.Workspaces.GetByID(ctx, ws)
	if e != nil {
		return fail("Workspace unavailable")
	}
	providers := object{}
	for role, id := range map[string]string{"marketing": w.Settings.MarketingEmailProviderID, "transactional": w.Settings.TransactionalEmailProviderID} {
		providers[role] = nil
		for _, integration := range w.Integrations {
			if id != "" && integration.ID == id {
				provider := integration.EmailProvider
				senders := []object{}
				for _, s := range provider.Senders {
					senders = append(senders, object{"id": s.ID, "email": s.Email, "name": s.Name, "is_default": s.IsDefault})
				}
				providers[role] = object{"integration_id": id, "kind": provider.Kind, "senders": senders}
				break
			}
		}
	}
	return g.listSummary(ctx, ws, object{"workspace": summary, "timezone": w.Settings.Timezone, "languages": w.Settings.Languages, "email_providers": providers})
}

func (g Gateway) listSummary(ctx context.Context, ws string, summary object) *mcp.CallToolResult {
	db, e := g.Workspaces.GetConnection(ctx, ws)
	if e != nil {
		return fail("Workspace unavailable")
	}
	rows, e := db.QueryContext(ctx, `SELECT l.id,l.name,l.is_public,l.is_double_optin,coalesce(l.description,''),
 count(*) filter(where c.status='active'),count(*) filter(where c.status='pending'),
 count(*) filter(where c.status='unsubscribed'),count(*) filter(where c.status='bounced'),count(*) filter(where c.status='complained')
 FROM lists l LEFT JOIN contact_lists c ON c.list_id=l.id
 WHERE l.deleted_at is null GROUP BY l.id,l.name,l.is_public,l.is_double_optin,l.description ORDER BY l.name,l.id`)
	if e != nil {
		return fail("Lists unavailable")
	}
	defer rows.Close()
	lists := []object{}
	for rows.Next() {
		var id, name string
		var public, optin bool
		var desc string
		var count, pending, unsub, bounced, complained int64
		if rows.Scan(&id, &name, &public, &optin, &desc, &count, &pending, &unsub, &bounced, &complained) != nil {
			return fail("Lists unavailable")
		}
		lists = append(lists, object{"id": id, "name": name, "is_public": public, "is_double_optin": optin, "active_count": count, "description": desc, "stats": object{"active": count, "pending": pending, "unsubscribed": unsub, "bounced": bounced, "complained": complained}})
	}
	if rows.Err() != nil {
		return fail("Lists unavailable")
	}
	summary["lists"] = lists
	return result(summary)
}
