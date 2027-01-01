package store_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/oxyuan/ruleforge/rule"
	"github.com/oxyuan/ruleloom/internal/store"
)

func TestOpenMigratesLegacyRulesTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("打开旧数据库失败: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE rules (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		document TEXT NOT NULL,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`); err != nil {
		t.Fatalf("创建旧表失败: %v", err)
	}
	doc := rule.NewDocument("order", []rule.Token{
		rule.NewConditionToken(1), rule.NewOperatorToken(rule.OpEqual), rule.NewValueToken("2"),
	})
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("序列化旧规则失败: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO rules (name, document, created_at, updated_at) VALUES ('旧规则', ?, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`, string(raw)); err != nil {
		t.Fatalf("写入旧规则失败: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("关闭旧数据库失败: %v", err)
	}

	st, err := store.Open(path)
	if err != nil {
		t.Fatalf("打开并迁移旧数据库失败: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	migrated, err := st.Get(context.Background(), 1)
	if err != nil {
		t.Fatalf("读取迁移后的规则失败: %v", err)
	}
	if migrated.Name != "旧规则" || migrated.Revision != 1 {
		t.Fatalf("迁移结果不正确: %+v", migrated)
	}
}

func TestOpenMigratesLegacyMatchLogsTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy-match.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("打开旧数据库失败: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE match_logs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		rule_id INTEGER NOT NULL,
		rule_name TEXT NOT NULL,
		rule_revision INTEGER NOT NULL,
		rule_description TEXT NOT NULL,
		data TEXT NOT NULL,
		matched INTEGER NOT NULL,
		trace TEXT NOT NULL,
		trace_entries TEXT NOT NULL,
		error TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL
	)`); err != nil {
		t.Fatalf("创建旧匹配日志表失败: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO match_logs (
		rule_id, rule_name, rule_revision, rule_description, data, matched, trace, trace_entries, error, created_at
	) VALUES (1, '旧规则', 1, '描述', '{}', 1, 'trace', '[]', '', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatalf("写入旧匹配日志失败: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("关闭旧数据库失败: %v", err)
	}

	st, err := store.Open(path)
	if err != nil {
		t.Fatalf("打开并迁移旧数据库失败: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	list, err := st.ListMatches(context.Background())
	if err != nil {
		t.Fatalf("读取迁移后的匹配日志失败: %v", err)
	}
	if len(list) != 1 || list[0].RuleName != "旧规则" || list[0].Scope != "" {
		t.Fatalf("迁移结果不正确: %+v", list)
	}
	created, err := st.CreateMatch(context.Background(), store.MatchLog{
		RuleID: 1, Scope: "order", RuleName: "新规则", RuleRevision: 1, RuleDescription: "描述",
	})
	if err != nil {
		t.Fatalf("迁移后写入匹配日志失败: %v", err)
	}
	if created.Scope != "order" {
		t.Fatalf("迁移后作用域未保存: %+v", created)
	}
}

func TestConfigPersistsAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.db")
	ctx := context.Background()
	st, err := store.Open(path)
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	if _, err := st.GetConfig(ctx); !errors.Is(err, store.ErrConfigMissing) {
		t.Fatalf("空数据库应返回 ErrConfigMissing: %v", err)
	}
	first := `[{"scope":"order","conditions":[{"code":1,"label":"标签","component":"select","operators":["="],"options":[{"value":"1","label":"常规"}]}]}]`
	if err := st.SaveConfig(ctx, first); err != nil {
		t.Fatalf("保存规则配置失败: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("关闭数据库失败: %v", err)
	}
	reopened, err := store.Open(path)
	if err != nil {
		t.Fatalf("重新打开数据库失败: %v", err)
	}
	t.Cleanup(func() { reopened.Close() })
	got, err := reopened.GetConfig(ctx)
	if err != nil {
		t.Fatalf("读取规则配置失败: %v", err)
	}
	if got != first {
		t.Fatalf("规则配置内容不正确: %s", got)
	}
	second := `[{"scope":"invoice","conditions":[{"code":2,"label":"金额","component":"input","operators":[">"]}]}]`
	if err := reopened.SaveConfig(ctx, second); err != nil {
		t.Fatalf("更新规则配置失败: %v", err)
	}
	got, err = reopened.GetConfig(ctx)
	if err != nil || got != second {
		t.Fatalf("更新后的规则配置不正确: %q %v", got, err)
	}
}

func TestMatchLogsPersistAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "matches.db")
	ctx := context.Background()
	st, err := store.Open(path)
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	passed := true
	created, err := st.CreateMatch(ctx, store.MatchLog{
		RuleID:          1,
		Scope:           "order",
		RuleName:        "加急订单",
		RuleRevision:    2,
		RuleDescription: "标签 = 加急",
		Data:            json.RawMessage(`{"tags":[2]}`),
		Matched:         true,
		Trace:           "✓ 标签 等于 [2]: 实际=[2], 期望=[2]",
		TraceEntries: []rule.TraceEntry{
			{Kind: rule.TraceKindCondition, Message: "标签 等于 [2]", Passed: &passed},
		},
	})
	if err != nil {
		t.Fatalf("保存匹配日志失败: %v", err)
	}
	if created.ID <= 0 || created.CreatedAt == "" {
		t.Fatalf("匹配日志缺少生成字段: %+v", created)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("关闭数据库失败: %v", err)
	}

	reopened, err := store.Open(path)
	if err != nil {
		t.Fatalf("重新打开数据库失败: %v", err)
	}
	t.Cleanup(func() { reopened.Close() })
	fetched, err := reopened.GetMatch(ctx, created.ID)
	if err != nil {
		t.Fatalf("读取匹配日志失败: %v", err)
	}
	if fetched.RuleID != 1 || fetched.Scope != "order" || fetched.RuleName != "加急订单" || !fetched.Matched || len(fetched.TraceEntries) != 1 {
		t.Fatalf("匹配日志内容不正确: %+v", fetched)
	}
	if string(fetched.Data) != `{"tags":[2]}` {
		t.Fatalf("匹配数据不正确: %s", fetched.Data)
	}
	failed, err := reopened.CreateMatch(ctx, store.MatchLog{
		RuleID: 2, Scope: "invoice", RuleName: "失败规则", RuleRevision: 1, RuleDescription: "描述",
		Err: "规则 token 非法", Trace: "规则校验失败",
	})
	if err != nil {
		t.Fatalf("保存失败日志失败: %v", err)
	}
	list, err := reopened.ListMatches(ctx)
	if err != nil {
		t.Fatalf("读取匹配日志列表失败: %v", err)
	}
	if len(list) != 2 || list[0].ID != failed.ID || list[1].ID != created.ID {
		t.Fatalf("匹配日志列表顺序不正确: %+v", list)
	}
	if _, err := reopened.GetMatch(ctx, 9999); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("不存在的匹配日志应返回 ErrNotFound: %v", err)
	}
}

func TestRulesPersistAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "rules.db")
	ctx := context.Background()

	st, err := store.Open(path)
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	tokens := []rule.Token{
		rule.NewConditionToken(1), rule.NewOperatorToken(rule.OpEqual), rule.NewValueToken("2"),
		rule.NewOperatorToken(rule.OpAnd),
		rule.NewConditionToken(3), rule.NewOperatorToken(rule.OpNotIn), rule.NewValueToken("1,2"),
	}
	doc := rule.NewDocument("order", tokens)
	created, err := st.Create(ctx, "持久化规则", doc)
	if err != nil {
		t.Fatalf("保存规则失败: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("关闭数据库失败: %v", err)
	}

	reopened, err := store.Open(path)
	if err != nil {
		t.Fatalf("重新打开数据库失败: %v", err)
	}
	t.Cleanup(func() { reopened.Close() })

	fetched, err := reopened.Get(ctx, created.ID)
	if err != nil {
		t.Fatalf("读取规则失败: %v", err)
	}
	if fetched.Name != "持久化规则" || fetched.Document.Version != rule.SchemaVersion || fetched.Document.Scope != "order" {
		t.Fatalf("读取结果不正确: %+v", fetched)
	}
	if !reflect.DeepEqual(fetched.Document.Tokens, tokens) {
		t.Fatalf("Token 不一致:\ngot:  %+v\nwant: %+v", fetched.Document.Tokens, tokens)
	}

	newTokens := []rule.Token{
		rule.NewConditionToken(2), rule.NewOperatorToken(rule.OpIn), rule.NewValueToken("3"),
	}
	initialRevision := created.Revision
	updated, err := reopened.Update(ctx, created.ID, "持久化规则（更新）", rule.NewDocument("order", newTokens), &initialRevision)
	if err != nil {
		t.Fatalf("更新规则失败: %v", err)
	}
	if updated.Name != "持久化规则（更新）" || !reflect.DeepEqual(updated.Document.Tokens, newTokens) {
		t.Fatalf("更新结果不正确: %+v", updated)
	}
	if updated.Revision != initialRevision+1 {
		t.Fatalf("更新后修订号应递增: %+v", updated)
	}
	if _, err := reopened.Update(ctx, created.ID, "过期更新", doc, &initialRevision); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("过期修订号更新应返回 ErrConflict: %v", err)
	}

	list, err := reopened.List(ctx)
	if err != nil {
		t.Fatalf("读取列表失败: %v", err)
	}
	if len(list) != 1 || list[0].ID != created.ID || list[0].Name != updated.Name {
		t.Fatalf("读取列表不正确: %+v", list)
	}

	if err := reopened.Delete(ctx, created.ID); err != nil {
		t.Fatalf("删除规则失败: %v", err)
	}
	if _, err := reopened.Get(ctx, created.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("删除后应返回 ErrNotFound: %v", err)
	}
	if err := reopened.Delete(ctx, created.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("重复删除应返回 ErrNotFound: %v", err)
	}
	if _, err := reopened.Update(ctx, created.ID, "不存在", doc, nil); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("更新不存在规则应返回 ErrNotFound: %v", err)
	}
}
