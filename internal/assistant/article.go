package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/Notifuse/notifuse/internal/domain"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"html"
	"net/url"
	"strings"
)

type articleNode struct {
	Type  string `json:"type"`
	Text  string `json:"text,omitempty"`
	Attrs struct {
		Level int    `json:"level,omitempty"`
		Href  string `json:"href,omitempty"`
	} `json:"attrs,omitempty"`
	Content []articleNode `json:"content,omitempty"`
	Marks   []articleNode `json:"marks,omitempty"`
}

func articleBody(body any) (object, error) {
	raw, err := json.Marshal(body)
	var doc articleNode
	if err != nil || len(raw) > 512<<10 || json.Unmarshal(raw, &doc) != nil || doc.Type != "doc" || len(doc.Content) == 0 {
		return nil, fmt.Errorf("provide a nonempty editor document")
	}
	var markup, plain strings.Builder
	var render func(articleNode, int) error
	render = func(n articleNode, depth int) error {
		if depth > 32 {
			return fmt.Errorf("document too deeply nested")
		}
		if n.Type != "text" && (n.Text != "" || len(n.Marks) > 0) || len(n.Content) > 0 && (n.Type == "text" || n.Type == "hardBreak" || n.Type == "horizontalRule") {
			return fmt.Errorf("invalid editor content")
		}
		tag := ""
		switch n.Type {
		case "doc":
			if depth != 0 {
				return fmt.Errorf("nested document")
			}
		case "paragraph":
			tag = "p"
		case "heading":
			if n.Attrs.Level < 1 || n.Attrs.Level > 6 {
				return fmt.Errorf("invalid heading")
			}
			tag = fmt.Sprintf("h%d", n.Attrs.Level)
		case "bulletList":
			tag = "ul"
		case "orderedList":
			tag = "ol"
		case "listItem":
			tag = "li"
		case "blockquote":
			tag = "blockquote"
		case "codeBlock":
			tag = "pre"
		case "hardBreak", "horizontalRule":
			if n.Type == "hardBreak" {
				markup.WriteString("<br>")
			} else {
				markup.WriteString("<hr>")
			}
			plain.WriteByte('\n')
			return nil
		case "text":
			var close []string
			if len(n.Marks) > 12 {
				return fmt.Errorf("too many text marks")
			}
			for _, mark := range n.Marks {
				m := map[string]string{"bold": "strong", "italic": "em", "code": "code", "strike": "s", "underline": "u", "link": "a"}[mark.Type]
				if m == "" || len(mark.Content) > 0 || len(mark.Marks) > 0 || mark.Text != "" {
					return fmt.Errorf("unsupported text mark")
				}
				markup.WriteString("<" + m)
				if m == "a" {
					u, e := url.Parse(mark.Attrs.Href)
					if e != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
						return fmt.Errorf("invalid link")
					}
					markup.WriteString(` href="` + html.EscapeString(u.String()) + `" rel="noopener noreferrer"`)
				}
				markup.WriteByte('>')
				close = append(close, m)
			}
			markup.WriteString(html.EscapeString(n.Text))
			plain.WriteString(n.Text)
			for i := len(close) - 1; i >= 0; i-- {
				markup.WriteString("</" + close[i] + ">")
			}
			return nil
		default:
			return fmt.Errorf("unsupported editor block")
		}
		if tag != "" {
			markup.WriteString("<" + tag + ">")
		}
		for _, child := range n.Content {
			if err := render(child, depth+1); err != nil {
				return err
			}
		}
		if tag != "" {
			markup.WriteString("</" + tag + ">")
			plain.WriteByte('\n')
		}
		return nil
	}
	if err := render(doc, 0); err != nil {
		return nil, err
	}
	return object{"html": markup.String(), "plain_text": strings.TrimSpace(plain.String()), "content": doc}, nil
}

// Blog API stores the editable document in a versioned web template.
// The post pins a revision. Only a successful post write changes that pin.
func (g Gateway) saveArticle(ctx context.Context, p principal, op operation, a object, ws string, rights domain.UserPermissions) *mcp.CallToolResult {
	if !rights[domain.PermissionResourceBlog].Write || !rights[domain.PermissionResourceTemplates].Write {
		return fail("Blog and template write access required")
	}
	web, e := articleBody(a["body"])
	if e != nil {
		return fail(e.Error())
	}
	create := op.name == "create_blog_post"
	templateID, _ := a["template_id"].(string)
	action := "templates.update"
	if create {
		action = "templates.create"
		templateID = "article_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:22]
	} else {
		version, ok := a["base_version"].(json.Number)
		if !ok || version.String() != fmt.Sprint(a["template_version"]) || templateID == "" {
			return fail("Reload the article and provide its base_version")
		}
	}
	a["template_id"] = templateID
	raw, _ := json.Marshal(a)
	var check domain.CreateBlogPostRequest
	if json.Unmarshal(raw, &check) != nil || check.Validate() != nil {
		return fail("Invalid article details")
	}
	category := g.invoke(ctx, p, operation{route: "blogCategories.get"}, object{"id": check.CategoryID}, ws)
	if category.IsError {
		return category
	}
	if create {
		existing := g.invoke(ctx, p, operation{route: "blogPosts.get"}, object{"slug": check.Slug}, ws)
		if !existing.IsError {
			return fail("Article slug already used")
		}
	}
	draft := object{"workspace_id": ws, "id": templateID, "category": "blog", "channel": "web", "name": templateID, "web": web}
	if !create {
		current := g.invoke(ctx, p, operation{route: "templates.get"}, object{"id": templateID}, ws)
		if current.IsError {
			return current
		}
		tpl := asObject(asObject(current.StructuredContent)["template"])
		if tpl["channel"] != "web" || tpl["category"] != "blog" || tpl["version"] != a["base_version"] {
			return fail("Reload the latest blog template")
		}
		draft["base_version"] = tpl["version"]
		draft["name"] = tpl["name"]
		fill(draft, fields(tpl, "translations settings test_data template_macro_id"))
	}
	written := g.invoke(ctx, p, operation{post: true, write: true, route: action}, draft, ws)
	if written.IsError {
		return written
	}
	version := asObject(asObject(written.StructuredContent)["template"])["version"]
	if version == nil {
		return fail("Missing web template version")
	}
	a["template_version"] = version
	return g.invoke(ctx, p, op, a, ws)
}
