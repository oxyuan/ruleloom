package rules_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oxyuan/ruleforge/condition"
	"github.com/oxyuan/ruleforge/rule"
	"github.com/oxyuan/ruleloom/internal/rules"
)

func TestLoadDefaultConfig(t *testing.T) {
	loaded, err := rules.LoadFile(filepath.Join("..", "..", "config", "ruleset.json"))
	if err != nil {
		t.Fatalf("加载默认配置失败: %v", err)
	}
	scopes := loaded.Scopes()
	if len(scopes) != 2 || string(scopes[0].Name) != "order" || string(scopes[1].Name) != "invoice" {
		t.Fatalf("默认作用域不正确: %+v", scopes)
	}
	order, ok := loaded.FindScope("order")
	if !ok {
		t.Fatalf("缺少 order 作用域")
	}
	page, err := order.Runtime.PageForScope(order.Name)
	if err != nil {
		t.Fatalf("读取配置页失败: %v", err)
	}
	if len(page.Configs) != 5 {
		t.Fatalf("条件配置数量不正确: %d", len(page.Configs))
	}
	wantLabels := []string{"标签", "优先级", "状态", "评分", "发生时间"}
	for index, want := range wantLabels {
		if page.Configs[index].Label != want {
			t.Fatalf("条件顺序或名称不正确: %+v", page.Configs)
		}
	}
	tag := page.Configs[0]
	if tag.Chain[0].Enums[0].Label != "等于" || len(tag.Chain[1].Enums) != 4 {
		t.Fatalf("标签条件元数据不正确: %+v", tag)
	}
	score := page.Configs[3]
	if score.Chain[1].Component != rule.ComponentInput || score.Chain[1].Description != "分" {
		t.Fatalf("评分条件元数据不正确: %+v", score)
	}
	date := page.Configs[4]
	if date.Chain[1].Component != rule.ComponentDatePicker || date.Chain[1].Description != "年月日" {
		t.Fatalf("发生时间条件元数据不正确: %+v", date)
	}

	valid := rule.NewDocument(string(order.Name), []rule.Token{
		rule.NewConditionToken(1), rule.NewOperatorToken(rule.OpIn), rule.NewValueToken("2,8"),
		rule.NewOperatorToken(rule.OpAnd),
		rule.NewConditionToken(11), rule.NewOperatorToken(rule.OpGreaterThanOrEqual), rule.NewValueToken("80"),
	})
	if err := order.Runtime.ValidateDocument(valid); err != nil {
		t.Fatalf("默认配置应校验通过: %v", err)
	}

	invoice, ok := loaded.FindScope("invoice")
	if !ok {
		t.Fatalf("缺少 invoice 作用域")
	}
	invoicePage, err := invoice.Runtime.PageForScope(invoice.Name)
	if err != nil {
		t.Fatalf("读取 invoice 配置页失败: %v", err)
	}
	if len(invoicePage.Configs) != 3 || invoicePage.Configs[0].Label != "单据类型" || invoicePage.Configs[1].Label != "金额" {
		t.Fatalf("invoice 条件配置不正确: %+v", invoicePage.Configs)
	}
	if len(invoice.Fields) != 3 || invoice.Fields[1].Key != "amounts" || invoice.Fields[1].Unit != "元" {
		t.Fatalf("invoice 匹配字段不正确: %+v", invoice.Fields)
	}
	invoiceTokens := []rule.Token{
		rule.NewConditionToken(2), rule.NewOperatorToken(rule.OpGreaterThan), rule.NewValueToken("100"),
	}
	if err := invoice.Runtime.ValidateDocument(rule.NewDocument("invoice", invoiceTokens)); err != nil {
		t.Fatalf("invoice 规则应校验通过: %v", err)
	}
	if err := order.Runtime.ValidateDocument(rule.NewDocument("order", invoiceTokens)); err == nil {
		t.Fatalf("跨作用域复用条件码应校验失败")
	}
}

