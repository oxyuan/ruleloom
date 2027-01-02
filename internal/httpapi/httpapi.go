package httpapi

import (
	"context"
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
	"sync"

	"github.com/oxyuan/ruleforge"
	"github.com/oxyuan/ruleforge/binding"
	"github.com/oxyuan/ruleforge/config"
	"github.com/oxyuan/ruleforge/engine"
	"github.com/oxyuan/ruleforge/meta"
	"github.com/oxyuan/ruleforge/render"
	"github.com/oxyuan/ruleforge/rule"
	"github.com/oxyuan/ruleloom/internal/store"
)

type scopeState struct {
	value   string
	runtime *ruleforge.Runtime
	binder  *binding.Binder
}

type configState struct {
	scopes      []scopeState
	scopeIndex  map[string]int
	metaPayload metaResponse
}

type Server struct {
	store     *store.Store
	staticDir string
	mu        sync.RWMutex
	config    *configState
}

type ruleRequest struct {
	Name    string       `json:"name"`
	Scope   string       `json:"scope,omitempty"`
	Tokens  []rule.Token `json:"tokens"`
	Version *int         `json:"version,omitempty"`
}

type ruleResponse struct {
	ID          int64        `json:"id"`
	Name        string       `json:"name"`
	Scope       string       `json:"scope"`
	Version     int          `json:"version"`
	Tokens      []rule.Token `json:"tokens"`
	Description string       `json:"description"`
	CreatedAt   string       `json:"createdAt"`
	UpdatedAt   string       `json:"updatedAt"`
}

type ruleVersionResponse struct {
	RuleID         int64        `json:"ruleId"`
	Version        int          `json:"version"`
	CurrentVersion int          `json:"currentVersion"`
	Name           string       `json:"name"`
	Scope          string       `json:"scope"`
	Tokens         []rule.Token `json:"tokens"`
	Description    string       `json:"description"`
	CreatedAt      string       `json:"createdAt"`
}

type previewResponse struct {
	Description string `json:"description"`
}

type errorResponse struct {
	Error      string `json:"error"`
	TokenIndex *int   `json:"tokenIndex,omitempty"`
}

type scopeMetaResponse struct {
	Value      string           `json:"value"`
	ConfigList []meta.Config    `json:"configList"`
	Connectors []meta.Connector `json:"connectors"`
	DataFields []meta.Field     `json:"dataFields"`
}

type metaOperatorOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type metaComponentOption struct {
	Value     string               `json:"value"`
	Label     string               `json:"label"`
	Operators []metaOperatorOption `json:"operators"`
}

type metaResponse struct {
	Scopes     []scopeMetaResponse   `json:"scopes"`
	Components []metaComponentOption `json:"components"`
}

var comparisonOperators = []rule.Operator{
	rule.OpEqual,
	rule.OpNotEqual,
	rule.OpIn,
	rule.OpNotIn,
	rule.OpGreaterThan,
	rule.OpGreaterThanOrEqual,
	rule.OpLessThan,
	rule.OpLessThanOrEqual,
}

func operatorOptions(operators []rule.Operator) []metaOperatorOption {
	options := make([]metaOperatorOption, 0, len(operators))
	for _, operator := range operators {
		options = append(options, metaOperatorOption{Value: operator.Symbol(), Label: operator.Label()})
	}
	return options
}

func configComponents() []metaComponentOption {
	all := operatorOptions(comparisonOperators)
	return []metaComponentOption{
		{Value: string(rule.ComponentSelect), Label: rule.ComponentSelect.Label(), Operators: all},
		{Value: string(rule.ComponentInput), Label: rule.ComponentInput.Label(), Operators: all},
		{
			Value:     string(rule.ComponentDatePicker),
			Label:     rule.ComponentDatePicker.Label(),
			Operators: operatorOptions(rule.OrderingOperators()),
		},
	}
}

type matchRequest struct {
	RuleID int64                      `json:"ruleId"`
	Data   map[string]json.RawMessage `json:"data"`
}

