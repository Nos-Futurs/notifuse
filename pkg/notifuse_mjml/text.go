package notifuse_mjml

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/Notifuse/liquidgo/v5/liquid"
	"golang.org/x/net/html"
)

const MaxTextBytes = 64 << 10

func ValidateText(src *string) error {
	if src == nil || *src == "" {
		return nil
	}
	if len(*src) > MaxTextBytes {
		return fmt.Errorf("email.text exceeds %d bytes", MaxTextBytes)
	}
	if _, err := liquid.ParseTemplate(cleanLiquidTemplate(*src), &liquid.TemplateOptions{Environment: plainEnv}); err != nil {
		return fmt.Errorf("invalid email.text: %w", err)
	}
	return nil
}
func alternative(req CompileTemplateRequest, body string) (string, string, string) {
	var issue string
	if req.Text != nil && strings.TrimSpace(*req.Text) != "" {
		if req.PreserveLiquid {
			return *req.Text, "custom", ""
		}
		v, err := ProcessLiquidTemplate(*req.Text, req.TemplateData, "email.text")
		if err == nil && strings.TrimSpace(v) != "" {
			return v, "custom", ""
		}
		issue = "Text version rendered empty"
		if err != nil {
			issue = err.Error()
		}
	}
	return PlainText(body), "auto", issue
}

// PlainText extracts the visible body after tracking, ignoring preheaders and
// decorative content. Link targets come from the delivered HTML.
func PlainText(body string) string {
	root, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return ""
	}
	var b strings.Builder
	space, br := false, false
	write := func(text string) {
		for _, ch := range text {
			if unicode.IsSpace(ch) {
				space = true
				continue
			}
			if b.Len() > 0 {
				if br {
					b.WriteByte('\n')
				} else if space {
					b.WriteByte(' ')
				}
			}
			space = false
			br = false
			b.WriteRune(ch)
		}
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			write(n.Data)
			return
		}
		if n.Type != html.ElementNode && n.Type != html.DocumentNode {
			return
		}
		var link, alt string
		for _, a := range n.Attr {
			switch a.Key {
			case "hidden":
				return
			case "style":
				style := strings.ToLower(strings.Join(strings.Fields(a.Val), ""))
				if strings.Contains(style, "display:none") || strings.Contains(style, "visibility:hidden") {
					return
				}
			case "href":
				link = strings.TrimSpace(a.Val)
			case "alt":
				alt = a.Val
			}
		}
		block := false
		switch n.Data {
		case "style", "script", "head", "noscript", "template", "svg":
			return
		case "img":
			write(alt)
			return
		case "div", "br", "hr", "p", "tr", "li", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote", "section", "table":
			block = true
			br = true
		case "td", "th":
			space = true
		}
		if n.Data == "li" {
			write("• ")
		}
		start := b.Len()
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
		if n.Data == "a" && link != "" && !strings.HasPrefix(link, "#") && strings.TrimSpace(b.String()[start:]) != link {
			if start == b.Len() {
				write(link)
			} else {
				write(" (" + link + ")")
			}
		}
		if block {
			br = true
		}
	}
	walk(root)
	return b.String()
}
