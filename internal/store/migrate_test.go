package store_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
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
	if migrated.Name != "旧规则" || migrated.Version != 1 {
		t.Fatalf("迁移结果不正确: %+v", migrated)
	}
	version, err := st.GetVersion(context.Background(), 1, 1)
	if err != nil {
		t.Fatalf("读取迁移补齐的初始版本失败: %v", err)
	}
	if version.Name != "旧规则" || version.Scope != "order" || version.Version != 1 {
		t.Fatalf("迁移补齐的版本不正确: %+v", version)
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
		RuleID: 1, Scope: "order", RuleName: "新规则", RuleVersion: 1, RuleDescription: "描述",
	})
	if err != nil {
		t.Fatalf("迁移后写入匹配日志失败: %v", err)
	}
	if created.Scope != "order" {
		t.Fatalf("迁移后作用域未保存: %+v", created)
	}
}

func TestOpenMigratesRevisionColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy-revision.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("打开旧数据库失败: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE rules (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		document TEXT NOT NULL,
		revision INTEGER NOT NULL DEFAULT 1,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	)`); err != nil {
		t.Fatalf("创建旧规则表失败: %v", err)
	}
	doc := rule.NewDocument("order", []rule.Token{
		rule.NewConditionToken(1), rule.NewOperatorToken(rule.OpEqual), rule.NewValueToken("2"),
	})
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("序列化旧规则失败: %v", err)
	}
	if _, err := db.Exec(
		`INSERT INTO rules (name, document, revision, created_at, updated_at) VALUES ('已编辑旧规则', ?, 3, '2026-01-01T00:00:00Z', '2026-01-02T00:00:00Z')`,
		string(raw),
	); err != nil {
		t.Fatalf("写入旧规则失败: %v", err)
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
	) VALUES (1, '已编辑旧规则', 2, '旧描述', '{}', 1, 'trace', '[]', '', '2026-01-01T00:00:00Z')`); err != nil {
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
	ctx := context.Background()
	migrated, err := st.Get(ctx, 1)
	if err != nil {
		t.Fatalf("读取迁移后的规则失败: %v", err)
	}
	if migrated.Version != 3 || migrated.Name != "已编辑旧规则" {
		t.Fatalf("旧版本号迁移不正确: %+v", migrated)
	}
	version, err := st.GetVersion(ctx, 1, 3)
	if err != nil || version.Name != "已编辑旧规则" || version.Version != 3 {
		t.Fatalf("旧规则应补齐当前版本快照: %+v %v", version, err)
	}
	matches, err := st.ListMatches(ctx)
	if err != nil || len(matches) != 1 || matches[0].RuleVersion != 2 || matches[0].RuleDescription != "旧描述" {
		t.Fatalf("旧匹配日志版本号迁移不正确: %+v %v", matches, err)
	}
}
