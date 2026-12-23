package assistant

import (
	"encoding/json"
	"github.com/Notifuse/notifuse"
	"github.com/Notifuse/notifuse/config"
	"strings"
)

// Only these operations can be reached through a tool. Clients never supply a path or method.
type operation struct {
	name, route string
	post, write bool
}

func catalog() []operation {
	var ops []operation
	add := func(post, write bool, actions string) {
		for _, v := range strings.Fields(actions) {
			name, path, _ := strings.Cut(v, "=")
			ops = append(ops, operation{name, path, post, write})
		}
	}
	add(false, false, `
list_workspaces=index get_workspace_overview=overview
list_lists=lists.list get_list=lists.get
get_contact=contacts.getByEmail search_contacts=contacts.list count_contacts=contacts.count get_contact_timeline=timeline.list
list_segments=segments.list get_segment=segments.get
list_broadcasts=broadcasts.list get_broadcast=broadcasts.get get_broadcast_report=broadcasts.getTestResults
list_automations=automations.list get_automation=automations.get get_automation_journey=automations.nodeExecutions get_automation_stats=automations.nodeStats
search_messages=messages.list list_templates=templates.list get_template=templates.get
list_blog_posts=blogPosts.list get_blog_post=blogPosts.get list_blog_categories=blogCategories.list
list_transactional_notifications=transactional.list get_transactional_notification=transactional.get`)
	add(true, false, `list_analytics_schemas=analytics.schemas query_analytics=analytics.query render_template=templates.compile preview_segment=segments.preview`)
	add(true, true, `
track_custom_event=customEvents.upsert upsert_contact=contacts.upsert delete_contact=contacts.delete
subscribe_contact_to_list=lists.subscribe remove_contact_from_list=contactLists.removeContact set_contact_list_status=contactLists.updateStatus
send_transactional=transactional.send send_template_test=transactional.testTemplate
send_broadcast_to_contact=broadcasts.sendToIndividual select_broadcast_winner=broadcasts.selectWinner
activate_automation=automations.activate pause_automation=automations.pause delete_automation=automations.delete
schedule_broadcast=broadcasts.schedule unschedule_broadcast=broadcasts.unschedule pause_broadcast=broadcasts.pause resume_broadcast=broadcasts.resume cancel_broadcast=broadcasts.cancel
publish_blog_post=blogPosts.publish unpublish_blog_post=blogPosts.unpublish`)
	for _, item := range []string{"list=lists", "segment=segments", "broadcast=broadcasts", "template=templates", "transactional_notification=transactional", "blog_post=blogPosts"} {
		name, path, _ := strings.Cut(item, "=")
		for _, verb := range []string{"create", "update", "delete"} {
			ops = append(ops, operation{verb + "_" + name, path + "." + verb, true, true})
		}
	}
	return ops
}

type object = map[string]any

func asObject(v any) object { m, _ := v.(object); return m }

type definitions struct{ paths, models object }

