package httpapi

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/oxyuan/ruleforge/config"
	"github.com/oxyuan/ruleloom/internal/store"
)

type Server struct {
	store     *store.Store
	staticDir string
	mu        sync.RWMutex
	config    *config.Catalog
}

func NewHandler(st *store.Store, staticDir string) (http.Handler, error) {
	raw, err := st.GetConfig(context.Background())
	var catalog *config.Catalog
	switch {
	case err == nil:
		catalog, err = parseConfig(raw)
		if err != nil {
			return nil, err
		}
	case errors.Is(err, store.ErrConfigMissing):
	default:
		return nil, err
	}
	server := &Server{store: st, staticDir: staticDir, config: catalog}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/meta", server.handleMeta)
	mux.HandleFunc("GET /api/config", server.handleGetConfig)
	mux.HandleFunc("PUT /api/config", server.handleSaveConfig)
	mux.HandleFunc("POST /api/preview", server.handlePreview)
	mux.HandleFunc("GET /api/rules", server.handleListRules)
	mux.HandleFunc("POST /api/rules", server.handleCreateRule)
	mux.HandleFunc("GET /api/rules/{id}", server.handleGetRule)
	mux.HandleFunc("GET /api/rules/{id}/versions", server.handleListRuleVersions)
	mux.HandleFunc("GET /api/rules/{id}/versions/{version}", server.handleGetRuleVersion)
	mux.HandleFunc("PUT /api/rules/{id}", server.handleUpdateRule)
	mux.HandleFunc("DELETE /api/rules/{id}", server.handleDeleteRule)
	mux.HandleFunc("GET /api/matches", server.handleListMatches)
	mux.HandleFunc("POST /api/matches", server.handleCreateMatch)
	mux.HandleFunc("GET /api/matches/{id}", server.handleGetMatch)
	mux.HandleFunc("/api/", server.handleAPINotFound)
	mux.HandleFunc("/", server.handleStatic)
	return mux, nil
}

func (s *Server) currentConfig() *config.Catalog {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.config
}

func (s *Server) handleAPINotFound(w http.ResponseWriter, _ *http.Request) {
	writeError(w, http.StatusNotFound, "接口不存在")
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if s.staticDir == "" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	clean := path.Clean("/" + r.URL.Path)
	if clean == "/index.html" {
		serveIndex(w, r, filepath.Join(s.staticDir, "index.html"))
		return
	}
	target := filepath.Join(s.staticDir, filepath.FromSlash(strings.TrimPrefix(clean, "/")))
	if info, err := os.Stat(target); err == nil && !info.IsDir() {
		http.ServeFile(w, r, target)
		return
	}
	serveIndex(w, r, filepath.Join(s.staticDir, "index.html"))
}

func serveIndex(w http.ResponseWriter, r *http.Request, index string) {
	if _, err := os.Stat(index); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, index)
}
