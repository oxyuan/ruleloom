package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/oxyuan/ruleforge/condition"
	"github.com/oxyuan/ruleforge/config"
	"github.com/oxyuan/ruleforge/meta"
	"github.com/oxyuan/ruleforge/rule"
	"github.com/oxyuan/ruleloom/internal/httpapi"
	"github.com/oxyuan/ruleloom/internal/store"
)

type rulePayload struct {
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

type errorResponse struct {
	Error      string `json:"error"`
	TokenIndex *int   `json:"tokenIndex"`
}

const defaultConfigJSON = `[
  {
    "scope": "order",
    "conditions": [
      {
        "code": 1,
        "label": "标签",
        "component": "select",
        "operators": ["=", "≠", "in", "not in"],
        "options": [
          { "value": "1", "label": "常规" },
          { "value": "2", "label": "加急" },
          { "value": "3", "label": "夜间" },
          { "value": "8", "label": "归档" }
        ],
        "contextKey": "tags"
      },
      {
        "code": 2,
        "label": "优先级",
        "component": "select",
        "operators": ["=", "≠", "in", "not in"],
        "options": [
          { "value": "1", "label": "低" },
          { "value": "2", "label": "中" },
          { "value": "3", "label": "高" },
          { "value": "8", "label": "紧急" }
        ],
        "contextKey": "priorities"
      },
      {
        "code": 3,
        "label": "状态",
        "component": "select",
        "operators": ["=", "≠", "in", "not in"],
        "options": [
          { "value": "1", "label": "待处理" },
          { "value": "2", "label": "已完成" },
          { "value": "3", "label": "已取消" }
        ],
        "contextKey": "statuses"
      },
      {
        "code": 11,
        "label": "评分",
        "component": "input",
        "operators": ["=", ">", "≥", "<", "≤"],
        "unit": "分",
        "contextKey": "scores"
      },
      {
        "code": 12,
        "label": "发生时间",
        "component": "datepicker",
        "operators": [">", "≥", "<", "≤"],
        "unit": "年月日",
        "contextKey": "occurredAt"
      }
    ]
  },
  {
    "scope": "invoice",
    "conditions": [
      {
        "code": 1,
        "label": "单据类型",
        "component": "select",
        "operators": ["=", "≠", "in", "not in"],
        "options": [
          { "value": "1", "label": "普通" },
          { "value": "2", "label": "专用" }
        ],
        "contextKey": "invoiceTypes"
      },
      {
        "code": 2,
        "label": "金额",
        "component": "input",
        "operators": ["=", ">", "≥", "<", "≤"],
        "unit": "元",
        "contextKey": "amounts"
      },
      {
        "code": 3,
        "label": "开票日期",
        "component": "datepicker",
        "operators": [">", "≥", "<", "≤"],
        "unit": "年月日",
        "contextKey": "issuedAt"
      }
    ]
  }
]`

func defaultConfigRaw(t *testing.T) string {
	t.Helper()
	return defaultConfigJSON
}

func newTestServerWithConfig(t *testing.T, config string, staticDir string) *httptest.Server {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "rules.db"))
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	if err := st.SaveConfig(context.Background(), config); err != nil {
		t.Fatalf("写入规则配置失败: %v", err)
	}
	handler, err := httpapi.NewHandler(st, staticDir)
	if err != nil {
		t.Fatalf("初始化服务失败: %v", err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(func() {
		server.Close()
		st.Close()
	})
	return server
}

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	return newTestServerWithConfig(t, defaultConfigRaw(t), "")
}

func doJSON(t *testing.T, method, url string, payload any) (int, []byte) {
	t.Helper()
	var body io.Reader
	switch value := payload.(type) {
	case nil:
	case string:
		body = strings.NewReader(value)
	default:
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatalf("序列化请求失败: %v", err)
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("读取响应失败: %v", err)
	}
	return resp.StatusCode, raw
}

func decode[T any](t *testing.T, raw []byte) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("解析响应失败: %v (%s)", err, raw)
	}
	return value
}

type scopeMetaResponse struct {
	Value      string        `json:"value"`
	ConfigList []meta.Config `json:"configList"`
	Connectors []struct {
		Value string `json:"value"`
	} `json:"connectors"`
	DataFields []struct {
		Key       string `json:"key"`
		Label     string `json:"label"`
		Component string `json:"component"`
	} `json:"dataFields"`
}

