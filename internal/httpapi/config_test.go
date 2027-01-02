package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oxyuan/ruleforge/condition"
	"github.com/oxyuan/ruleforge/config"
	"github.com/oxyuan/ruleforge/meta"
	"github.com/oxyuan/ruleforge/rule"
	"github.com/oxyuan/ruleloom/internal/httpapi"
	"github.com/oxyuan/ruleloom/internal/store"
)

func TestMetaEndpoint(t *testing.T) {
	server := newTestServer(t)

	status, raw := doJSON(t, http.MethodGet, server.URL+"/api/meta", nil)
	if status != http.StatusOK {
		t.Fatalf("读取元数据失败: %d %s", status, raw)
	}
	response := decode[struct {
		Scopes     []scopeMetaResponse `json:"scopes"`
		Components []meta.Component    `json:"components"`
		CodeLimit  int                 `json:"codeLimit"`
	}](t, raw)
	if len(response.Scopes) != 2 || response.Scopes[0].Value != "order" || response.Scopes[1].Value != "invoice" {
		t.Fatalf("作用域元数据不正确: %+v", response.Scopes)
	}
	if len(response.Components) != 3 || response.CodeLimit != 128 {
		t.Fatalf("控件配置不正确: %d %+v", response.CodeLimit, response.Components)
	}
	if response.Components[0].Value != "select" || response.Components[0].Label != "下拉选择器" ||
		len(response.Components[0].Operators) != 8 || response.Components[0].Operators[1].Symbol != "≠" ||
		response.Components[0].Operators[1].Label != "不等于" || !response.Components[0].RequiresOptions ||
		response.Components[0].SupportsUnit || len(response.Components[0].DefaultOperators) != 4 ||
		!response.Components[0].SupportsSources || len(response.Components[0].Aggregates) != 0 {
		t.Fatalf("下拉选择器操作符配置不正确: %+v", response.Components[0])
	}
	if response.Components[1].Value != "input" || len(response.Components[1].Aggregates) != 4 ||
		response.Components[1].Aggregates[0].Value != "min" || response.Components[1].Aggregates[0].Label != "最小值" {
		t.Fatalf("输入框聚合配置不正确: %+v", response.Components[1])
	}
	if response.Components[2].Value != "datepicker" || len(response.Components[2].Operators) != 4 ||
		response.Components[2].Operators[0].Symbol != ">" || !response.Components[2].SupportsUnit ||
		len(response.Components[2].Aggregates) != 2 {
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
		wantField   string
		wantScope   int
		wantCond    int
	}{
		{name: "非法JSON", config: `[{"scope":`, wantMessage: "解析规则配置失败", wantField: "", wantScope: 0, wantCond: 0},
		{name: "未知字段", config: `[{"scope":"order","conditions":[],"extra":1}]`, wantMessage: "解析规则配置失败", wantField: "", wantScope: 0, wantCond: 0},
		{
			name: "条件为空", config: `[{"scope":"order","conditions":[]}]`,
			wantMessage: "缺少条件列表", wantField: "conditions", wantScope: 0, wantCond: -1,
		},
		{
			name: "作用域重复",
			config: `[
				{"scope":"order","conditions":[{"code":1,"label":"标签","component":"select","operators":["="],"options":[{"value":"1","label":"常规"}]}]},
				{"scope":"order","conditions":[{"code":1,"label":"标签","component":"select","operators":["="],"options":[{"value":"1","label":"常规"}]}]}
			]`,
			wantMessage: "作用域重复", wantField: "scope", wantScope: 0, wantCond: -1,
		},
		{
			name: "重复条件码",
			config: `[{"scope":"order","conditions":[
				{"code":1,"label":"标签","component":"select","operators":["="],"options":[{"value":"1","label":"常规"}]},
				{"code":1,"label":"优先级","component":"select","operators":["="],"options":[{"value":"1","label":"常规"}]}
			]}]`,
			wantMessage: "条件码重复", wantField: "code", wantScope: 0, wantCond: 0,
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
			if tc.wantField == "" {
				return
			}
			body := decode[struct {
				Error  string         `json:"error"`
				Issues []config.Issue `json:"issues"`
			}](t, raw)
			if len(body.Issues) == 0 {
				t.Fatalf("配置校验失败应返回字段问题: %s", raw)
			}
			issue := body.Issues[0]
			if issue.Field != tc.wantField || issue.ScopeIndex != tc.wantScope || issue.ConditionIndex != tc.wantCond {
				t.Fatalf("字段问题定位不正确: %+v", issue)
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

func TestAggregateConfigEndpoint(t *testing.T) {
	server := newTestServer(t)
	updated := `[{"scope":"order","conditions":[
		{"code":11,"label":"评分","component":"input","operators":[">","≥"],"unit":"分","contextKey":"scores","aggregate":"min","sources":["score-service"]}
	]}]`
	status, raw := doJSON(t, http.MethodPut, server.URL+"/api/config", updated)
	if status != http.StatusOK {
		t.Fatalf("保存聚合配置失败: %d %s", status, raw)
	}
	status, raw = doJSON(t, http.MethodGet, server.URL+"/api/meta", nil)
	if status != http.StatusOK {
		t.Fatalf("读取聚合元数据失败: %d %s", status, raw)
	}
	metadata := decode[struct {
		Scopes []scopeMetaResponse `json:"scopes"`
	}](t, raw)
	if len(metadata.Scopes) != 1 || len(metadata.Scopes[0].ConfigList) != 1 {
		t.Fatalf("聚合元数据作用域不正确: %+v", metadata)
	}
	configMeta := metadata.Scopes[0].ConfigList[0]
	if configMeta.Aggregate != "min" || configMeta.AggregateLabel != "最小值" {
		t.Fatalf("元数据应包含聚合信息: %+v", configMeta)
	}
	status, raw = doJSON(t, http.MethodPut, server.URL+"/api/config", `[{"scope":"order","conditions":[
		{"code":11,"label":"评分","component":"input","operators":[">"],"unit":"分","aggregate":"max","sources":[]},
		{"code":12,"label":"时间","component":"datepicker","operators":[">"],"unit":"年月日","aggregate":"sum"}
	]}]`)
	if status != http.StatusBadRequest {
		t.Fatalf("不支持的聚合方式应返回 400: %d %s", status, raw)
	}
	body := decode[struct {
		Issues []config.Issue `json:"issues"`
	}](t, raw)
	if len(body.Issues) == 0 || body.Issues[0].Field != "aggregate" || body.Issues[0].ConditionIndex != 1 {
		t.Fatalf("聚合校验问题定位不正确: %+v", body.Issues)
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
				if body.Location == nil || len(body.Location.Path) == 0 {
					t.Fatalf("错误应返回表达式位置: %+v", body)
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
