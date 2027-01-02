package httpapi_test

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/oxyuan/ruleforge/rule"
)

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
