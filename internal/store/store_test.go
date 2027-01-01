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
	updated, err := reopened.Update(ctx, created.ID, "持久化规则（更新）", rule.NewDocument("order", newTokens))
	if err != nil {
		t.Fatalf("更新规则失败: %v", err)
	}
	if updated.Name != "持久化规则（更新）" || !reflect.DeepEqual(updated.Document.Tokens, newTokens) {
		t.Fatalf("更新结果不正确: %+v", updated)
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
	if _, err := reopened.Update(ctx, created.ID, "不存在", doc); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("更新不存在规则应返回 ErrNotFound: %v", err)
	}
}