func TestBuildCustomConfig(t *testing.T) {
	loaded, err := rules.Build([]rules.Config{{
		Scope: "invoice",
		Conditions: []rules.ConditionConfig{
			{
				Code:      5,
				Label:     "单据类型",
				Component: "select",
				Operators: []string{"=", "in"},
				Options: []condition.Option{
					{Value: "1", Label: "普通"},
					{Value: "2", Label: "专用"},
				},
				ContextKey: "types",
			},
			{
				Code:       6,
				Label:      "金额",
				Component:  "input",
				Operators:  []string{"=", ">"},
				Unit:       "元",
				ContextKey: "amount",
			},
		},
	}})
	if err != nil {
		t.Fatalf("构建自定义配置失败: %v", err)
	}
	scope, ok := loaded.FindScope("invoice")
	if !ok || string(scope.Name) != "invoice" {
		t.Fatalf("自定义作用域不正确: %+v", loaded.Scopes())
	}
	page, err := scope.Runtime.PageForScope(scope.Name)
	if err != nil {
		t.Fatalf("读取配置页失败: %v", err)
	}
	if len(page.Configs) != 2 {
		t.Fatalf("条件数量不正确: %d", len(page.Configs))
	}
	if page.Configs[0].Label != "单据类型" || len(page.Configs[0].Chain[0].Enums) != 2 {
		t.Fatalf("单据类型配置不正确: %+v", page.Configs[0])
	}
	if page.Configs[1].Label != "金额" || page.Configs[1].Chain[1].Description != "元" {
		t.Fatalf("金额配置不正确: %+v", page.Configs[1])
	}

	tokens := []rule.Token{
		rule.NewConditionToken(6), rule.NewOperatorToken(rule.OpGreaterThan), rule.NewValueToken("100"),
	}
	if err := scope.Runtime.ValidateDocument(rule.NewDocument("invoice", tokens)); err != nil {
		t.Fatalf("自定义作用域应校验通过: %v", err)
	}
	if err := scope.Runtime.ValidateDocument(rule.NewDocument("order", tokens)); err == nil || !strings.Contains(err.Error(), "作用域") {
		t.Fatalf("非配置作用域应校验失败: %v", err)
	}
	otherPage, err := scope.Runtime.PageForScope("order")
	if err != nil {
		t.Fatalf("读取非配置作用域失败: %v", err)
	}
	if len(otherPage.Configs) != 0 {
		t.Fatalf("非配置作用域不应返回条件: %+v", otherPage.Configs)
	}
}

