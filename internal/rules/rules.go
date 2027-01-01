package rules

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/oxyuan/ruleforge"
	"github.com/oxyuan/ruleforge/condition"
	"github.com/oxyuan/ruleforge/rule"
)

type Config struct {
	Scope      string            `json:"scope"`
	Conditions []ConditionConfig `json:"conditions"`
}

type ConditionConfig struct {
	Code       int                `json:"code"`
	Label      string             `json:"label"`
	Component  string             `json:"component"`
	Operators  []string           `json:"operators"`
	Options    []condition.Option `json:"options,omitempty"`
	Unit       string             `json:"unit,omitempty"`
	ContextKey string             `json:"contextKey,omitempty"`
}

type Field struct {
	Key       string             `json:"key"`
	Label     string             `json:"label"`
	Component string             `json:"component"`
	Unit      string             `json:"unit,omitempty"`
	Options   []condition.Option `json:"options,omitempty"`
}

type Scope struct {
	Name    condition.Scope
	Runtime *ruleforge.Runtime
	Fields  []Field
}

type Loaded struct {
	scopes []Scope
}

func LoadFile(path string) (*Loaded, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取规则配置失败: %w", err)
	}
	configs, err := Parse(raw)
	if err != nil {
		return nil, err
	}
	return Build(configs)
}

