package httpapi

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/oxyuan/ruleforge"
	"github.com/oxyuan/ruleforge/binding"
	"github.com/oxyuan/ruleforge/config"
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

type previewResponse struct {
	Description string `json:"description"`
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