func TestMetaEndpoint(t *testing.T) {
	server := newTestServer(t)

	status, raw := doJSON(t, http.MethodGet, server.URL+"/api/meta", nil)
	if status != http.StatusOK {
		t.Fatalf("读取元数据失败: %d %s", status, raw)
	}
	response := decode[struct {
		Scopes     []scopeMetaResponse `json:"scopes"`
		Components []struct {
			Value     string `json:"value"`
			Label     string `json:"label"`
			Operators []struct {
				Value string `json:"value"`
				Label string `json:"label"`
			} `json:"operators"`
		} `json:"components"`
	}](t, raw)
	if len(response.Scopes) != 2 || response.Scopes[0].Value != "order" || response.Scopes[1].Value != "invoice" {
		t.Fatalf("作用域元数据不正确: %+v", response.Scopes)
	}
	if len(response.Components) != 3 {
		t.Fatalf("控件配置数量不正确: %+v", response.Components)
	}
	if response.Components[0].Value != "select" || response.Components[0].Label != "下拉选择器" ||
		len(response.Components[0].Operators) != 8 || response.Components[0].Operators[1].Value != "≠" ||
		response.Components[0].Operators[1].Label != "不等于" {
		t.Fatalf("下拉选择器操作符配置不正确: %+v", response.Components[0])
	}
	if response.Components[2].Value != "datepicker" || len(response.Components[2].Operators) != 4 ||
		response.Components[2].Operators[0].Value != ">" {
		t.Fatalf("日期选择器操作符配置不正确: %+v", response.Components[2])
	}
	order := response.Scopes[0]
	if len(order.Connectors) != 4 {
		t.Fatalf("连接符数量不正确: %+v", order.Connectors)
	}
	wantConnectors := []string{"1", "2", "3", "4"}
	for i, want := range wantConnectors {
		if order.Connectors[i].Value != want {
			t.Fatalf("连接符顺序不正确: %+v", order.Connectors)
		}
	}
	if len(order.ConfigList) != 5 {
		t.Fatalf("条件配置数量不正确: %d", len(order.ConfigList))
	}
	configs := make(map[string]meta.Config, len(order.ConfigList))
	for _, config := range order.ConfigList {
		configs[config.Value] = config
	}
	tag, ok := configs["1"]
	if !ok || tag.Label != "标签" {
		t.Fatalf("缺少标签条件配置: %+v", order.ConfigList)
	}
	if len(tag.Chain) != 2 || tag.Chain[0].Kind != rule.KindOperator || tag.Chain[1].Kind != rule.KindValue {
		t.Fatalf("标签条件链结构不正确: %+v", tag)
	}
	if len(tag.Chain[0].Enums) != 4 || tag.Chain[0].Enums[0].Value != "11" || tag.Chain[0].Enums[0].Label != "等于" {
		t.Fatalf("标签条件符号列表不正确: %+v", tag.Chain[0].Enums)
	}
	if tag.ContextKey != "tags" || len(tag.Chain[0].Operators) != 4 || !tag.Chain[0].Operators[0].MultipleValues || tag.Chain[0].Operators[1].MultipleValues {
		t.Fatalf("标签条件输入键或操作符语义不正确: %+v", tag)
	}
	if tag.Chain[1].Component != rule.ComponentSelect || len(tag.Chain[1].Enums) != 4 {
		t.Fatalf("标签条件右值配置不正确: %+v", tag.Chain[1])
	}

	score := configs["11"]
	if len(score.Chain[0].Enums) != 5 || score.Chain[1].Component != rule.ComponentInput || score.Chain[1].Description != "分" {
		t.Fatalf("评分条件配置不正确: %+v", score)
	}
	if score.Chain[1].Enums == nil || len(score.Chain[1].Enums) != 0 {
		t.Fatalf("评分条件右值应为空枚举: %#v", score.Chain[1].Enums)
	}
	date := configs["12"]
	if date.Chain[1].Component != rule.ComponentDatePicker || date.Chain[1].Description != "年月日" || len(date.Chain[0].Enums) != 4 {
		t.Fatalf("发生时间条件配置不正确: %+v", date)
	}
	if len(order.DataFields) != 5 || order.DataFields[0].Key != "tags" || order.DataFields[0].Label != "标签" {
		t.Fatalf("order 匹配数据字段不正确: %+v", order.DataFields)
	}

	invoice := response.Scopes[1]
	if len(invoice.ConfigList) != 3 || invoice.ConfigList[0].Label != "单据类型" {
		t.Fatalf("invoice 条件配置不正确: %+v", invoice.ConfigList)
	}
	if len(invoice.DataFields) != 3 || invoice.DataFields[0].Key != "invoiceTypes" || invoice.DataFields[1].Key != "amounts" {
		t.Fatalf("invoice 匹配数据字段不正确: %+v", invoice.DataFields)
	}

	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/missing", nil)
	if status != http.StatusNotFound {
		t.Fatalf("未知接口应返回 404: %d %s", status, raw)
	}
}

func TestConfigEndpoint(t *testing.T) {
	server := newTestServer(t)

	status, raw := doJSON(t, http.MethodGet, server.URL+"/api/config", nil)
	if status != http.StatusOK {
		t.Fatalf("读取规则配置失败: %d %s", status, raw)
	}
	configs := decode[[]config.Config](t, raw)
	if len(configs) != 2 || configs[0].Scope != "order" || configs[1].Scope != "invoice" {
		t.Fatalf("规则配置内容不正确: %+v", configs)
	}

	configs = append(configs, config.Config{
		Scope: "ticket",
		Conditions: []config.ConditionConfig{{
			Code:       1,
			Label:      "工单类型",
			Component:  "select",
			Operators:  []string{"="},
			Options:    []condition.Option{{Value: "1", Label: "故障"}},
			ContextKey: "ticketTypes",
		}},
	})
	updatedRaw, err := json.Marshal(configs)
	if err != nil {
		t.Fatalf("序列化配置失败: %v", err)
	}
	status, raw = doJSON(t, http.MethodPut, server.URL+"/api/config", string(updatedRaw))
	if status != http.StatusOK {
		t.Fatalf("保存规则配置失败: %d %s", status, raw)
	}

	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/config", nil)
	if status != http.StatusOK {
		t.Fatalf("读取更新后的规则配置失败: %d %s", status, raw)
	}
	reloaded := decode[[]config.Config](t, raw)
	if len(reloaded) != 3 || reloaded[2].Scope != "ticket" {
		t.Fatalf("保存后的规则配置不正确: %+v", reloaded)
	}

	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/meta", nil)
	if status != http.StatusOK {
		t.Fatalf("读取更新后的元数据失败: %d %s", status, raw)
	}
	metaResponse := decode[struct {
		Scopes []scopeMetaResponse `json:"scopes"`
	}](t, raw)
	if len(metaResponse.Scopes) != 3 || metaResponse.Scopes[2].Value != "ticket" {
		t.Fatalf("更新后的作用域元数据不正确: %+v", metaResponse.Scopes)
	}
	if len(metaResponse.Scopes[2].DataFields) != 1 || metaResponse.Scopes[2].DataFields[0].Key != "ticketTypes" {
		t.Fatalf("更新后的匹配数据字段不正确: %+v", metaResponse.Scopes[2].DataFields)
	}

	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/rules", rulePayload{
		Name:  "故障工单",
		Scope: "ticket",
		Tokens: []rule.Token{
			rule.NewConditionToken(1), rule.NewOperatorToken(rule.OpEqual), rule.NewValueToken("1"),
		},
	})
	if status != http.StatusCreated {
		t.Fatalf("创建新作用域规则失败: %d %s", status, raw)
	}
	created := decode[ruleResponse](t, raw)
	if created.Scope != "ticket" || !strings.Contains(created.Description, "工单类型") {
		t.Fatalf("新作用域规则结果不正确: %+v", created)
	}
	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/matches", map[string]any{
		"ruleId": created.ID,
		"data":   map[string]any{"ticketTypes": []int{1}},
	})
	if status != http.StatusCreated {
		t.Fatalf("匹配新作用域规则失败: %d %s", status, raw)
	}
	hit := decode[matchResponse](t, raw)
	if !hit.Matched || hit.Scope != "ticket" {
		t.Fatalf("新作用域匹配结果不正确: %+v", hit)
	}

	invalidCases := []struct {
		name        string
		config      string
		wantMessage string
	}{
		{name: "非法JSON", config: `[{"scope":`, wantMessage: "解析规则配置失败"},
		{name: "未知字段", config: `[{"scope":"order","conditions":[],"extra":1}]`, wantMessage: "解析规则配置失败"},
		{name: "条件为空", config: `[{"scope":"order","conditions":[]}]`, wantMessage: "缺少条件列表"},
		{
			name: "作用域重复",
			config: `[
				{"scope":"order","conditions":[{"code":1,"label":"标签","component":"select","operators":["="],"options":[{"value":"1","label":"常规"}]}]},
				{"scope":"order","conditions":[{"code":1,"label":"标签","component":"select","operators":["="],"options":[{"value":"1","label":"常规"}]}]}
			]`,
			wantMessage: "作用域重复",
		},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			status, raw := doJSON(t, http.MethodPut, server.URL+"/api/config", tc.config)
			if status != http.StatusBadRequest {
				t.Fatalf("非法配置应返回 400: %d %s", status, raw)
			}
			if !strings.Contains(string(raw), tc.wantMessage) {
				t.Fatalf("错误信息应包含 %q: %s", tc.wantMessage, raw)
			}
		})
	}
	oversized := "[" + strings.Repeat(" ", 1<<20) + "]"
	status, raw = doJSON(t, http.MethodPut, server.URL+"/api/config", oversized)
	if status != http.StatusRequestEntityTooLarge {
		t.Fatalf("超大配置请求应返回 413: %d %s", status, raw)
	}

	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/config", nil)
	if status != http.StatusOK {
		t.Fatalf("读取配置失败: %d %s", status, raw)
	}
	if len(decode[[]config.Config](t, raw)) != 3 {
		t.Fatalf("非法配置不应覆盖已保存配置")
	}
}

