package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/oxyuan/ruleforge/render"
	"github.com/oxyuan/ruleforge/rule"
	"github.com/oxyuan/ruleloom/internal/store"
)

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