func Parse(raw []byte) ([]Config, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var configs []Config
	if err := decoder.Decode(&configs); err != nil {
		return nil, fmt.Errorf("解析规则配置失败: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("解析规则配置失败: 只能包含一个 JSON 数组")
	}
	return configs, nil
}

func Build(configs []Config) (*Loaded, error) {
	if len(configs) == 0 {
		return nil, fmt.Errorf("规则配置不能为空，至少包含一个作用域配置")
	}
	scopes := make([]Scope, 0, len(configs))
	seen := make(map[string]struct{}, len(configs))
	for index, cfg := range configs {
		scope, err := buildScope(cfg)
		if err != nil {
			return nil, fmt.Errorf("第 %d 个作用域配置无效: %w", index+1, err)
		}
		name := string(scope.Name)
		if _, ok := seen[name]; ok {
			return nil, fmt.Errorf("第 %d 个作用域配置无效: 作用域重复: %s", index+1, name)
		}
		seen[name] = struct{}{}
		scopes = append(scopes, scope)
	}
	return &Loaded{scopes: scopes}, nil
}

func (l *Loaded) Scopes() []Scope {
	if l == nil {
		return []Scope{}
	}
	return append([]Scope(nil), l.scopes...)
}

func (l *Loaded) FindScope(name string) (Scope, bool) {
	if l == nil {
		return Scope{}, false
	}
	for _, scope := range l.scopes {
		if string(scope.Name) == name {
			return scope, true
		}
	}
	return Scope{}, false
}

func buildScope(cfg Config) (Scope, error) {
	scope := strings.TrimSpace(cfg.Scope)
	if scope == "" {
		return Scope{}, fmt.Errorf("规则配置缺少作用域 scope")
	}
	if len(cfg.Conditions) == 0 {
		return Scope{}, fmt.Errorf("规则配置缺少条件列表 conditions")
	}
	conditions := make([]condition.Condition, 0, len(cfg.Conditions))
	fields := make([]Field, 0, len(cfg.Conditions))
	fieldIndex := make(map[string]int, len(cfg.Conditions))
	for index, item := range cfg.Conditions {
		cond, err := buildCondition(scope, item)
		if err != nil {
			return Scope{}, fmt.Errorf("第 %d 个条件配置无效: %w", index+1, err)
		}
		conditions = append(conditions, cond)
		field := fieldOf(item)
		if existing, ok := fieldIndex[field.Key]; ok {
			if fields[existing].Component != field.Component {
				return Scope{}, fmt.Errorf("第 %d 个条件配置无效: 数据字段 %s 组件冲突", index+1, field.Key)
			}
			continue
		}
		fieldIndex[field.Key] = len(fields)
		fields = append(fields, field)
	}
	runtime, err := ruleforge.New(conditions...)
	if err != nil {
		return Scope{}, fmt.Errorf("初始化规则引擎失败: %w", err)
	}
	return Scope{Name: condition.Scope(scope), Runtime: runtime, Fields: fields}, nil
}

func resolveContextKey(cfg ConditionConfig) string {
	if key := strings.TrimSpace(cfg.ContextKey); key != "" {
		return key
	}
	return "condition_" + strconv.Itoa(cfg.Code)
}

func fieldOf(cfg ConditionConfig) Field {
	field := Field{
		Key:       resolveContextKey(cfg),
		Label:     strings.TrimSpace(cfg.Label),
		Component: strings.TrimSpace(cfg.Component),
		Unit:      strings.TrimSpace(cfg.Unit),
	}
	if strings.TrimSpace(cfg.Component) == string(rule.ComponentSelect) {
		field.Options = append([]condition.Option(nil), cfg.Options...)
	}
	return field
}

func buildCondition(scope string, cfg ConditionConfig) (condition.Condition, error) {
	label := strings.TrimSpace(cfg.Label)
	if label == "" {
		return nil, fmt.Errorf("条件名称不能为空 (code=%d)", cfg.Code)
	}
	component := rule.Component(strings.TrimSpace(cfg.Component))
	switch component {
	case rule.ComponentSelect, rule.ComponentInput, rule.ComponentDatePicker:
	default:
		return nil, fmt.Errorf("条件组件非法 (code=%d): %s", cfg.Code, component)
	}
	operators, err := parseOperators(cfg.Operators)
	if err != nil {
		return nil, fmt.Errorf("条件 %s: %w", label, err)
	}
	unit := strings.TrimSpace(cfg.Unit)
	switch component {
	case rule.ComponentSelect:
		if len(cfg.Options) == 0 {
			return nil, fmt.Errorf("条件 %s: select 条件必须配置 options", label)
		}
		if unit != "" {
			return nil, fmt.Errorf("条件 %s: select 条件不支持 unit", label)
		}
		for _, option := range cfg.Options {
			if strings.TrimSpace(option.Value) == "" || strings.TrimSpace(option.Label) == "" {
				return nil, fmt.Errorf("条件 %s: options 的 value 与 label 不能为空", label)
			}
		}
	case rule.ComponentInput, rule.ComponentDatePicker:
		if len(cfg.Options) > 0 {
			return nil, fmt.Errorf("条件 %s: %s 条件不支持 options", label, component)
		}
	}
	definition := condition.Definition{
		Code:      cfg.Code,
		Label:     label,
		Component: component,
		Operators: operators,
		Scopes:    condition.NewScopeSet(condition.Scope(scope)),
	}
	contextKey := resolveContextKey(cfg)
	switch component {
	case rule.ComponentSelect:
		return condition.NewEnumCondition(definition, cfg.Options, contextKey), nil
	case rule.ComponentInput:
		return condition.NewCodeCondition(definition, unit, contextKey), nil
	default:
		return condition.NewDateCondition(definition, unit, contextKey), nil
	}
}

var operatorBySymbol = map[string]rule.Operator{
	"=":      rule.OpEqual,
	"≠":      rule.OpNotEqual,
	"in":     rule.OpIn,
	"not in": rule.OpNotIn,
	">":      rule.OpGreaterThan,
	"≥":      rule.OpGreaterThanOrEqual,
	"<":      rule.OpLessThan,
	"≤":      rule.OpLessThanOrEqual,
}

func parseOperators(symbols []string) ([]rule.Operator, error) {
	if len(symbols) == 0 {
		return nil, fmt.Errorf("操作符列表不能为空")
	}
	operators := make([]rule.Operator, 0, len(symbols))
	for _, symbol := range symbols {
		operator, ok := operatorBySymbol[strings.TrimSpace(symbol)]
		if !ok {
			return nil, fmt.Errorf("不支持的操作符: %q", symbol)
		}
		operators = append(operators, operator)
	}
	return operators, nil
}