func TestUnconfiguredServerAllowsConfigImport(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "empty.db"))
	if err != nil {
		t.Fatalf("打开空数据库失败: %v", err)
	}
	handler, err := httpapi.NewHandler(st, "")
	if err != nil {
		t.Fatalf("空配置启动服务失败: %v", err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(func() {
		server.Close()
		st.Close()
	})

	status, raw := doJSON(t, http.MethodGet, server.URL+"/api/meta", nil)
	if status != http.StatusOK {
		t.Fatalf("未配置时读取元数据失败: %d %s", status, raw)
	}
	emptyMeta := decode[struct {
		Scopes     []scopeMetaResponse `json:"scopes"`
		Components []struct {
			Value string `json:"value"`
		} `json:"components"`
	}](t, raw)
	if emptyMeta.Scopes == nil || len(emptyMeta.Scopes) != 0 {
		t.Fatalf("未配置时作用域应为空数组: %+v", emptyMeta.Scopes)
	}
	if len(emptyMeta.Components) != 3 || emptyMeta.Components[0].Value != "select" {
		t.Fatalf("未配置时仍应返回控件配置: %+v", emptyMeta.Components)
	}

	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/config", nil)
	if status != http.StatusNotFound || !strings.Contains(string(raw), "规则配置尚未设置") {
		t.Fatalf("未配置时读取配置应返回 404: %d %s", status, raw)
	}
	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/rules", rulePayload{
		Name:  "未配置规则",
		Scope: "order",
		Tokens: []rule.Token{
			rule.NewConditionToken(1), rule.NewOperatorToken(rule.OpEqual), rule.NewValueToken("2"),
		},
	})
	if status != http.StatusBadRequest || !strings.Contains(string(raw), "未知作用域") {
		t.Fatalf("未配置时创建规则应返回 400: %d %s", status, raw)
	}

	status, raw = doJSON(t, http.MethodPut, server.URL+"/api/config", defaultConfigRaw(t))
	if status != http.StatusOK {
		t.Fatalf("导入规则配置失败: %d %s", status, raw)
	}
	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/meta", nil)
	if status != http.StatusOK {
		t.Fatalf("导入后读取元数据失败: %d %s", status, raw)
	}
	importedMeta := decode[struct {
		Scopes []scopeMetaResponse `json:"scopes"`
	}](t, raw)
	if len(importedMeta.Scopes) != 2 || importedMeta.Scopes[0].Value != "order" {
		t.Fatalf("导入后作用域元数据不正确: %+v", importedMeta.Scopes)
	}
	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/rules", rulePayload{
		Name:  "导入后规则",
		Scope: "order",
		Tokens: []rule.Token{
			rule.NewConditionToken(1), rule.NewOperatorToken(rule.OpEqual), rule.NewValueToken("2"),
		},
	})
	if status != http.StatusCreated {
		t.Fatalf("导入配置后创建规则失败: %d %s", status, raw)
	}
}

