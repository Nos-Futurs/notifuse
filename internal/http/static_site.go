package http

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Notifuse/notifuse"
	"github.com/Notifuse/notifuse/config"
)

var versionedAsset = regexp.MustCompile(`^assets/(.*/)?[^/]+-[a-zA-Z0-9_-]{8,}\.[a-zA-Z0-9]+$`)
var bundleExtension = regexp.MustCompile(`(?i)\.(js|mjs|css|map|json|wasm|woff2?|ttf|otf|eot|svg|jpe?g|png|gif|webp|avif|ico|webmanifest)$`)

type representation struct {
	once    sync.Once
	encoded []byte
}

// serveSite treats routes and asset URLs differently. Only a client-side
// route may fall back to the shell. Never cache a missing chunk as HTML.
func (h *RootHandler) serveSite(w http.ResponseWriter, r *http.Request, root, prefix string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		WriteJSONError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(path.Clean("/"+strings.TrimPrefix(r.URL.Path, prefix)), "/")
	if name == "" {
		name = "index.html"
	}
	f, err := os.OpenInRoot(root, name)
	if os.IsNotExist(err) && !strings.HasPrefix(name, "assets/") && !strings.HasPrefix(name, "vendor/") && !bundleExtension.MatchString(name) {
		name = "index.html"
		f, err = os.OpenInRoot(root, name)
	}
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil || !stat.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	immutable := versionedAsset.MatchString(name)
	cache := "no-cache"
	if immutable {
		cache = "public, max-age=31536000, immutable"
	}
	w.Header().Set("Cache-Control", cache)
	var payload io.ReadSeeker = f
	switch path.Ext(name) {
	case ".js", ".mjs", ".css", ".svg", ".html", ".json", ".map", ".wasm":
		w.Header().Add("Vary", "Accept-Encoding")
		if acceptsGzip(r.Header.Get("Accept-Encoding")) && r.Header.Get("Range") == "" && stat.Size() <= 32<<20 {
			rep := new(representation)
			if immutable {
				entry, _ := h.bundles.LoadOrStore(prefix+"/"+name, rep)
				rep = entry.(*representation)
			}
			rep.once.Do(func() {
				if raw, err := io.ReadAll(f); err == nil {
					rep.encoded = gzipBytes(raw)
				}
			})
			if len(rep.encoded) > 0 {
				w.Header().Set("Content-Encoding", "gzip")
				w.Header().Set("Content-Type", mime.TypeByExtension(path.Ext(name)))
				payload = bytes.NewReader(rep.encoded)
			} else {
				_, _ = f.Seek(0, io.SeekStart)
			}
		}
	}
	http.ServeContent(w, r, name, stat.ModTime(), payload)
}

func (h *RootHandler) apiDocument() http.HandlerFunc {
	version := h.version
	if version == "" {
		version = config.VERSION
	}
	// Build once, from trusted instance configuration rather than Host headers.
	render := sync.OnceValues(func() ([]byte, string) {
		body, err := spec.Instance(version, h.apiEndpoint)
		if err != nil {
			return nil, ""
		}
		return body, fmt.Sprintf(`"%x"`, sha256.Sum256(body))
	})
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" && r.Method != "HEAD" {
			w.Header().Set("Allow", "GET, HEAD")
			w.WriteHeader(405)
			return
		}
		body, tag := render()
		if body == nil {
			WriteJSONError(w, "API description unavailable", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("ETag", tag)
		http.ServeContent(w, r, "openapi.json", time.Time{}, bytes.NewReader(body))
	}
}
