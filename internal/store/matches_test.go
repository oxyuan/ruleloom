package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/oxyuan/ruleforge/rule"
	"github.com/oxyuan/ruleloom/internal/store"
)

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
		RuleVersion:     2,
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
		RuleID: 2, Scope: "invoice", RuleName: "失败规则", RuleVersion: 1, RuleDescription: "描述",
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