func TestPreviewEndpoint(t *testing.T) {
	server := newTestServer(t)

	complexTokens := []rule.Token{
		rule.NewConditionToken(1), rule.NewOperatorToken(rule.OpEqual), rule.NewValueToken("1"),
		rule.NewOperatorToken(rule.OpAnd),
		rule.NewOperatorToken(rule.OpLeftParen),
		rule.NewConditionToken(2), rule.NewOperatorToken(rule.OpIn), rule.NewValueToken("2,3"),
		rule.NewOperatorToken(rule.OpOr),
		rule.NewConditionToken(3), rule.NewOperatorToken(rule.OpEqual), rule.NewValueToken("2"),
		rule.NewOperatorToken(rule.OpRightParen),
	}
	status, raw := doJSON(t, http.MethodPost, server.URL+"/api/preview", map[string]any{
		"scope":  "order",
		"tokens": complexTokens,
	})
	if status != http.StatusOK {
		t.Fatalf("预览合法规则失败: %d %s", status, raw)
	}
	preview := decode[struct {
		Description string `json:"description"`
	}](t, raw)
	for _, want := range []string{"标签", "优先级", "状态", "&&", "||"} {
		if !strings.Contains(preview.Description, want) {
			t.Fatalf("预览描述缺少 %q: %s", want, preview.Description)
		}
	}

	cases := []struct {
		name            string
		tokens          []rule.Token
		wantIndex       int
		wantMessagePart string
	}{
		{
			name: "操作符不被条件支持",
			tokens: []rule.Token{
				rule.NewConditionToken(1), rule.NewOperatorToken(rule.OpGreaterThan), rule.NewValueToken("2"),
			},
			wantIndex:       1,
			wantMessagePart: "大于",
		},
		{
			name: "枚举值非法",
			tokens: []rule.Token{
				rule.NewConditionToken(1), rule.NewOperatorToken(rule.OpEqual), rule.NewValueToken("9"),
			},
			wantIndex:       2,
			wantMessagePart: "标签",
		},
		{
			name: "括号不匹配",
			tokens: []rule.Token{
				rule.NewOperatorToken(rule.OpLeftParen),
				rule.NewConditionToken(1), rule.NewOperatorToken(rule.OpEqual), rule.NewValueToken("1"),
			},
			wantIndex:       -1,
			wantMessagePart: "括号",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, raw := doJSON(t, http.MethodPost, server.URL+"/api/preview", map[string]any{
				"scope":  "order",
				"tokens": tc.tokens,
			})
			if status != http.StatusBadRequest {
				t.Fatalf("非法规则应返回 400: %d %s", status, raw)
			}
			body := decode[errorResponse](t, raw)
			if !strings.Contains(body.Error, tc.wantMessagePart) {
				t.Fatalf("错误信息缺少 %q: %s", tc.wantMessagePart, body.Error)
			}
			if tc.wantIndex >= 0 {
				if body.TokenIndex == nil || *body.TokenIndex != tc.wantIndex {
					t.Fatalf("错误位置不正确: %v, 期望 %d", body.TokenIndex, tc.wantIndex)
				}
			}
		})
	}

	invoiceTokens := []rule.Token{
		rule.NewConditionToken(1), rule.NewOperatorToken(rule.OpEqual), rule.NewValueToken("2"),
	}
	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/preview", map[string]any{
		"scope":  "invoice",
		"tokens": invoiceTokens,
	})
	if status != http.StatusOK || !strings.Contains(string(raw), "单据类型") {
		t.Fatalf("invoice 作用域预览不正确: %d %s", status, raw)
	}
	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/preview", map[string]any{
		"tokens": invoiceTokens,
	})
	if status != http.StatusBadRequest || !strings.Contains(string(raw), "缺少作用域") {
		t.Fatalf("缺少作用域应返回 400: %d %s", status, raw)
	}
	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/preview", map[string]any{
		"scope":  "unknown",
		"tokens": invoiceTokens,
	})
	if status != http.StatusBadRequest || !strings.Contains(string(raw), "未知作用域") {
		t.Fatalf("未知作用域应返回 400: %d %s", status, raw)
	}
}