func load() definitions {
	raw, _ := spec.Instance(config.VERSION, "https://localhost")
	var doc object
	json.Unmarshal(raw, &doc)
	return definitions{asObject(doc["paths"]), asObject(asObject(doc["components"])["schemas"])}
}
func (d definitions) resolve(v any, depth int) any {
	if depth > 7 {
		return object{}
	}
	switch t := v.(type) {
	case object:
		if ref, ok := t["$ref"].(string); ok {
			return d.resolve(d.models[strings.TrimPrefix(ref, "#/components/schemas/")], depth+1)
		}
		out := object{}
		for k, value := range t {
			switch k {
			case "example", "examples", "default", "nullable", "readOnly", "writeOnly", "format":
				continue
			}
			out[k] = d.resolve(value, depth+1)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, entry := range t {
			out[i] = d.resolve(entry, depth+1)
		}
		return out
	}
	return v
}
func (d definitions) input(op operation) object {
	methods := asObject(d.paths["/api/"+op.route])
	props := object{}
	required := []string{}
	if op.route != "index" {
		props["workspace_id"] = object{"type": "string", "description": "An ID from list_workspaces"}
		required = append(required, "workspace_id")
	}
	if op.post {
		content := asObject(asObject(asObject(methods["post"])["requestBody"])["content"])
		schema := asObject(d.resolve(asObject(content["application/json"])["schema"], 0))
		for k, v := range asObject(schema["properties"]) {
			props[k] = v
		}
	} else {
		params, _ := asObject(methods["get"])["parameters"].([]any)
		for _, param := range params {
			item := asObject(param)
			if name, ok := item["name"].(string); ok {
				props[name] = d.resolve(item["schema"], 0)
			}
		}
	}
	if len(props) == 1 && op.route != "overview" {
		for _, key := range strings.Fields(fallback[op.route]) {
			kind := "string"
			if strings.HasPrefix(key, "+") {
				kind = "object"
				key = key[1:]
			} else if key == "limit" || key == "offset" {
				kind = "integer"
			}
			props[key] = object{"type": kind}
		}
	}
	if op.name == "render_template" {
		props["template_id"] = object{"type": "string", "description": "An existing email template ID. Alternatively supply mjml_source."}
		props["mjml_source"] = object{"type": "string"}
		props["test_data"] = object{"type": "object"}
		delete(props, "message_id")
	}
	describeInputs(op, props)
	return object{"type": "object", "properties": props, "required": required}
}

var fallback = map[string]string{
	"analytics.query": "+query", "analytics.schemas": "", "timeline.list": "email limit cursor",
	"transactional.list": "limit offset", "transactional.get": "id", "transactional.delete": "id", "transactional.update": "id +updates", "transactional.create": "+notification", "transactional.send": "+notification",
	"transactional.testTemplate": "template_id integration_id sender_id recipient_email language +email_options",
	"blogCategories.list":        "limit offset", "blogPosts.get": "id", "blogPosts.create": "category_id slug title template_id template_version excerpt", "blogPosts.update": "id title slug category_id template_id template_version excerpt", "blogPosts.publish": "id", "blogPosts.unpublish": "id", "blogPosts.delete": "id",
	"customEvents.upsert": "email event_name external_id occurred_at +properties",
}

// Publish the shorthand fields accepted by prepare alongside the REST shapes.
func describeInputs(op operation, props object) {
	add := func(kind, names string) {
		for _, name := range strings.Fields(names) {
			if _, present := props[name]; !present {
				props[name] = object{"type": kind}
			}
		}
	}
	switch op.name {
	case "get_contact":
		add("string", "external_id email")
	case "get_broadcast_report", "get_broadcast", "delete_broadcast", "cancel_broadcast", "pause_broadcast", "resume_broadcast", "schedule_broadcast", "unschedule_broadcast", "select_broadcast_winner":
		add("string", "broadcast_id")
	case "list_broadcasts":
		props["statuses"] = object{"type": "array", "items": object{"type": "string"}}
	case "get_transactional_notification", "delete_transactional_notification":
		add("string", "notification_id")
	case "send_template_test", "send_broadcast_to_contact":
		add("string", "email")
	case "get_blog_post":
		add("string", "slug category_slug")
	case "create_template", "update_template":
		add("string", "subject subject_preview mjml_source sender_id reply_to text")
		add("integer", "base_version")
	case "create_broadcast", "update_broadcast":
		add("string", "list_id template_id")
		add("boolean", "exclude_unsubscribed")
		props["segments"] = object{"type": "array", "items": object{"type": "string"}}
	case "create_transactional_notification", "update_transactional_notification":
		add("string", "notification_id name description email_template_id tracking_mode")
		add("object", "utm_parameters metadata")
	case "send_transactional":
		add("string", "email notification_id external_id")
		add("object", "data email_options")
	case "create_blog_post", "update_blog_post":
		add("object", "body")
		add("integer", "base_version")
	case "upsert_contact":
		add("string", "email first_name last_name")
		props["clear_fields"] = object{"type": "array", "items": object{"type": "string"}}
	case "subscribe_contact_to_list":
		add("string", "email list_id")
		add("boolean", "resubscribe")
	}
}
