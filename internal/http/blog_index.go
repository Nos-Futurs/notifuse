package http

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Notifuse/notifuse/internal/domain"
)

func feedNotModified(headers http.Header, tag string, updated time.Time) bool {
	if tags := headers.Values("If-None-Match"); len(tags) > 0 {
		for _, line := range tags {
			for _, candidate := range strings.Split(line, ",") {
				candidate = strings.TrimSpace(candidate)
				if candidate == "*" || strings.TrimPrefix(candidate, "W/") == strings.TrimPrefix(tag, "W/") {
					return true
				}
			}
		}
		return false
	}
	since, err := http.ParseTime(headers.Get("If-Modified-Since"))
	return err == nil && !updated.Truncate(time.Second).After(since)
}

func blogIndexRequest(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	w.Header().Set("Allow", "GET, HEAD")
	http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	return false
}

func (h *RootHandler) serveBlogRobots(w http.ResponseWriter, r *http.Request) {
	if !blogIndexRequest(w, r) {
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	if r.Method == http.MethodGet {
		fmt.Fprintf(w, "User-agent: *\nAllow: /\n\nSitemap: https://%s/sitemap.xml\n", strings.ToLower(r.Host))
	}
}

type indexEntry struct {
	Location string `xml:"loc"`
	Changed  string `xml:"lastmod,omitempty"`
}
type blogIndex struct {
	XMLName xml.Name     `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
	URLs    []indexEntry `xml:"url"`
}

func (h *RootHandler) serveBlogSitemap(w http.ResponseWriter, r *http.Request, workspace *domain.Workspace) {
	if !blogIndexRequest(w, r) {
		return
	}
	w.Header().Set("Content-Type", "application/xml")
	if r.Method == http.MethodHead {
		return
	}
	ctx := context.WithValue(r.Context(), domain.WorkspaceIDKey, workspace.ID)
	base := "https://" + strings.ToLower(r.Host) + "/"
	doc := blogIndex{URLs: []indexEntry{{Location: base}, {Location: base + "feed.xml"}}}
	fail := func() { http.Error(w, "Sitemap temporarily unavailable", http.StatusInternalServerError) }
	categories, err := h.blogService.PublicCategories(ctx)
	if err != nil {
		fail()
		return
	}
	prefixes := map[string]string{}
	for _, category := range categories {
		if category == nil || category.DeletedAt != nil {
			continue
		}
		page, children := domain.BlogRoutes(category.Slug)
		path := base + url.PathEscape(category.Slug)
		if page {
			doc.URLs = append(doc.URLs, indexEntry{Location: path})
		}
		if children {
			prefixes[category.ID] = path + "/"
			doc.URLs = append(doc.URLs, indexEntry{Location: path + "/feed.xml"})
		}
	}
	for page := 1; ; page++ {
		response, err := h.blogService.ListPublicPosts(ctx, &domain.ListBlogPostsRequest{Page: page, Limit: 100, LiveOnly: true, Status: domain.BlogPostStatusPublished})
		if err != nil || response == nil {
			fail()
			return
		}
		for _, post := range response.Posts {
			if post == nil || post.PublishedAt == nil || post.PublishedAt.After(time.Now()) || post.DeletedAt != nil {
				continue
			}
			prefix, ok := prefixes[post.CategoryID]
			if !ok {
				continue
			}
			changed := post.UpdatedAt
			if changed.Before(*post.PublishedAt) {
				changed = *post.PublishedAt
			}
			doc.URLs = append(doc.URLs, indexEntry{Location: prefix + url.PathEscape(post.Slug), Changed: changed.UTC().Format(time.RFC3339)})
		}
		if !response.HasNextPage || len(response.Posts) == 0 {
			break
		}
	}
	data, err := xml.Marshal(doc)
	if err != nil {
		fail()
		return
	}
	_, _ = w.Write([]byte(xml.Header))
	_, _ = w.Write(data)
}