func TestRuleCRUD(t *testing.T) {
	server := newTestServer(t)

	tagUrgent := []rule.Token{
		rule.NewConditionToken(1), rule.NewOperatorToken(rule.OpEqual), rule.NewValueToken("2"),
	}
	status, raw := doJSON(t, http.MethodPost, server.URL+"/api/rules", rulePayload{
		Name:   "加急订单",
		Scope:  "order",
		Tokens: tagUrgent,
	})
	if status != http.StatusCreated {
		t.Fatalf("创建规则失败: %d %s", status, raw)
	}
	created := decode[ruleResponse](t, raw)
	if created.ID <= 0 || created.Name != "加急订单" || created.Scope != "order" || created.Version != 1 {
		t.Fatalf("创建结果不正确: %+v", created)
	}
	if len(created.Tokens) != 3 || created.CreatedAt == "" || created.UpdatedAt == "" {
		t.Fatalf("创建结果缺少字段: %+v", created)
	}
	if !strings.Contains(created.Description, "标签") || !strings.Contains(created.Description, "加急") {
		t.Fatalf("规则描述不正确: %s", created.Description)
	}

	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/rules", nil)
	if status != http.StatusOK {
		t.Fatalf("读取列表失败: %d %s", status, raw)
	}
	list := decode[[]ruleResponse](t, raw)
	if len(list) != 1 || list[0].ID != created.ID {
		t.Fatalf("规则列表不正确: %+v", list)
	}

	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/rules/1", nil)
	if status != http.StatusOK {
		t.Fatalf("读取单个规则失败: %d %s", status, raw)
	}
	fetched := decode[ruleResponse](t, raw)
	if fetched.ID != created.ID || fetched.Name != created.Name {
		t.Fatalf("读取规则结果不一致: %+v", fetched)
	}

	updatedTokens := []rule.Token{
		rule.NewConditionToken(1), rule.NewOperatorToken(rule.OpEqual), rule.NewValueToken("2"),
		rule.NewOperatorToken(rule.OpAnd),
		rule.NewConditionToken(3), rule.NewOperatorToken(rule.OpEqual), rule.NewValueToken("2"),
	}
	version := created.Version
	status, raw = doJSON(t, http.MethodPut, server.URL+"/api/rules/1", rulePayload{
		Name:    "加急已完成订单",
		Scope:   "order",
		Tokens:  updatedTokens,
		Version: &version,
	})
	if status != http.StatusOK {
		t.Fatalf("更新规则失败: %d %s", status, raw)
	}
	updated := decode[ruleResponse](t, raw)
	if updated.ID != created.ID || updated.Name != "加急已完成订单" || len(updated.Tokens) != 7 || updated.Version != version+1 {
		t.Fatalf("更新结果不正确: %+v", updated)
	}
	status, raw = doJSON(t, http.MethodPut, server.URL+"/api/rules/1", rulePayload{
		Name:    "过期更新",
		Tokens:  updatedTokens,
		Version: &version,
	})
	if status != http.StatusConflict {
		t.Fatalf("过期版本号应返回 409: %d %s", status, raw)
	}
	if updated.CreatedAt != created.CreatedAt {
		t.Fatalf("更新时间不应修改创建时间: %+v", updated)
	}
	if !strings.Contains(updated.Description, "状态") || !strings.Contains(updated.Description, "&&") {
		t.Fatalf("更新后描述不正确: %s", updated.Description)
	}

	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/rules/1/versions", nil)
	if status != http.StatusOK {
		t.Fatalf("读取版本列表失败: %d %s", status, raw)
	}
	versions := decode[[]ruleVersionResponse](t, raw)
	if len(versions) != 2 || versions[0].Version != 2 || versions[0].CurrentVersion != 2 || versions[1].Version != 1 {
		t.Fatalf("版本列表不正确: %+v", versions)
	}
	if versions[1].Name != "加急订单" || len(versions[1].Tokens) != 3 || !strings.Contains(versions[1].Description, "加急") {
		t.Fatalf("初始版本快照不正确: %+v", versions[1])
	}
	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/rules/1/versions/1", nil)
	if status != http.StatusOK {
		t.Fatalf("读取指定版本失败: %d %s", status, raw)
	}
	oldVersion := decode[ruleVersionResponse](t, raw)
	if oldVersion.Version != 1 || oldVersion.CurrentVersion != 2 || oldVersion.Name != "加急订单" || len(oldVersion.Tokens) != 3 {
		t.Fatalf("历史版本详情不正确: %+v", oldVersion)
	}
	status, _ = doJSON(t, http.MethodGet, server.URL+"/api/rules/1/versions/9", nil)
	if status != http.StatusNotFound {
		t.Fatalf("不存在的版本应返回 404: %d", status)
	}
	status, _ = doJSON(t, http.MethodGet, server.URL+"/api/rules/1/versions/abc", nil)
	if status != http.StatusBadRequest {
		t.Fatalf("非法版本号应返回 400: %d", status)
	}
	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/rules", nil)
	if status != http.StatusOK {
		t.Fatalf("读取列表失败: %d %s", status, raw)
	}
	list = decode[[]ruleResponse](t, raw)
	if len(list) != 1 || list[0].Version != 2 || list[0].Name != updated.Name {
		t.Fatalf("更新后列表只应展示最新版本: %+v", list)
	}

	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/rules", rulePayload{
		Name:  "普通订单",
		Scope: "order",
		Tokens: []rule.Token{
			rule.NewConditionToken(1), rule.NewOperatorToken(rule.OpEqual), rule.NewValueToken("1"),
		},
	})
	if status != http.StatusCreated {
		t.Fatalf("创建第二个规则失败: %d %s", status, raw)
	}
	second := decode[ruleResponse](t, raw)
	if second.ID <= created.ID || second.Name != "普通订单" {
		t.Fatalf("创建第二个规则结果不正确: %+v", second)
	}

	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/rules", nil)
	if status != http.StatusOK {
		t.Fatalf("读取列表失败: %d %s", status, raw)
	}
	list = decode[[]ruleResponse](t, raw)
	if len(list) != 2 || list[0].ID != second.ID {
		t.Fatalf("规则列表应按新建顺序倒序: %+v", list)
	}

	status, raw = doJSON(t, http.MethodDelete, server.URL+"/api/rules/1", nil)
	if status != http.StatusNoContent || len(raw) != 0 {
		t.Fatalf("删除规则失败: %d %s", status, raw)
	}
	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/rules/1", nil)
	if status != http.StatusNotFound {
		t.Fatalf("删除后应返回 404: %d %s", status, raw)
	}
	body := decode[errorResponse](t, raw)
	if body.Error != "规则不存在" {
		t.Fatalf("删除后错误信息不正确: %+v", body)
	}
	status, _ = doJSON(t, http.MethodDelete, server.URL+"/api/rules/1", nil)
	if status != http.StatusNotFound {
		t.Fatalf("重复删除应返回 404: %d", status)
	}

	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/rules", nil)
	if status != http.StatusOK {
		t.Fatalf("读取列表失败: %d %s", status, raw)
	}
	list = decode[[]ruleResponse](t, raw)
	if len(list) != 1 || list[0].ID != second.ID {
		t.Fatalf("删除后列表不正确: %+v", list)
	}
}