type matchResponse struct {
	ID              int64             `json:"id"`
	RuleID          int64             `json:"ruleId"`
	Scope           string            `json:"scope"`
	RuleName        string            `json:"ruleName"`
	RuleVersion     int               `json:"ruleVersion"`
	RuleDescription string            `json:"ruleDescription"`
	Data            json.RawMessage   `json:"data"`
	Matched         bool              `json:"matched"`
	Trace           string            `json:"trace"`
	TraceEntries    []rule.TraceEntry `json:"traceEntries"`
	Error           string            `json:"error,omitempty"`
	CreatedAt       string            `json:"createdAt"`
}

func NewHandler(st *store.Store, staticDir string) (http.Handler, error) {
	raw, err := st.GetConfig(context.Background())
	var state *configState
	switch {
	case err == nil:
		state, err = parseConfigState(raw)
		if err != nil {
			return nil, err
		}
	case errors.Is(err, store.ErrConfigMissing):
		state = emptyConfigState()
	default:
		return nil, err
	}
	server := &Server{store: st, staticDir: staticDir, config: state}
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

func parseConfigState(raw string) (*configState, error) {
	configs, err := config.Parse([]byte(raw))
	if err != nil {
		return nil, err
	}
	loaded, err := config.Build(configs)
	if err != nil {
		return nil, err
	}
	return buildConfigState(loaded)
}

func emptyConfigState() *configState {
	return &configState{
		scopes:      []scopeState{},
		scopeIndex:  map[string]int{},
		metaPayload: metaResponse{Scopes: []scopeMetaResponse{}, Components: configComponents()},
	}
}

func buildConfigState(loaded *config.Catalog) (*configState, error) {
	loadedScopes := loaded.Scopes()
	state := &configState{
		scopes:     make([]scopeState, 0, len(loadedScopes)),
		scopeIndex: make(map[string]int, len(loadedScopes)),
	}
	scopeMetas := make([]scopeMetaResponse, 0, len(loadedScopes))
	for _, scope := range loadedScopes {
		name := string(scope.Name)
		page := scope.Page
		if len(page.Configs) == 0 {
			return nil, fmt.Errorf("作用域没有可用条件: %s", name)
		}
		binder, err := binding.New(page.Fields)
		if err != nil {
			return nil, fmt.Errorf("初始化输入绑定失败: %w", err)
		}
		state.scopeIndex[name] = len(state.scopes)
		state.scopes = append(state.scopes, scopeState{
			value:   name,
			runtime: scope.Runtime,
			binder:  binder,
		})
		scopeMetas = append(scopeMetas, scopeMetaResponse{
			Value:      name,
			ConfigList: page.Configs,
			Connectors: page.Connectors,
			DataFields: page.Fields,
		})
	}
	state.metaPayload = metaResponse{Scopes: scopeMetas, Components: configComponents()}
	return state, nil
}

func (s *Server) currentConfig() *configState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.config
}

