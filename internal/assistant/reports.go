package assistant

import (
	"context"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"strings"
)

// Keep the same status counters for A/B and ordinary broadcasts.
func (g Gateway) broadcastReport(ctx context.Context, p principal, ws string, id any) *mcp.CallToolResult {
	get := func(route string, args object) *mcp.CallToolResult {
		return g.invoke(ctx, p, operation{route: route}, args, ws)
	}
	detail := get("broadcasts.get", object{"id": id})
	if detail.IsError {
		return detail
	}
	b := asObject(asObject(detail.StructuredContent)["broadcast"])
	counts := get("messages.broadcastStats", object{"broadcast_id": id})
	if counts.IsError {
		return counts
	}
	totals := object{}
	for k, v := range asObject(asObject(counts.StructuredContent)["stats"]) {
		totals[strings.TrimPrefix(k, "total_")] = v
	}
	report := object{"broadcast": fields(b, "id name status created_at started_at completed_at"), "totals": totals}
	variations := []any{}
	settings := asObject(b["test_settings"])
	if settings["enabled"] == true {
		tests := get("broadcasts.getTestResults", object{"id": id})
		if tests.IsError {
			return tests
		}
		details := asObject(tests.StructuredContent)
		fill(report, details)
		results := asObject(details["variation_results"])
		choices, _ := settings["variations"].([]any)
		for _, choice := range choices {
			key, _ := asObject(choice)["template_id"].(string)
			if value := results[key]; value != nil {
				variations = append(variations, value)
			}
		}
	}
	report["variations"] = variations
	return result(report)
}

func limitToolOutput(name string, out object) {
	each := func(key string, f func(object)) {
		if records, ok := out[key].([]any); ok {
			for _, item := range records {
				f(asObject(item))
			}
		} else {
			f(asObject(out[key]))
		}
	}
	switch name {
	case "search_messages":
		each("messages", func(row object) {
			for _, key := range []string{"message_data", "channel_options", "attachments", "status_info"} {
				delete(row, key)
			}
			for _, source := range []string{"broadcast", "automation", "transactional_notification"} {
				if row[source+"_id"] != nil {
					row["origin"] = strings.TrimSuffix(source, "_notification")
					break
				}
			}
		})
	case "get_segment", "list_segments", "update_segment", "create_segment":
		for _, key := range []string{"segment", "segments"} {
			each(key, func(row object) { delete(row, "generated_sql") })
		}
	case "list_broadcasts", "get_broadcast":
		for _, key := range []string{"broadcast", "broadcasts"} {
			each(key, func(row object) {
				if row == nil {
					return
				}
				delete(row, "data_feed")
				choices, _ := asObject(row["test_settings"])["variations"].([]any)
				ids := []string{}
				for _, choice := range choices {
					if key, ok := asObject(choice)["template_id"].(string); ok {
						ids = append(ids, key)
					}
				}
				row["template_ids"] = ids
			})
		}
	}
}