func TestRuleValidationErrors(t *testing.T) {
	server := newTestServer(t)

	status, raw := doJSON(t, http.MethodPost, server.URL+"/api/rules", rulePayload{
		Name:  "   ",
		Scope: "order",
		Tokens: []rule.Token{
			rule.NewConditionToken(1), rule.NewOperatorToken(rule.OpEqual), rule.NewValueToken("2"),
		},
	})
	if status != http.StatusBadRequest {
		t.Fatalf("空名称应返回 400: %d %s", status, raw)
	}
	if body := decode[errorResponse](t, raw); !strings.Contains(body.Error, "规则名称不能为空") {
		t.Fatalf("空名称错误信息不正确: %+v", body)
	}

	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/rules", rulePayload{
		Name:  "非法操作符",
		Scope: "order",
		Tokens: []rule.Token{
			rule.NewConditionToken(1), rule.NewOperatorToken(rule.OpGreaterThan), rule.NewValueToken("2"),
		},
	})
	if status != http.StatusBadRequest {
		t.Fatalf("非法操作符应返回 400: %d %s", status, raw)
	}
	body := decode[errorResponse](t, raw)
	if body.TokenIndex == nil || *body.TokenIndex != 1 {
		t.Fatalf("非法操作符错误位置不正确: %+v", body)
	}

	validTokens := []rule.Token{
		rule.NewConditionToken(1), rule.NewOperatorToken(rule.OpEqual), rule.NewValueToken("2"),
	}
	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/rules", rulePayload{
		Name:   "空规则",
		Scope:  "order",
		Tokens: []rule.Token{},
	})
	if status != http.StatusBadRequest {
		t.Fatalf("空规则应返回 400: %d %s", status, raw)
	}

	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/rules", `{"name":"多余字段","tokens":[],"extra":1}`)
	if status != http.StatusBadRequest {
		t.Fatalf("未知字段应返回 400: %d %s", status, raw)
	}
	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/rules", `{"name":`)
	if status != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应返回 400: %d %s", status, raw)
	}

	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/rules/abc", nil)
	if status != http.StatusBadRequest {
		t.Fatalf("非法编号应返回 400: %d %s", status, raw)
	}
	status, raw = doJSON(t, http.MethodPut, server.URL+"/api/rules/9999", rulePayload{
		Name:   "不存在的规则",
		Scope:  "order",
		Tokens: validTokens,
	})
	if status != http.StatusNotFound {
		t.Fatalf("更新不存在规则应返回 404: %d %s", status, raw)
	}

	oversized := `{"name":"` + strings.Repeat("a", 1<<20) + `","tokens":[]}`
	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/rules", oversized)
	if status != http.StatusRequestEntityTooLarge {
		t.Fatalf("超大请求体应返回 413: %d %s", status, raw)
	}
}

type matchResponse struct {
	ID              int64             `json:"id"`
	RuleID          int64             `json:"ruleId"`
	Scope           string            `json:"scope"`
	RuleName        string            `json:"ruleName"`
	RuleVersion     int               `json:"ruleVersion"`
	RuleDescription string            `json:"ruleDescription"`
	Data            map[string]any    `json:"data"`
	Matched         bool              `json:"matched"`
	Trace           string            `json:"trace"`
	TraceEntries    []rule.TraceEntry `json:"traceEntries"`
	Error           string            `json:"error"`
	CreatedAt       string            `json:"createdAt"`
}

func TestMatchEndpointAndLogs(t *testing.T) {
	server := newTestServer(t)

	status, raw := doJSON(t, http.MethodGet, server.URL+"/api/meta", nil)
	if status != http.StatusOK {
		t.Fatalf("读取元数据失败: %d %s", status, raw)
	}
	metaBody := decode[struct {
		Scopes []struct {
			Value      string `json:"value"`
			DataFields []struct {
				Key       string `json:"key"`
				Label     string `json:"label"`
				Component string `json:"component"`
			} `json:"dataFields"`
		} `json:"scopes"`
	}](t, raw)
	if len(metaBody.Scopes) != 2 || metaBody.Scopes[0].Value != "order" {
		t.Fatalf("匹配数据字段作用域不正确: %+v", metaBody.Scopes)
	}
	fields := metaBody.Scopes[0].DataFields
	if len(fields) != 5 || fields[0].Key != "tags" || fields[0].Label != "标签" {
		t.Fatalf("匹配数据字段元数据不正确: %+v", fields)
	}

	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/rules", rulePayload{
		Name:  "加急高分订单",
		Scope: "order",
		Tokens: []rule.Token{
			rule.NewConditionToken(1), rule.NewOperatorToken(rule.OpEqual), rule.NewValueToken("2"),
			rule.NewOperatorToken(rule.OpAnd),
			rule.NewConditionToken(11), rule.NewOperatorToken(rule.OpGreaterThanOrEqual), rule.NewValueToken("80"),
		},
	})
	if status != http.StatusCreated {
		t.Fatalf("创建规则失败: %d %s", status, raw)
	}
	created := decode[ruleResponse](t, raw)

	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/matches", map[string]any{
		"ruleId": created.ID,
		"data": map[string]any{
			"tags":   []int{2},
			"scores": []int{85},
		},
	})
	if status != http.StatusCreated {
		t.Fatalf("执行匹配失败: %d %s", status, raw)
	}
	hit := decode[matchResponse](t, raw)
	if hit.ID <= 0 || !hit.Matched || hit.Error != "" || hit.RuleID != created.ID || hit.RuleName != "加急高分订单" || hit.Scope != "order" || hit.RuleVersion != 1 {
		t.Fatalf("命中结果不正确: %+v", hit)
	}
	if !strings.Contains(hit.Trace, "标签") || !strings.Contains(hit.Trace, "评分") || len(hit.TraceEntries) == 0 {
		t.Fatalf("匹配过程未记录: %+v", hit)
	}
	if hit.CreatedAt == "" || hit.RuleDescription == "" {
		t.Fatalf("匹配记录缺少字段: %+v", hit)
	}

	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/matches", map[string]any{
		"ruleId": created.ID,
		"data": map[string]any{
			"tags":   []int{2},
			"scores": []int{50},
		},
	})
	if status != http.StatusCreated {
		t.Fatalf("执行未命中匹配失败: %d %s", status, raw)
	}
	miss := decode[matchResponse](t, raw)
	if miss.Matched {
		t.Fatalf("低分数据不应命中: %+v", miss)
	}

	dateRule := []rule.Token{
		rule.NewConditionToken(12), rule.NewOperatorToken(rule.OpGreaterThan), rule.NewValueToken("2026-01-01"),
	}
	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/rules", rulePayload{
		Name:   "2026 年之后",
		Scope:  "order",
		Tokens: dateRule,
	})
	if status != http.StatusCreated {
		t.Fatalf("创建日期规则失败: %d %s", status, raw)
	}
	dateRecord := decode[ruleResponse](t, raw)
	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/matches", map[string]any{
		"ruleId": dateRecord.ID,
		"data":   map[string]any{"occurredAt": "2026-06-01"},
	})
	if status != http.StatusCreated {
		t.Fatalf("执行日期匹配失败: %d %s", status, raw)
	}
	dateHit := decode[matchResponse](t, raw)
	if !dateHit.Matched {
		t.Fatalf("日期匹配应命中: %+v", dateHit)
	}

	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/matches", nil)
	if status != http.StatusOK {
		t.Fatalf("读取匹配记录失败: %d %s", status, raw)
	}
	list := decode[[]matchResponse](t, raw)
	if len(list) != 3 || list[0].ID != dateHit.ID || list[2].ID != hit.ID {
		t.Fatalf("匹配记录列表顺序不正确: %+v", list)
	}

	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/matches/"+strconv.FormatInt(hit.ID, 10), nil)
	if status != http.StatusOK {
		t.Fatalf("读取匹配详情失败: %d %s", status, raw)
	}
	detail := decode[matchResponse](t, raw)
	if detail.ID != hit.ID || detail.Trace != hit.Trace || len(detail.TraceEntries) != len(hit.TraceEntries) {
		t.Fatalf("匹配详情不一致: %+v", detail)
	}

	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/matches", map[string]any{
		"ruleId": 9999,
		"data":   map[string]any{},
	})
	if status != http.StatusNotFound {
		t.Fatalf("不存在的规则应返回 404: %d %s", status, raw)
	}
	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/matches/9999", nil)
	if status != http.StatusNotFound {
		t.Fatalf("不存在的匹配记录应返回 404: %d %s", status, raw)
	}
	badCases := []struct {
		name string
		data map[string]any
	}{
		{name: "未知字段", data: map[string]any{"unknown": 1}},
		{name: "整数类型错误", data: map[string]any{"scores": "high"}},
		{name: "枚举越界", data: map[string]any{"tags": []int{9}}},
		{name: "日期格式错误", data: map[string]any{"occurredAt": "invalid"}},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			status, raw := doJSON(t, http.MethodPost, server.URL+"/api/matches", map[string]any{
				"ruleId": created.ID,
				"data":   tc.data,
			})
			if status != http.StatusBadRequest {
				t.Fatalf("非法匹配数据应返回 400: %d %s", status, raw)
			}
		})
	}
}