func TestInvalidConfigs(t *testing.T) {
	validSelect := rules.ConditionConfig{
		Code:      1,
		Label:     "标签",
		Component: "select",
		Operators: []string{"="},
		Options:   []condition.Option{{Value: "1", Label: "常规"}},
	}
	cases := []struct {
		name        string
		config      rules.Config
		wantMessage string
	}{
		{
			name:        "缺少作用域",
			config:      rules.Config{Conditions: []rules.ConditionConfig{validSelect}},
			wantMessage: "缺少作用域",
		},
		{
			name:        "缺少条件列表",
			config:      rules.Config{Scope: "order"},
			wantMessage: "缺少条件列表",
		},
		{
			name: "条件名称为空",
			config: rules.Config{Scope: "order", Conditions: []rules.ConditionConfig{{
				Code: 1, Component: "select", Operators: []string{"="}, Options: validSelect.Options,
			}}},
			wantMessage: "条件名称不能为空",
		},
		{
			name: "未知组件",
			config: rules.Config{Scope: "order", Conditions: []rules.ConditionConfig{{
				Code: 1, Label: "标签", Component: "radio", Operators: []string{"="},
			}}},
			wantMessage: "条件组件非法",
		},
		{
			name: "操作符为空",
			config: rules.Config{Scope: "order", Conditions: []rules.ConditionConfig{{
				Code: 1, Label: "标签", Component: "select", Options: validSelect.Options,
			}}},
			wantMessage: "操作符列表不能为空",
		},
		{
			name: "未知操作符",
			config: rules.Config{Scope: "order", Conditions: []rules.ConditionConfig{{
				Code: 1, Label: "标签", Component: "select", Operators: []string{"~="}, Options: validSelect.Options,
			}}},
			wantMessage: "不支持的操作符",
		},
		{
			name: "下拉缺少选项",
			config: rules.Config{Scope: "order", Conditions: []rules.ConditionConfig{{
				Code: 1, Label: "标签", Component: "select", Operators: []string{"="},
			}}},
			wantMessage: "必须配置 options",
		},
		{
			name: "下拉配置单位",
			config: rules.Config{Scope: "order", Conditions: []rules.ConditionConfig{{
				Code: 1, Label: "标签", Component: "select", Operators: []string{"="}, Options: validSelect.Options, Unit: "个",
			}}},
			wantMessage: "不支持 unit",
		},
		{
			name: "输入条件配置选项",
			config: rules.Config{Scope: "order", Conditions: []rules.ConditionConfig{{
				Code: 1, Label: "金额", Component: "input", Operators: []string{">"}, Options: validSelect.Options,
			}}},
			wantMessage: "不支持 options",
		},
		{
			name: "选项标签为空",
			config: rules.Config{Scope: "order", Conditions: []rules.ConditionConfig{{
				Code: 1, Label: "标签", Component: "select", Operators: []string{"="},
				Options: []condition.Option{{Value: "1"}},
			}}},
			wantMessage: "value 与 label 不能为空",
		},
		{
			name:        "条件码重复",
			config:      rules.Config{Scope: "order", Conditions: []rules.ConditionConfig{validSelect, validSelect}},
			wantMessage: "条件码重复",
		},
		{
			name: "条件码超界",
			config: rules.Config{Scope: "order", Conditions: []rules.ConditionConfig{
				{Code: 200, Label: "标签", Component: "select", Operators: []string{"="}, Options: validSelect.Options},
			}},
			wantMessage: "条件码超出范围",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			loaded, err := rules.Build([]rules.Config{tc.config})
			if err == nil || loaded != nil {
				t.Fatalf("非法配置应返回错误: %+v", loaded)
			}
			if !strings.Contains(err.Error(), tc.wantMessage) {
				t.Fatalf("错误信息应包含 %q: %v", tc.wantMessage, err)
			}
		})
	}

	t.Run("配置为空", func(t *testing.T) {
		loaded, err := rules.Build(nil)
		if err == nil || loaded != nil || !strings.Contains(err.Error(), "至少包含一个作用域") {
			t.Fatalf("空配置应返回错误: %+v %v", loaded, err)
		}
	})

	t.Run("作用域重复", func(t *testing.T) {
		loaded, err := rules.Build([]rules.Config{
			{Scope: "order", Conditions: []rules.ConditionConfig{validSelect}},
			{Scope: "order", Conditions: []rules.ConditionConfig{validSelect}},
		})
		if err == nil || loaded != nil || !strings.Contains(err.Error(), "作用域重复") {
			t.Fatalf("重复作用域应返回错误: %+v %v", loaded, err)
		}
	})
}

func TestLoadFileErrors(t *testing.T) {
	t.Run("文件不存在", func(t *testing.T) {
		_, err := rules.LoadFile(filepath.Join(t.TempDir(), "missing.json"))
		if err == nil || !strings.Contains(err.Error(), "读取规则配置失败") {
			t.Fatalf("文件不存在错误信息不正确: %v", err)
		}
	})

	t.Run("未知字段", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "ruleset.json")
		if err := os.WriteFile(path, []byte(`[{"scope":"order","conditions":[],"extra":1}]`), 0o644); err != nil {
			t.Fatalf("写入配置失败: %v", err)
		}
		_, err := rules.LoadFile(path)
		if err == nil || !strings.Contains(err.Error(), "解析规则配置失败") {
			t.Fatalf("未知字段错误信息不正确: %v", err)
		}
	})

	t.Run("单个对象配置", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "ruleset.json")
		if err := os.WriteFile(path, []byte(`{"scope":"order","conditions":[]}`), 0o644); err != nil {
			t.Fatalf("写入配置失败: %v", err)
		}
		_, err := rules.LoadFile(path)
		if err == nil || !strings.Contains(err.Error(), "解析规则配置失败") {
			t.Fatalf("单对象配置错误信息不正确: %v", err)
		}
	})

	t.Run("多个JSON值", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "ruleset.json")
		if err := os.WriteFile(path, []byte(`[{"scope":"order"}][{"scope":"other"}]`), 0o644); err != nil {
			t.Fatalf("写入配置失败: %v", err)
		}
		_, err := rules.LoadFile(path)
		if err == nil || !strings.Contains(err.Error(), "只能包含一个 JSON 数组") {
			t.Fatalf("多值错误信息不正确: %v", err)
		}
	})
}