func (s *Server) handleMeta(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.currentConfig().metaPayload)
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
	state, err := parseConfigState(string(raw))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.mu.Lock()
	err = s.store.SaveConfig(r.Context(), string(raw))
	if err == nil {
		s.config = state
	}
	s.mu.Unlock()
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeRawJSON(w, http.StatusOK, raw)
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Scope  string       `json:"scope"`
		Tokens []rule.Token `json:"tokens"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	state := s.currentConfig()
	scope, ok := s.lookupScope(w, state, req.Scope)
	if !ok {
		return
	}
	doc, err := s.buildDocument(scope, req.Tokens)
	if err != nil {
		writeRuleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, previewResponse{Description: render.Describe(scope.runtime.Engine(), doc.Tokens)})
}

func (s *Server) handleListRules(w http.ResponseWriter, r *http.Request) {
	records, err := s.store.List(r.Context())
	if err != nil {
		s.internalError(w, err)
		return
	}
	state := s.currentConfig()
	result := make([]ruleResponse, 0, len(records))
	for _, record := range records {
		result = append(result, toResponse(state, record))
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleCreateRule(w http.ResponseWriter, r *http.Request) {
	req, ok := s.decodeRuleRequest(w, r)
	if !ok {
		return
	}
	state := s.currentConfig()
	scope, ok := s.lookupScope(w, state, req.Scope)
	if !ok {
		return
	}
	doc, err := s.buildDocument(scope, req.Tokens)
	if err != nil {
		writeRuleError(w, err)
		return
	}
	description := render.Describe(scope.runtime.Engine(), doc.Tokens)
	created, err := s.store.Create(r.Context(), req.Name, doc, description)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toResponse(state, created))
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
	writeJSON(w, http.StatusOK, toResponse(s.currentConfig(), record))
}

func (s *Server) handleUpdateRule(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	req, ok := s.decodeRuleRequest(w, r)
	if !ok {
		return
	}
	state := s.currentConfig()
	existing, err := s.store.Get(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, store.ErrNotFound.Error())
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	scopeName := existing.Document.Scope
	if requested := strings.TrimSpace(req.Scope); requested != "" && requested != scopeName {
		writeError(w, http.StatusBadRequest, "规则作用域不可修改")
		return
	}
	scope, ok := s.lookupScope(w, state, scopeName)
	if !ok {
		return
	}
	doc, err := s.buildDocument(scope, req.Tokens)
	if err != nil {
		writeRuleError(w, err)
		return
	}
	description := render.Describe(scope.runtime.Engine(), doc.Tokens)
	updated, err := s.store.Update(r.Context(), id, req.Name, doc, description, req.Version)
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
	writeJSON(w, http.StatusOK, toResponse(state, updated))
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

func (s *Server) handleCreateMatch(w http.ResponseWriter, r *http.Request) {
	var req matchRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.RuleID <= 0 {
		writeError(w, http.StatusBadRequest, "规则编号必须为正整数")
		return
	}
	record, err := s.store.Get(r.Context(), req.RuleID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, store.ErrNotFound.Error())
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	state := s.currentConfig()
	scope, ok := s.lookupScope(w, state, record.Document.Scope)
	if !ok {
		return
	}
	ctx, err := scope.binder.BuildContext(req.Data)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	data, err := encodeMatchData(req.Data)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	entry := store.MatchLog{
		RuleID:          record.ID,
		Scope:           scope.value,
		RuleName:        record.Name,
		RuleVersion:     record.Version,
		RuleDescription: render.Describe(scope.runtime.Engine(), record.Document.Tokens),
		Data:            data,
	}
	result := scope.runtime.MatchDocument(record.Document, ctx)
	entry.Trace = result.Trace
	entry.TraceEntries = result.TraceEntries
	if result.Err != nil {
		entry.Err = result.Err.Error()
	} else {
		entry.Matched = result.Matched
	}
	saved, err := s.store.CreateMatch(r.Context(), entry)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toMatchResponse(saved))
}

func (s *Server) handleListMatches(w http.ResponseWriter, r *http.Request) {
	records, err := s.store.ListMatches(r.Context())
	if err != nil {
		s.internalError(w, err)
		return
	}
	result := make([]matchResponse, 0, len(records))
	for _, record := range records {
		result = append(result, toMatchResponse(record))
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleGetMatch(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	record, err := s.store.GetMatch(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "匹配记录不存在")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toMatchResponse(record))
}

func encodeMatchData(data map[string]json.RawMessage) (json.RawMessage, error) {
	if len(data) == 0 {
		return json.RawMessage("{}"), nil
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("序列化匹配数据失败: %w", err)
	}
	return raw, nil
}

func toMatchResponse(record store.MatchLog) matchResponse {
	data := record.Data
	if len(data) == 0 {
		data = json.RawMessage("{}")
	}
	entries := record.TraceEntries
	if entries == nil {
		entries = []rule.TraceEntry{}
	}
	return matchResponse{
		ID:              record.ID,
		RuleID:          record.RuleID,
		Scope:           record.Scope,
		RuleName:        record.RuleName,
		RuleVersion:     record.RuleVersion,
		RuleDescription: record.RuleDescription,
		Data:            data,
		Matched:         record.Matched,
		Trace:           record.Trace,
		TraceEntries:    entries,
		Error:           record.Err,
		CreatedAt:       record.CreatedAt,
	}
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

func (c *configState) scope(name string) (scopeState, bool) {
	index, ok := c.scopeIndex[name]
	if !ok {
		return scopeState{}, false
	}
	return c.scopes[index], true
}

func (s *Server) lookupScope(w http.ResponseWriter, state *configState, name string) (scopeState, bool) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		writeError(w, http.StatusBadRequest, "缺少作用域 scope")
		return scopeState{}, false
	}
	scope, ok := state.scope(trimmed)
	if !ok {
		writeError(w, http.StatusBadRequest, "未知作用域: "+trimmed)
		return scopeState{}, false
	}
	return scope, true
}

func (s *Server) decodeRuleRequest(w http.ResponseWriter, r *http.Request) (ruleRequest, bool) {
	var req ruleRequest
	if !decodeJSON(w, r, &req) {
		return req, false
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Scope = strings.TrimSpace(req.Scope)
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "规则名称不能为空")
		return req, false
	}
	if req.Version != nil && *req.Version <= 0 {
		writeError(w, http.StatusBadRequest, "规则版本号必须为正整数")
		return req, false
	}
	return req, true
}

func (s *Server) buildDocument(scope scopeState, tokens []rule.Token) (rule.Document, error) {
	doc := rule.NewDocument(scope.value, tokens)
	if err := scope.runtime.ValidateDocument(doc); err != nil {
		return rule.Document{}, err
	}
	return doc, nil
}

func toResponse(state *configState, record store.Rule) ruleResponse {
	tokens := record.Document.Tokens
	if tokens == nil {
		tokens = []rule.Token{}
	}
	scopeName := record.Document.Scope
	description := ""
	if scope, ok := state.scope(scopeName); ok {
		description = render.Describe(scope.runtime.Engine(), tokens)
	}
	return ruleResponse{
		ID:          record.ID,
		Name:        record.Name,
		Scope:       scopeName,
		Version:     record.Version,
		Tokens:      tokens,
		Description: description,
		CreatedAt:   record.CreatedAt,
		UpdatedAt:   record.UpdatedAt,
	}
}

func (s *Server) handleListRuleVersions(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	versions, err := s.store.ListVersions(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, store.ErrNotFound.Error())
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	currentVersion, err := s.store.CurrentVersion(r.Context(), id)
	if err != nil {
		s.internalError(w, err)
		return
	}
	state := s.currentConfig()
	result := make([]ruleVersionResponse, 0, len(versions))
	for _, version := range versions {
		result = append(result, toVersionResponse(state, version, currentVersion))
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleGetRuleVersion(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	version, err := strconv.Atoi(r.PathValue("version"))
	if err != nil || version <= 0 {
		writeError(w, http.StatusBadRequest, "无效的规则版本号")
		return
	}
	record, err := s.store.GetVersion(r.Context(), id, version)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "规则版本不存在")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	currentVersion, err := s.store.CurrentVersion(r.Context(), id)
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toVersionResponse(s.currentConfig(), record, currentVersion))
}

func toVersionResponse(state *configState, record store.RuleVersion, currentVersion int) ruleVersionResponse {
	tokens := record.Document.Tokens
	if tokens == nil {
		tokens = []rule.Token{}
	}
	description := record.Description
	if description == "" {
		if scope, ok := state.scope(record.Scope); ok {
			description = render.Describe(scope.runtime.Engine(), tokens)
		}
	}
	return ruleVersionResponse{
		RuleID:         record.RuleID,
		Version:        record.Version,
		CurrentVersion: currentVersion,
		Name:           record.Name,
		Scope:          record.Scope,
		Tokens:         tokens,
		Description:    description,
		CreatedAt:      record.CreatedAt,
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

func writeRawJSON(w http.ResponseWriter, status int, payload []byte) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if _, err := w.Write(append(payload, '\n')); err != nil {
		log.Printf("ruleloom: 写入响应失败: %v", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("ruleloom: 写入响应失败: %v", err)
	}
}