func TestMatchTraceabilityAcrossRuleVersions(t *testing.T) {
	server := newTestServer(t)

	tagUrgent := []rule.Token{
		rule.NewConditionToken(1), rule.NewOperatorToken(rule.OpEqual), rule.NewValueToken("2"),
	}
	status, raw := doJSON(t, http.MethodPost, server.URL+"/api/rules", rulePayload{
		Name:   "加急订单",
		Scope:  "order",
		Tokens: tagUrgent,
	})
	if status != http.StatusCreated {
		t.Fatalf("创建规则失败: %d %s", status, raw)
	}
	created := decode[ruleResponse](t, raw)

	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/matches", map[string]any{
		"ruleId": created.ID,
		"data":   map[string]any{"tags": []int{2}},
	})
	if status != http.StatusCreated {
		t.Fatalf("执行初始版本匹配失败: %d %s", status, raw)
	}
	oldMatch := decode[matchResponse](t, raw)
	if !oldMatch.Matched || oldMatch.RuleVersion != 1 || oldMatch.RuleName != "加急订单" {
		t.Fatalf("初始版本匹配记录不正确: %+v", oldMatch)
	}

	tagNormal := []rule.Token{
		rule.NewConditionToken(1), rule.NewOperatorToken(rule.OpEqual), rule.NewValueToken("1"),
	}
	version := created.Version
	status, raw = doJSON(t, http.MethodPut, server.URL+"/api/rules/1", rulePayload{
		Name:    "常规订单",
		Scope:   "order",
		Tokens:  tagNormal,
		Version: &version,
	})
	if status != http.StatusOK {
		t.Fatalf("更新规则失败: %d %s", status, raw)
	}
	updated := decode[ruleResponse](t, raw)
	if updated.Version != 2 {
		t.Fatalf("更新后应为版本 2: %+v", updated)
	}

	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/rules", nil)
	if status != http.StatusOK {
		t.Fatalf("读取规则列表失败: %d %s", status, raw)
	}
	rules := decode[[]ruleResponse](t, raw)
	if len(rules) != 1 || rules[0].Version != 2 || rules[0].Name != "常规订单" {
		t.Fatalf("规则列表应只展示最新版本: %+v", rules)
	}

	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/matches/"+strconv.FormatInt(oldMatch.ID, 10), nil)
	if status != http.StatusOK {
		t.Fatalf("读取历史匹配记录失败: %d %s", status, raw)
	}
	reloaded := decode[matchResponse](t, raw)
	if reloaded.RuleVersion != 1 || reloaded.RuleName != "加急订单" || !strings.Contains(reloaded.RuleDescription, "加急") {
		t.Fatalf("规则变更后历史匹配记录应保留原版本信息: %+v", reloaded)
	}

	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/rules/1/versions/1", nil)
	if status != http.StatusOK {
		t.Fatalf("读取历史版本失败: %d %s", status, raw)
	}
	oldVersion := decode[ruleVersionResponse](t, raw)
	if oldVersion.Version != 1 || oldVersion.CurrentVersion != 2 || oldVersion.Name != "加急订单" || len(oldVersion.Tokens) != 3 || oldVersion.Tokens[2].Value != "2" {
		t.Fatalf("历史版本内容不正确: %+v", oldVersion)
	}
	if !strings.Contains(oldVersion.Description, "加急") {
		t.Fatalf("历史版本描述不正确: %s", oldVersion.Description)
	}

	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/matches", map[string]any{
		"ruleId": created.ID,
		"data":   map[string]any{"tags": []int{2}},
	})
	if status != http.StatusCreated {
		t.Fatalf("执行最新版本匹配失败: %d %s", status, raw)
	}
	newMatch := decode[matchResponse](t, raw)
	if newMatch.Matched || newMatch.RuleVersion != 2 || newMatch.RuleName != "常规订单" {
		t.Fatalf("最新版本匹配应使用版本 2: %+v", newMatch)
	}

	status, _ = doJSON(t, http.MethodDelete, server.URL+"/api/rules/1", nil)
	if status != http.StatusNoContent {
		t.Fatalf("删除规则失败: %d", status)
	}
	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/rules/1/versions/1", nil)
	if status != http.StatusOK {
		t.Fatalf("删除规则后仍应能追溯历史版本: %d %s", status, raw)
	}
	status, _ = doJSON(t, http.MethodPost, server.URL+"/api/matches", map[string]any{
		"ruleId": created.ID,
		"data":   map[string]any{"tags": []int{1}},
	})
	if status != http.StatusNotFound {
		t.Fatalf("已删除规则不应继续参与匹配: %d", status)
	}
	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/matches/"+strconv.FormatInt(oldMatch.ID, 10), nil)
	if status != http.StatusOK || decode[matchResponse](t, raw).RuleVersion != 1 {
		t.Fatalf("删除规则后历史匹配记录仍应可读: %d %s", status, raw)
	}
}

