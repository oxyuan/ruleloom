package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/oxyuan/ruleforge/config"
	"github.com/oxyuan/ruleforge/rule"
	"github.com/oxyuan/ruleloom/internal/store"
)

type ruleRequest struct {
	Name    string       `json:"name"`
	Scope   string       `json:"scope,omitempty"`
	Tokens  []rule.Token `json:"tokens"`
	Version *int         `json:"version,omitempty"`
}

type ruleResponse struct {
	ID          int64             `json:"id"`
	Name        string            `json:"name"`
	Scope       string            `json:"scope"`
	Version     int               `json:"version"`
	Tokens      []rule.Token      `json:"tokens"`
	Expression  []rule.Expression `json:"expression"`
	Description string            `json:"description"`
	CreatedAt   string            `json:"createdAt"`
	UpdatedAt   string            `json:"updatedAt"`
}

type ruleVersionResponse struct {
	RuleID         int64             `json:"ruleId"`
	Version        int               `json:"version"`
	CurrentVersion int               `json:"currentVersion"`
	Name           string            `json:"name"`
	Scope          string            `json:"scope"`
	Tokens         []rule.Token      `json:"tokens"`
	Expression     []rule.Expression `json:"expression"`
	Description    string            `json:"description"`
	CreatedAt      string            `json:"createdAt"`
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
	doc, err := buildDocument(scope, req.Tokens)
	if err != nil {
		writeRuleError(w, err, req.Tokens)
		return
	}
	description := scope.Runtime.Describe(doc.Tokens)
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
	doc, err := buildDocument(scope, req.Tokens)
	if err != nil {
		writeRuleError(w, err, req.Tokens)
		return
	}
	description := scope.Runtime.Describe(doc.Tokens)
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

func buildDocument(scope config.Scope, tokens []rule.Token) (rule.Document, error) {
	doc := rule.NewDocument(string(scope.Name), tokens)
	if err := scope.Runtime.ValidateDocument(doc); err != nil {
		return rule.Document{}, err
	}
	return doc, nil
}

func toResponse(state *config.Catalog, record store.Rule) ruleResponse {
	tokens := record.Document.Tokens
	if tokens == nil {
		tokens = []rule.Token{}
	}
	scopeName := record.Document.Scope
	description := ""
	if scope, ok := state.FindScope(scopeName); ok {
		description = scope.Runtime.Describe(tokens)
	}
	return ruleResponse{
		ID:          record.ID,
		Name:        record.Name,
		Scope:       scopeName,
		Version:     record.Version,
		Tokens:      tokens,
		Expression:  expressionOf(tokens),
		Description: description,
		CreatedAt:   record.CreatedAt,
		UpdatedAt:   record.UpdatedAt,
	}
}

func expressionOf(tokens []rule.Token) []rule.Expression {
	expressions, err := rule.ParseExpression(tokens)
	if err != nil {
		return []rule.Expression{}
	}
	return expressions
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

func toVersionResponse(state *config.Catalog, record store.RuleVersion, currentVersion int) ruleVersionResponse {
	tokens := record.Document.Tokens
	if tokens == nil {
		tokens = []rule.Token{}
	}
	description := record.Description
	if description == "" {
		if scope, ok := state.FindScope(record.Scope); ok {
			description = scope.Runtime.Describe(tokens)
		}
	}
	return ruleVersionResponse{
		RuleID:         record.RuleID,
		Version:        record.Version,
		CurrentVersion: currentVersion,
		Name:           record.Name,
		Scope:          record.Scope,
		Tokens:         tokens,
		Expression:     expressionOf(tokens),
		Description:    description,
		CreatedAt:      record.CreatedAt,
	}
}
