package liquid

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Notifuse/liquidgo/v5/liquid"
	"github.com/Notifuse/liquidgo/v5/liquid/tags"
)

// Security limits for blog template rendering (matching V8/LiquidJS limits)
const (
	BlogRenderTimeout   = 5 * time.Second
	BlogMaxTemplateSize = 100 * 1024 // 100KB
)

// mapFileSystem is a simple in-memory FileSystem for partials
type mapFileSystem struct {
	templates map[string]string
}

func (m *mapFileSystem) ReadTemplateFile(path string) (string, error) {
	// Try exact match first
	if content, ok := m.templates[path]; ok {
		return content, nil
	}

	// Try without .liquid extension (e.g., "header" for "header.liquid")
	pathWithoutExt := path
	if len(path) > 7 && path[len(path)-7:] == ".liquid" {
		pathWithoutExt = path[:len(path)-7]
		if content, ok := m.templates[pathWithoutExt]; ok {
			return content, nil
		}
	}

	// Try with .liquid extension (e.g., "header.liquid" for "header")
	pathWithExt := path + ".liquid"
	if content, ok := m.templates[pathWithExt]; ok {
		return content, nil
	}

	return "", fmt.Errorf("template not found: %s (tried: %s, %s, %s)", path, path, pathWithoutExt, pathWithExt)
}

// BlogTemplateRenderer renders blog templates using liquidgo (with render tag support)
type BlogTemplateRenderer struct {
	env *liquid.Environment
}

// NewBlogTemplateRenderer creates a new liquidgo renderer for blog templates
func NewBlogTemplateRenderer() *BlogTemplateRenderer {
	bytes, score := 10<<20, 500000
	env, err := liquid.NewEnvironment(liquid.EnvironmentConfig{Tags: tags.Standard(), Limits: liquid.ResourceLimitsConfig{RenderLengthLimit: &bytes, AssignScoreLimit: &bytes, RenderScoreLimit: &score}})
	if err != nil {
		panic(err)
	}
	return &BlogTemplateRenderer{env}
}

// Render renders a blog template with the provided data and partials
func (r *BlogTemplateRenderer) Render(
	template string,
	data map[string]interface{},
	partials map[string]string,
) (string, error) {
	if template == "" {
		return "", fmt.Errorf("template content is empty")
	}

	// Validate template size (security limit)
	if len(template) > BlogMaxTemplateSize {
		return "", fmt.Errorf("template size (%d bytes) exceeds maximum allowed size (%d bytes)", len(template), BlogMaxTemplateSize)
	}

	// Validate partial sizes
	for name, content := range partials {
		if len(content) > BlogMaxTemplateSize {
			return "", fmt.Errorf("partial '%s' size (%d bytes) exceeds maximum allowed size (%d bytes)", name, len(content), BlogMaxTemplateSize)
		}
	}

	// Create context with timeout for security
	ctx, cancel := context.WithTimeout(context.Background(), BlogRenderTimeout)
	defer cancel()

	tmpl, err := liquid.ParseTemplate(template, &liquid.TemplateOptions{Environment: r.env})
	if err != nil {
		return "", fmt.Errorf("liquid rendering failed: failed to parse template: %w", err)
	}
	res, err := tmpl.Render(ctx, data, liquid.WithFileSystem(&mapFileSystem{templates: partials}))
	if ctx.Err() != nil {
		return "", fmt.Errorf("template rendering timeout: %w", ctx.Err())
	}
	if err != nil {
		return "", fmt.Errorf("liquid rendering failed: %w", err)
	}
	out := res.Output
	for _, issue := range res.Errors {
		out = strings.Replace(out, issue.Error(), "", 1)
	}
	return out, nil
}

// RenderBlogTemplateGo renders a Liquid template with the provided data using liquidgo
// This is the drop-in replacement for RenderBlogTemplate (V8 version)
//
// The partials parameter is optional - pass nil if no partials are needed.
// Partials can be rendered in templates using: {% render 'partial_name' %}
// or with parameters: {% render 'partial_name', param: value %}
func RenderBlogTemplateGo(template string, data map[string]interface{}, partials map[string]string) (string, error) {
	renderer := NewBlogTemplateRenderer()
	return renderer.Render(template, data, partials)
}
