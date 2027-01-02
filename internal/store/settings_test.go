package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/oxyuan/ruleloom/internal/store"
)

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
