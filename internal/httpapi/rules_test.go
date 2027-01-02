package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/oxyuan/ruleforge/rule"
)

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
	if len(created.Expression) != 1 || created.Expression[0].Kind != rule.ExpressionComparison ||
		created.Expression[0].Condition != "1" || created.Expression[0].Operator != "11" || created.Expression[0].Value != "2" {
		t.Fatalf("规则表达式结构不正确: %+v", created.Expression)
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
