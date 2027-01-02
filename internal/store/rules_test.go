package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/oxyuan/ruleforge/rule"
	"github.com/oxyuan/ruleloom/internal/store"
)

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
	created, err := st.Create(ctx, "持久化规则", doc, "标签 = '加急' && 状态 not in ('待处理、已完成')")
	if err != nil {
		t.Fatalf("保存规则失败: %v", err)
	}
	if created.Version != 1 {
		t.Fatalf("新建规则应为版本 1: %+v", created)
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
	initialVersion := created.Version
	updated, err := reopened.Update(ctx, created.ID, "持久化规则（更新）", rule.NewDocument("order", newTokens), "优先级 in ('高')", &initialVersion)
	if err != nil {
		t.Fatalf("更新规则失败: %v", err)
	}
	if updated.Name != "持久化规则（更新）" || !reflect.DeepEqual(updated.Document.Tokens, newTokens) {
		t.Fatalf("更新结果不正确: %+v", updated)
	}
	if updated.Version != initialVersion+1 {
		t.Fatalf("更新后版本号应递增: %+v", updated)
	}
	if _, err := reopened.Update(ctx, created.ID, "过期更新", doc, "", &initialVersion); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("过期版本号更新应返回 ErrConflict: %v", err)
	}

	versions, err := reopened.ListVersions(ctx, created.ID)
	if err != nil {
		t.Fatalf("读取版本列表失败: %v", err)
	}
	if len(versions) != 2 || versions[0].Version != 2 || versions[1].Version != 1 {
		t.Fatalf("版本列表顺序或内容不正确: %+v", versions)
	}
	original, err := reopened.GetVersion(ctx, created.ID, 1)
	if err != nil {
		t.Fatalf("读取历史版本失败: %v", err)
	}
	if original.Name != "持久化规则" || original.Description != "标签 = '加急' && 状态 not in ('待处理、已完成')" || !reflect.DeepEqual(original.Document.Tokens, tokens) {
		t.Fatalf("历史版本内容被修改: %+v", original)
	}
	latestVersion, err := reopened.GetVersion(ctx, created.ID, 2)
	if err != nil {
		t.Fatalf("读取最新版本失败: %v", err)
	}
	if latestVersion.Name != updated.Name || latestVersion.Description != "优先级 in ('高')" || !reflect.DeepEqual(latestVersion.Document.Tokens, newTokens) {
		t.Fatalf("最新版本内容不正确: %+v", latestVersion)
	}

	list, err := reopened.List(ctx)
	if err != nil {
		t.Fatalf("读取列表失败: %v", err)
	}
	if len(list) != 1 || list[0].ID != created.ID || list[0].Name != updated.Name || list[0].Version != 2 {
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
	if _, err := reopened.Update(ctx, created.ID, "不存在", doc, "", nil); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("更新不存在规则应返回 ErrNotFound: %v", err)
	}
	archivedVersion, err := reopened.GetVersion(ctx, created.ID, 1)
	if err != nil || archivedVersion.Name != "持久化规则" {
		t.Fatalf("删除规则后历史版本应仍可追溯: %+v %v", archivedVersion, err)
	}
	list, err = reopened.List(ctx)
	if err != nil || len(list) != 0 {
		t.Fatalf("删除后列表应为空: %+v %v", list, err)
	}
}
