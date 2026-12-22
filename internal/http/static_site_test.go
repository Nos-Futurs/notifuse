package http

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInstanceContract(t *testing.T) {
	h := &RootHandler{apiEndpoint: "https://mail.example.org/", version: "39.1"}
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)
	r := httptest.NewRequest("GET", "https://untrusted.invalid/api/openapi.json", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	require.Equal(t, 200, w.Code)
	var doc struct {
		Info    struct{ Version string }
		Servers []struct{ URL string }
		Paths   map[string]any
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &doc))
	require.Equal(t, "39.1", doc.Info.Version)
	require.Equal(t, "https://mail.example.org", doc.Servers[0].URL)
	require.Contains(t, doc.Paths, "/api/broadcasts.delete")
	for group, actions := range map[string]string{
		"automations":  "list get create update delete activate pause nodeExecutions",
		"lists":        "get list create update delete stats subscribe",
		"segments":     "get list create update delete preview rebuild contacts",
		"contactLists": "getByIDs getContactsByList getListsByContact updateStatus removeContact",
	} {
		for _, op := range strings.Fields(actions) {
			require.Contains(t, doc.Paths, "/api/"+group+"."+op)
		}
	}
	r.Header.Set("If-None-Match", w.Header().Get("ETag"))
	cached := httptest.NewRecorder()
	mux.ServeHTTP(cached, r)
	require.Equal(t, 304, cached.Code)
}
func TestConsoleBundles(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, "assets"), 0755))
	script := strings.Repeat("console.log(42);", 300)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "assets/main-ab12CD34.js"), []byte(script), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "index.html"), []byte("shell"), 0644))
	h := &RootHandler{consoleDir: dir}
	get := func(url, encoding string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/console/"+url, nil)
		r.Header.Set("Accept-Encoding", encoding)
		w := httptest.NewRecorder()
		h.serveConsole(w, r)
		return w
	}
	for _, raw := range []string{"assets/gone.js", "style.css", "font.woff2", "missing.svg", "assets/no-extension"} {
		require.Equal(t, 404, get(raw, "").Code)
	}
	require.Equal(t, "shell", get("w/team/broadcasts", "").Body.String())
	for range 2 {
		w := get("assets/main-ab12CD34.js", "gzip")
		require.Contains(t, w.Header().Get("Cache-Control"), "immutable")
		require.Equal(t, "gzip", w.Header().Get("Content-Encoding"))
		gz, err := gzip.NewReader(w.Body)
		require.NoError(t, err)
		b, err := io.ReadAll(gz)
		require.NoError(t, err)
		require.Equal(t, script, string(b))
	}
	require.Equal(t, script, get("assets/main-ab12CD34.js", "gzip;q=0").Body.String())
}
