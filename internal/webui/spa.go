package webui

import (
	"embed"
	"mime"
	"net/http"
	"path"
	"strings"
)

// The console: a single-page app built from web/ (React + TypeScript +
// shadcn/ui) into dist/ and embedded in the binary, so the gateway is
// still one file in one container.
//
// The routes are the app's own (/accounts, /usage, /signin …), so every
// path that is not an API call answers with index.html: a refresh or a
// deep link lands on the same page instead of a 404. The file has no
// secret in it, which is why it is served without a session — the app
// asks for its data, and a 401 is what makes it show the sign-in card.

//go:embed all:dist
var distFS embed.FS

// serveSPA gives the console's own files, or index.html for a route.
//
// The built files are served by their path (the bundle and its assets are
// under /assets/ with a content hash in the name, so they can be cached
// for a year); anything else is a route of the app and gets index.html,
// which is not cached so that a new build is picked up at once.
func (w *WebUI) serveSPA(rw http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		rw.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name != "" && name != "." && name != "index.html" {
		if b, err := distFS.ReadFile("dist/" + name); err == nil {
			serveBuilt(rw, name, b)
			return
		}
	}
	index, err := distFS.ReadFile("dist/index.html")
	if err != nil {
		// 没构建过前端：说清楚怎么办，别让人以为是网关坏了。
		http.Error(rw, "后台界面还没构建：在 web/ 里跑 npm install && npm run build", http.StatusServiceUnavailable)
		return
	}
	rw.Header().Set("Content-Type", "text/html; charset=utf-8")
	rw.Header().Set("Cache-Control", "no-cache")
	rw.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	rw.Write(index)
}

// serveBuilt writes one built file.
//
// A file under /assets/ has its content hash in its name: it never
// changes, so it is cached for a year. Anything else (a favicon, a
// manifest) is asked for again each time.
func serveBuilt(rw http.ResponseWriter, name string, body []byte) {
	ct := mime.TypeByExtension(path.Ext(name))
	if ct == "" {
		ct = "application/octet-stream"
	}
	rw.Header().Set("Content-Type", ct)
	if strings.HasPrefix(name, "assets/") {
		rw.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		rw.Header().Set("Cache-Control", "no-cache")
	}
	rw.WriteHeader(http.StatusOK)
	rw.Write(body)
}
