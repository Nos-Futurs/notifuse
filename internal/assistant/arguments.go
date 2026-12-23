package assistant

import (
	"context"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"regexp"
	"strings"
)

var clearable = regexp.MustCompile(`^(first_name|last_name|phone|address_line_1|address_line_2|postcode|full_name|state|country|timezone|language|job_title|external_id|custom_(string|number|datetime|json)_[1-5])$`)

// Adapt short tool arguments to the workspace API without replacing unrelated fields.
func fields(src object, keys string) object {
	dst := object{}
	for _, k := range strings.Fields(keys) {
		if v, ok := src[k]; ok {
			dst[k] = v
		}
	}
	return dst
}
func fill(dst, src object) {
	for k, v := range src {
		if _, ok := dst[k]; !ok {
			dst[k] = v
		}
	}
}

func (g Gateway) prepare(ctx context.Context, p principal, op operation, a object, ws string) *mcp.CallToolResult {
	resource, _, _ := strings.Cut(op.route, ".")
	alias := map[string]string{"templates": "template_id", "transactional": "notification_id", "segments": "segment_id", "automations": "automation_id", "blogPosts": "post_id", "broadcasts": "broadcast_id", "lists": "list_id"}[resource]
	if alias != "" && a["id"] == nil && a[alias] != nil {
		a["id"] = a[alias]
	}
	read := func(key string) (object, *mcp.CallToolResult) {
		id, _ := a["id"].(string)
		if id == "" {
			return nil, fail("Provide the record ID")
		}
		r := g.invoke(ctx, p, operation{route: resource + ".get"}, object{"id": id}, ws)
		if r.IsError {
			return nil, r
		}
		old := asObject(asObject(r.StructuredContent)[key])
		if old == nil || old["id"] != id {
			return nil, fail("Could not verify the current record")
		}
		return old, nil
	}
	switch op.name {
	case "upsert_contact":
		if raw, ok := a["clear_fields"]; ok {
			list, ok := raw.([]any)
			if !ok {
				return fail("Expected clear_fields array")
			}
			contact := a
			if a["contact"] != nil {
				contact = asObject(a["contact"])
				if contact == nil {
					return fail("Expected contact object")
				}
			}
			for _, item := range list {
				name, _ := item.(string)
				if !clearable.MatchString(name) {
					return fail("Unsupported contact field")
				}
				if _, set := contact[name]; set {
					return fail("Cannot set and clear the same field")
				}
				contact[name] = nil
			}
			delete(a, "clear_fields")
		}
	case "update_list", "update_segment", "update_blog_post":
		key, keys := "list", "name is_public is_double_optin description double_optin_template"
		if resource == "segments" {
			key, keys = "segment", "name tree color timezone"
		}
		if resource == "blogPosts" {
			key, keys = "post", "category_id slug title template_id template_version excerpt featured_image_url authors reading_time_minutes seo"
		}
		old, err := read(key)
		if err != nil {
			return err
		}
		if key == "post" {
			settings := asObject(old["settings"])
			ref := asObject(settings["template"])
			if a["body"] != nil {
				a["template_id"] = ref["template_id"]
				a["template_version"] = ref["template_version"]
			}
			fill(old, fields(settings, keys))
			fill(old, fields(ref, keys))
		}
		fill(a, fields(old, keys))
	case "create_template", "update_template":
		email := asObject(a["email"])
		if email == nil {
			email = object{}
		}
		fill(email, fields(a, "subject subject_preview mjml_source sender_id reply_to text"))
		if op.name == "update_template" {
			old, err := read("template")
			if err != nil {
				return err
			}
			saved := asObject(old["email"])
			if saved["editor_mode"] != "code" {
				return fail("Use the Visual editor for this template")
			}
			fill(a, fields(old, "channel name category template_macro_id test_data settings translations"))
			if v, ok := a["base_version"]; ok && v != old["version"] {
				return fail("Template version changed. Reload before editing.")
			}
			a["base_version"] = old["version"]
			fill(email, saved)
		}
		if email["mjml_source"] != nil {
			email["editor_mode"] = "code"
			fill(a, object{"channel": "email"})
		}
		if len(email) > 0 {
			a["email"] = email
		}
	case "create_transactional_notification", "update_transactional_notification":
		target := "notification"
		if op.name == "update_transactional_notification" {
			target = "updates"
		}
		if a[target] != nil {
			return nil
		}
		body := fields(a, "name description channels tracking_settings metadata")
		if target == "notification" {
			body["id"] = a["id"]
		}
		if tpl, ok := a["email_template_id"]; ok {
			body["channels"] = object{"email": object{"template_id": tpl, "settings": object{}}}
		}
		if a["tracking_mode"] != nil || a["utm_parameters"] != nil {
			tracking := fields(asObject(a["utm_parameters"]), "utm_source utm_medium utm_campaign utm_content utm_term")
			fill(tracking, fields(a, "tracking_mode"))
			if target == "updates" {
				old, e := read("notification")
				if e != nil {
					return e
				}
				fill(tracking, asObject(old["tracking_settings"]))
			}
			body["tracking_settings"] = tracking
		}
		a[target] = body
	case "send_transactional":
		if a["notification"] == nil {
			body := fields(a, "id external_id contact channels data metadata email_options")
			fill(body, object{"channels": []string{"email"}, "contact": object{"email": a["email"]}})
			a["notification"] = body
		}
	case "send_broadcast_to_contact", "send_template_test":
		if a["email"] != nil {
			fill(a, object{"recipient_email": a["email"]})
		}
	case "create_broadcast", "update_broadcast":
		aud := fields(a, "exclude_unsubscribed segments")
		if v, ok := a["list_id"]; ok {
			aud["list"] = v
		}
		if len(aud) > 0 && a["audience"] == nil {
			if op.name == "create_broadcast" {
				fill(aud, object{"exclude_unsubscribed": true})
			}
			a["audience"] = aud
		}
		if op.name == "update_broadcast" {
			old, e := read("broadcast")
			if e != nil {
				return e
			}
			fill(a, fields(old, "name"))
			if a["template_id"] != nil && a["test_settings"] == nil {
				settings := asObject(old["test_settings"])
				variations, _ := settings["variations"].([]any)
				if len(variations) != 1 || asObject(variations[0]) == nil {
					return fail("Choose a variation in the broadcast editor")
				}
				asObject(variations[0])["template_id"] = a["template_id"]
				a["test_settings"] = settings
			}
		} else if a["template_id"] != nil && a["test_settings"] == nil {
			a["test_settings"] = object{"enabled": false, "sample_percentage": 100, "variations": []object{{"variation_name": "Default", "template_id": a["template_id"]}}}
		}
	}
	return nil
}