func TestMultiScopeRules(t *testing.T) {
	server := newTestServer(t)

	invoiceTokens := []rule.Token{
		rule.NewConditionToken(2), rule.NewOperatorToken(rule.OpGreaterThan), rule.NewValueToken("100"),
	}
	status, raw := doJSON(t, http.MethodPost, server.URL+"/api/rules", rulePayload{
		Name:   "大额发票",
		Scope:  "invoice",
		Tokens: invoiceTokens,
	})
	if status != http.StatusCreated {
		t.Fatalf("创建 invoice 规则失败: %d %s", status, raw)
	}
	created := decode[ruleResponse](t, raw)
	if created.Scope != "invoice" || !strings.Contains(created.Description, "金额") {
		t.Fatalf("invoice 规则结果不正确: %+v", created)
	}

	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/rules", rulePayload{
		Name:   "缺少作用域",
		Tokens: invoiceTokens,
	})
	if status != http.StatusBadRequest || !strings.Contains(string(raw), "缺少作用域") {
		t.Fatalf("缺少作用域应返回 400: %d %s", status, raw)
	}
	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/rules", rulePayload{
		Name:   "未知作用域",
		Scope:  "unknown",
		Tokens: invoiceTokens,
	})
	if status != http.StatusBadRequest || !strings.Contains(string(raw), "未知作用域") {
		t.Fatalf("未知作用域应返回 400: %d %s", status, raw)
	}
	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/rules", rulePayload{
		Name:  "跨作用域条件",
		Scope: "invoice",
		Tokens: []rule.Token{
			rule.NewConditionToken(11), rule.NewOperatorToken(rule.OpGreaterThan), rule.NewValueToken("80"),
		},
	})
	if status != http.StatusBadRequest {
		t.Fatalf("invoice 作用域不应接受 order 条件码: %d %s", status, raw)
	}

	version := created.Version
	status, raw = doJSON(t, http.MethodPut, server.URL+"/api/rules/1", rulePayload{
		Name:    "大额发票",
		Scope:   "order",
		Tokens:  invoiceTokens,
		Version: &version,
	})
	if status != http.StatusBadRequest || !strings.Contains(string(raw), "作用域不可修改") {
		t.Fatalf("修改作用域应返回 400: %d %s", status, raw)
	}
	updatedTokens := []rule.Token{
		rule.NewConditionToken(2), rule.NewOperatorToken(rule.OpGreaterThanOrEqual), rule.NewValueToken("200"),
	}
	status, raw = doJSON(t, http.MethodPut, server.URL+"/api/rules/1", rulePayload{
		Name:    "超大额发票",
		Scope:   "invoice",
		Tokens:  updatedTokens,
		Version: &version,
	})
	if status != http.StatusOK {
		t.Fatalf("更新 invoice 规则失败: %d %s", status, raw)
	}
	updated := decode[ruleResponse](t, raw)
	if updated.Scope != "invoice" || !strings.Contains(updated.Description, "金额") {
		t.Fatalf("更新 invoice 规则结果不正确: %+v", updated)
	}

	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/matches", map[string]any{
		"ruleId": created.ID,
		"data":   map[string]any{"amounts": []int{300}},
	})
	if status != http.StatusCreated {
		t.Fatalf("执行 invoice 匹配失败: %d %s", status, raw)
	}
	hit := decode[matchResponse](t, raw)
	if !hit.Matched || hit.Scope != "invoice" {
		t.Fatalf("invoice 匹配结果不正确: %+v", hit)
	}
	status, raw = doJSON(t, http.MethodPost, server.URL+"/api/matches", map[string]any{
		"ruleId": created.ID,
		"data":   map[string]any{"scores": []int{300}},
	})
	if status != http.StatusBadRequest || !strings.Contains(string(raw), "未知数据字段") {
		t.Fatalf("invoice 规则不应接受 order 数据字段: %d %s", status, raw)
	}
}

func TestStaticServing(t *testing.T) {
	staticDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(staticDir, "assets"), 0o755); err != nil {
		t.Fatalf("创建静态目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "index.html"), []byte("<html>ruleloom-shell</html>"), 0o644); err != nil {
		t.Fatalf("写入首页失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "assets", "app.js"), []byte("console.log('ruleloom')"), 0o644); err != nil {
		t.Fatalf("写入静态资源失败: %v", err)
	}

	server := newTestServerWithConfig(t, defaultConfigRaw(t), staticDir)

	status, raw := doJSON(t, http.MethodGet, server.URL+"/", nil)
	if status != http.StatusOK || !strings.Contains(string(raw), "ruleloom-shell") {
		t.Fatalf("首页响应不正确: %d %s", status, raw)
	}
	status, raw = doJSON(t, http.MethodGet, server.URL+"/rules/42", nil)
	if status != http.StatusOK || !strings.Contains(string(raw), "ruleloom-shell") {
		t.Fatalf("前端路由回退不正确: %d %s", status, raw)
	}
	status, raw = doJSON(t, http.MethodGet, server.URL+"/assets/app.js", nil)
	if status != http.StatusOK || !strings.Contains(string(raw), "ruleloom") {
		t.Fatalf("静态资源响应不正确: %d %s", status, raw)
	}
}
