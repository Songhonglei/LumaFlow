// lumaflow-example is an independently hosted client for the versioned business API.
package main

import (
	"embed"
	"encoding/json"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strings"
	"time"
)

//go:embed site
var assets embed.FS

var resource = regexp.MustCompile(`^/api/work/v1/runs/[a-f0-9-]{36}(?:/(?:decision|resubmit|retry|cancel|evidence/[^/]+))?$`)

func main() {
	addr := flag.String("addr", "127.0.0.1:18944", "listen address")
	target := flag.String("platform", "http://127.0.0.1:18942", "Luma Flow origin")
	flag.Parse()
	platform, err := url.Parse(*target)
	if err != nil || platform.Host == "" || (platform.Scheme != "http" && platform.Scheme != "https") || platform.User != nil || platform.Path != "" || platform.RawQuery != "" || platform.Fragment != "" {
		log.Fatal("platform must be an http or https origin")
	}
	mux := http.NewServeMux()
	site, _ := fs.Sub(assets, "site")
	mux.Handle("/", http.FileServer(http.FS(site)))
	proxy := httputil.NewSingleHostReverseProxy(platform)
	direct := proxy.Director
	proxy.Director = func(r *http.Request) {
		direct(r)
		r.Host = platform.Host
		r.Header.Set("Origin", platform.Scheme+"://"+platform.Host)
		r.Header.Del("Authorization")
		r.Header.Del("X-AgentFlow-Gateway-Secret")
		r.Header.Del("Staffname")
		r.Header.Del("Staffid")
		r.Header.Del("x-staff-name")
	}
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if !allowed(path, r.Method) {
			http.NotFound(w, r)
			return
		}
		if r.Method == http.MethodPost {
			origin, err := url.Parse(r.Header.Get("Origin"))
			if err != nil || origin.Host != r.Host || (origin.Scheme != "http" && origin.Scheme != "https") {
				http.Error(w, "invalid request origin", http.StatusForbidden)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 180*1024)
		}
		w.Header().Set("Cache-Control", "no-store")
		proxy.ServeHTTP(w, r)
	})
	mux.HandleFunc("/platform.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"platform": platform.String()})
	})
	server := http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Printf("Luma Flow custom frontend listening on %s", *addr)
	log.Fatal(server.ListenAndServe())
}

func allowed(path, method string) bool {
	switch path {
	case "/api/auth/password", "/api/auth/logout":
		return method == http.MethodPost
	case "/api/work/v1/session", "/api/work/v1/spaces", "/api/work/v1/apps":
		return method == http.MethodGet
	case "/api/work/v1/runs":
		return method == http.MethodGet || method == http.MethodPost
	}
	if strings.HasPrefix(path, "/api/work/v1/apps/") && strings.HasSuffix(path, "/workflows") && strings.Count(path, "/") == 6 {
		return method == http.MethodGet
	}
	if !resource.MatchString(path) {
		return false
	}
	if strings.Contains(path, "/evidence/") || strings.Count(path, "/") == 5 {
		return method == http.MethodGet
	}
	return method == http.MethodPost
}
