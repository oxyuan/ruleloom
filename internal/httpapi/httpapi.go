package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/oxyuan/ruleforge"
	"github.com/oxyuan/ruleforge/condition"
	"github.com/oxyuan/ruleforge/engine"
	"github.com/oxyuan/ruleforge/meta"
	"github.com/oxyuan/ruleforge/render"
	"github.com/oxyuan/ruleforge/rule"
	"github.com/oxyuan/ruleloom/internal/store"
)

type Server struct {
	store     *store.Store
	runtime   *ruleforge.Runtime
	scope     condition.Scope
	staticDir string
	metaPage  meta.Page
	metaErr   error
}

type ruleRequest struct {
	Name     string       `json:"name"`
	Tokens   []rule.Token `json:"tokens"`
	Revision *int         `json:"revision,omitempty"`
}

type ruleResponse struct {
	ID          int64        `json:"id"`
	Name        string       `json:"name"`
	Version     int          `json:"version"`
	Revision    int          `json:"revision"`
	Tokens      []rule.Token `json:"tokens"`
	Description string       `json:"description"`
	CreatedAt   string       `json:"createdAt"`
	UpdatedAt   string       `json:"updatedAt"`
}

type previewResponse struct {
	Description string `json:"description"`
}

type errorResponse struct {
	Error      string `json:"error"`
	TokenIndex *int   `json:"tokenIndex,omitempty"`
}

func NewHandler(st *store.Store, rt *ruleforge.Runtime, scope condition.Scope, staticDir string) http.Handler {
	server := &Server{store: st, runtime: rt, scope: scope, staticDir: staticDir}
	page, err := rt.PageForScope(scope)
	if err == nil && len(page.Configs) == 0 {
		err = fmt.Errorf("作用域没有可用条件: %s", scope)
	}
	server.metaPage = page
	server.metaErr = err
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/meta", server.handleMeta)
	mux.HandleFunc("POST /api/preview", server.handlePreview)
	mux.HandleFunc("GET /api/rules", server.handleListRules)
	mux.HandleFunc("POST /api/rules", server.handleCreateRule)
	mux.HandleFunc("GET /api/rules/{id}", server.handleGetRule)
	mux.HandleFunc("PUT /api/rules/{id}", server.handleUpdateRule)
	mux.HandleFunc("DELETE /api/rules/{id}", server.handleDeleteRule)
	mux.HandleFunc("/api/", server.handleAPINotFound)
	mux.HandleFunc("/", server.handleStatic)
	return mux
}

func (s *Server) handleMeta(w http.ResponseWriter, _ *http.Request) {
	if s.metaErr != nil {
		writeError(w, http.StatusInternalServerError, s.metaErr.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.metaPage)
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Tokens []rule.Token `json:"tokens"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	doc, err := s.buildDocument(req.Tokens)
	if err != nil {
		writeRuleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, previewResponse{Description: render.Describe(s.runtime.Engine(), doc.Tokens)})
}

func (s *Server) handleListRules(w http.ResponseWriter, r *http.Request) {
	records, err := s.store.List(r.Context())
	if err != nil {
		s.internalError(w, err)
		return
	}
	result := make([]ruleResponse, 0, len(records))
	for _, record := range records {
		result = append(result, s.toResponse(record))
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleCreateRule(w http.ResponseWriter, r *http.Request) {
	name, doc, _, ok := s.decodeRuleRequest(w, r)
	if !ok {
		return
	}
	created, err := s.store.Create(r.Context(), name, doc)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, s.toResponse(created))
}

func (s *Server) handleGetRule(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	record, err := s.store.Get(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, store.ErrNotFound.Error())
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.toResponse(record))
}

func (s *Server) handleUpdateRule(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	name, doc, revision, ok := s.decodeRuleRequest(w, r)
	if !ok {
		return
	}
	updated, err := s.store.Update(r.Context(), id, name, doc, revision)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, store.ErrNotFound.Error())
		return
	}
	if errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, "规则已被其他编辑者修改，请刷新后重试")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.toResponse(updated))
}

func (s *Server) handleDeleteRule(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	err := s.store.Delete(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, store.ErrNotFound.Error())
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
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
	target := filepath.Join(s.staticDir, filepath.FromSlash(strings.TrimPrefix(clean, "/")))
	if info, err := os.Stat(target); err == nil && !info.IsDir() {
		http.ServeFile(w, r, target)
		return
	}
	index := filepath.Join(s.staticDir, "index.html")
	if _, err := os.Stat(index); err != nil {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, index)
}

func (s *Server) decodeRuleRequest(w http.ResponseWriter, r *http.Request) (string, rule.Document, *int, bool) {
	var req ruleRequest
	if !decodeJSON(w, r, &req) {
		return "", rule.Document{}, nil, false
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeError(w, http.StatusBadRequest, "规则名称不能为空")
		return "", rule.Document{}, nil, false
	}
	if req.Revision != nil && *req.Revision <= 0 {
		writeError(w, http.StatusBadRequest, "规则修订号必须为正整数")
		return "", rule.Document{}, nil, false
	}
	doc, err := s.buildDocument(req.Tokens)
	if err != nil {
		writeRuleError(w, err)
		return "", rule.Document{}, nil, false
	}
	return name, doc, req.Revision, true
}

func (s *Server) buildDocument(tokens []rule.Token) (rule.Document, error) {
	doc := rule.NewDocument(string(s.scope), tokens)
	if err := s.runtime.ValidateDocument(doc); err != nil {
		return rule.Document{}, err
	}
	return doc, nil
}

func (s *Server) toResponse(record store.Rule) ruleResponse {
	tokens := record.Document.Tokens
	if tokens == nil {
		tokens = []rule.Token{}
	}
	return ruleResponse{
		ID:          record.ID,
		Name:        record.Name,
		Version:     record.Document.Version,
		Revision:    record.Revision,
		Tokens:      tokens,
		Description: render.Describe(s.runtime.Engine(), tokens),
		CreatedAt:   record.CreatedAt,
		UpdatedAt:   record.UpdatedAt,
	}
}

func (s *Server) internalError(w http.ResponseWriter, err error) {
	log.Printf("ruleloom: %v", err)
	writeError(w, http.StatusInternalServerError, "服务器内部错误")
}

func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "无效的规则编号")
		return 0, false
	}
	return id, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			writeError(w, http.StatusRequestEntityTooLarge, "请求体过大")
			return false
		}
		writeError(w, http.StatusBadRequest, "请求体不是合法 JSON: "+err.Error())
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "请求体只能包含一个 JSON 对象")
		return false
	}
	return true
}

func writeRuleError(w http.ResponseWriter, err error) {
	var validation *engine.ValidationError
	if errors.As(err, &validation) {
		body := errorResponse{Error: validation.Message}
		if validation.TokenIndex >= 0 {
			index := validation.TokenIndex
			body.TokenIndex = &index
		}
		writeJSON(w, http.StatusBadRequest, body)
		return
	}
	writeError(w, http.StatusBadRequest, err.Error())
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("ruleloom: 写入响应失败: %v", err)
	}
}
