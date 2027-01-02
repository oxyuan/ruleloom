package httpapi

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/oxyuan/ruleforge/config"
	"github.com/oxyuan/ruleforge/meta"
	"github.com/oxyuan/ruleforge/rule"
	"github.com/oxyuan/ruleloom/internal/store"
)

type previewResponse struct {
	Description string `json:"description"`
}

func parseConfig(raw string) (*config.Catalog, error) {
	configs, err := config.Parse([]byte(raw))
	if err != nil {
		return nil, err
	}
	return config.Build(configs)
}

func (s *Server) handleMeta(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, meta.BuildMetadata(s.currentConfig().ScopePages()))
}

type configErrorResponse struct {
	Error  string         `json:"error"`
	Issues []config.Issue `json:"issues"`
}

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	raw, err := s.store.GetConfig(r.Context())
	if errors.Is(err, store.ErrConfigMissing) {
		writeError(w, http.StatusNotFound, "规则配置尚未设置")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeRawJSON(w, http.StatusOK, []byte(raw))
}

func (s *Server) handleSaveConfig(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			writeError(w, http.StatusRequestEntityTooLarge, "请求体过大")
			return
		}
		writeError(w, http.StatusBadRequest, "读取配置失败: "+err.Error())
		return
	}
	catalog, err := parseConfig(string(raw))
	if err != nil {
		writeConfigError(w, err)
		return
	}
	s.mu.Lock()
	err = s.store.SaveConfig(r.Context(), string(raw))
	if err == nil {
		s.config = catalog
	}
	s.mu.Unlock()
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeRawJSON(w, http.StatusOK, raw)
}

func writeConfigError(w http.ResponseWriter, err error) {
	var validation *config.ValidationError
	if errors.As(err, &validation) {
		writeJSON(w, http.StatusBadRequest, configErrorResponse{Error: validation.Error(), Issues: validation.Issues})
		return
	}
	writeError(w, http.StatusBadRequest, err.Error())
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Scope  string       `json:"scope"`
		Tokens []rule.Token `json:"tokens"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	scope, ok := s.lookupScope(w, s.currentConfig(), req.Scope)
	if !ok {
		return
	}
	doc, err := buildDocument(scope, req.Tokens)
	if err != nil {
		writeRuleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, previewResponse{Description: scope.Runtime.Describe(doc.Tokens)})
}

func (s *Server) lookupScope(w http.ResponseWriter, catalog *config.Catalog, name string) (config.Scope, bool) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		writeError(w, http.StatusBadRequest, "缺少作用域 scope")
		return config.Scope{}, false
	}
	scope, ok := catalog.FindScope(trimmed)
	if !ok {
		writeError(w, http.StatusBadRequest, "未知作用域: "+trimmed)
		return config.Scope{}, false
	}
	return scope, true
}
