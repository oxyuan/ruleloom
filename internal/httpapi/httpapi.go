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
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/oxyuan/ruleforge"
	"github.com/oxyuan/ruleforge/condition"
	"github.com/oxyuan/ruleforge/engine"
	"github.com/oxyuan/ruleforge/meta"
	"github.com/oxyuan/ruleforge/render"
	"github.com/oxyuan/ruleforge/rule"
	"github.com/oxyuan/ruleloom/internal/rules"
	"github.com/oxyuan/ruleloom/internal/store"
)

type Server struct {
	store     *store.Store
	runtime   *ruleforge.Runtime
	scope     condition.Scope
	fields    []rules.Field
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

type metaResponse struct {
	meta.Page
	DataFields []rules.Field `json:"dataFields"`
}

type matchRequest struct {
	RuleID int64                      `json:"ruleId"`
	Data   map[string]json.RawMessage `json:"data"`
}

type matchResponse struct {
	ID              int64             `json:"id"`
	RuleID          int64             `json:"ruleId"`
	RuleName        string            `json:"ruleName"`
	RuleRevision    int               `json:"ruleRevision"`
	RuleDescription string            `json:"ruleDescription"`
	Data            json.RawMessage   `json:"data"`
	Matched         bool              `json:"matched"`
	Trace           string            `json:"trace"`
	TraceEntries    []rule.TraceEntry `json:"traceEntries"`
	Error           string            `json:"error,omitempty"`
	CreatedAt       string            `json:"createdAt"`
}

func NewHandler(st *store.Store, loaded *rules.Loaded, staticDir string) http.Handler {
	server := &Server{store: st, runtime: loaded.Runtime, scope: loaded.Scope, fields: loaded.Fields, staticDir: staticDir}
	page, err := loaded.Runtime.PageForScope(loaded.Scope)
	if err == nil && len(page.Configs) == 0 {
		err = fmt.Errorf("作用域没有可用条件: %s", loaded.Scope)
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
	mux.HandleFunc("GET /api/matches", server.handleListMatches)
	mux.HandleFunc("POST /api/matches", server.handleCreateMatch)
	mux.HandleFunc("GET /api/matches/{id}", server.handleGetMatch)
	mux.HandleFunc("/api/", server.handleAPINotFound)
	mux.HandleFunc("/", server.handleStatic)
	return mux
}

func (s *Server) handleMeta(w http.ResponseWriter, _ *http.Request) {
	if s.metaErr != nil {
		writeError(w, http.StatusInternalServerError, s.metaErr.Error())
		return
	}
	writeJSON(w, http.StatusOK, metaResponse{Page: s.metaPage, DataFields: s.fields})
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
	ctx, err := s.buildMatchContext(req.Data)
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
		RuleName:        record.Name,
		RuleRevision:    record.Revision,
		RuleDescription: render.Describe(s.runtime.Engine(), record.Document.Tokens),
		Data:            data,
	}
	result := s.runtime.MatchDocument(record.Document, ctx)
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

func (s *Server) buildMatchContext(data map[string]json.RawMessage) (*rule.Context, error) {
	ctx := rule.NewContext()
	known := make(map[string]rules.Field, len(s.fields))
	for _, field := range s.fields {
		known[field.Key] = field
	}
	keys := make([]string, 0, len(data))
	for key := range data {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		field, ok := known[key]
		if !ok {
			return nil, fmt.Errorf("未知数据字段: %s", key)
		}
		raw := data[key]
		if len(raw) == 0 || string(raw) == "null" {
			continue
		}
		switch field.Component {
		case string(rule.ComponentSelect), string(rule.ComponentInput):
			values, err := parseMatchInts(raw)
			if err != nil {
				return nil, fmt.Errorf("数据字段「%s」需要整数或整数数组", field.Label)
			}
			if field.Component == string(rule.ComponentSelect) {
				if err := validateMatchOptions(field, values); err != nil {
					return nil, err
				}
			}
			ctx.Set(key, values)
		case string(rule.ComponentDatePicker):
			values, err := parseMatchDates(raw)
			if err != nil {
				return nil, fmt.Errorf("数据字段「%s」%s", field.Label, err.Error())
			}
			ctx.Set(key, values)
		default:
			return nil, fmt.Errorf("数据字段「%s」组件不受支持", field.Label)
		}
	}
	return ctx, nil
}

func parseMatchInts(raw json.RawMessage) ([]int, error) {
	var single int
	if err := json.Unmarshal(raw, &single); err == nil {
		return []int{single}, nil
	}
	var multiple []int
	if err := json.Unmarshal(raw, &multiple); err != nil {
		return nil, err
	}
	if multiple == nil {
		return []int{}, nil
	}
	return multiple, nil
}

func validateMatchOptions(field rules.Field, values []int) error {
	if len(field.Options) == 0 {
		return nil
	}
	allowed := make(map[int]struct{}, len(field.Options))
	for _, option := range field.Options {
		code, err := strconv.Atoi(strings.TrimSpace(option.Value))
		if err != nil {
			continue
		}
		allowed[code] = struct{}{}
	}
	for _, value := range values {
		if _, ok := allowed[value]; !ok {
			return fmt.Errorf("数据字段「%s」的值 %d 不在可选范围内", field.Label, value)
		}
	}
	return nil
}

func parseMatchDates(raw json.RawMessage) ([]time.Time, error) {
	var rawValues []string
	if err := json.Unmarshal(raw, &rawValues); err != nil {
		var single string
		if err := json.Unmarshal(raw, &single); err != nil {
			return nil, fmt.Errorf("需要日期字符串或日期字符串数组")
		}
		rawValues = []string{single}
	}
	dates := make([]time.Time, 0, len(rawValues))
	for _, value := range rawValues {
		date, err := condition.ParseDate(value)
		if err != nil {
			return nil, fmt.Errorf("日期格式无效: %s", value)
		}
		dates = append(dates, date)
	}
	return dates, nil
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
		RuleName:        record.RuleName,
		RuleRevision:    record.RuleRevision,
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
