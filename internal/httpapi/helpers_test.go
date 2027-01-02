package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oxyuan/ruleforge/meta"
	"github.com/oxyuan/ruleforge/rule"
	"github.com/oxyuan/ruleloom/internal/httpapi"
	"github.com/oxyuan/ruleloom/internal/store"
)

type rulePayload struct {
	Name    string       `json:"name"`
	Scope   string       `json:"scope,omitempty"`
	Tokens  []rule.Token `json:"tokens"`
	Version *int         `json:"version,omitempty"`
}

type ruleResponse struct {
	ID          int64        `json:"id"`
	Name        string       `json:"name"`
	Scope       string       `json:"scope"`
	Version     int          `json:"version"`
	Tokens      []rule.Token `json:"tokens"`
	Description string       `json:"description"`
	CreatedAt   string       `json:"createdAt"`
	UpdatedAt   string       `json:"updatedAt"`
}

type ruleVersionResponse struct {
	RuleID         int64        `json:"ruleId"`
	Version        int          `json:"version"`
	CurrentVersion int          `json:"currentVersion"`
	Name           string       `json:"name"`
	Scope          string       `json:"scope"`
	Tokens         []rule.Token `json:"tokens"`
	Description    string       `json:"description"`
	CreatedAt      string       `json:"createdAt"`
}

type errorResponse struct {
	Error      string `json:"error"`
	TokenIndex *int   `json:"tokenIndex"`
}

const defaultConfigJSON = `[
  {
    "scope": "order",
    "conditions": [
      {
        "code": 1,
        "label": "标签",
        "component": "select",
        "operators": ["=", "≠", "in", "not in"],
        "options": [
          { "value": "1", "label": "常规" },
          { "value": "2", "label": "加急" },
          { "value": "3", "label": "夜间" },
          { "value": "8", "label": "归档" }
        ],
        "contextKey": "tags"
      },
      {
        "code": 2,
        "label": "优先级",
        "component": "select",
        "operators": ["=", "≠", "in", "not in"],
        "options": [
          { "value": "1", "label": "低" },
          { "value": "2", "label": "中" },
          { "value": "3", "label": "高" },
          { "value": "8", "label": "紧急" }
        ],
        "contextKey": "priorities"
      },
      {
        "code": 3,
        "label": "状态",
        "component": "select",
        "operators": ["=", "≠", "in", "not in"],
        "options": [
          { "value": "1", "label": "待处理" },
          { "value": "2", "label": "已完成" },
          { "value": "3", "label": "已取消" }
        ],
        "contextKey": "statuses"
      },
      {
        "code": 11,
        "label": "评分",
        "component": "input",
        "operators": ["=", ">", "≥", "<", "≤"],
        "unit": "分",
        "contextKey": "scores"
      },
      {
        "code": 12,
        "label": "发生时间",
        "component": "datepicker",
        "operators": [">", "≥", "<", "≤"],
        "unit": "年月日",
        "contextKey": "occurredAt"
      }
    ]
  },
  {
    "scope": "invoice",
    "conditions": [
      {
        "code": 1,
        "label": "单据类型",
        "component": "select",
        "operators": ["=", "≠", "in", "not in"],
        "options": [
          { "value": "1", "label": "普通" },
          { "value": "2", "label": "专用" }
        ],
        "contextKey": "invoiceTypes"
      },
      {
        "code": 2,
        "label": "金额",
        "component": "input",
        "operators": ["=", ">", "≥", "<", "≤"],
        "unit": "元",
        "contextKey": "amounts"
      },
      {
        "code": 3,
        "label": "开票日期",
        "component": "datepicker",
        "operators": [">", "≥", "<", "≤"],
        "unit": "年月日",
        "contextKey": "issuedAt"
      }
    ]
  }
]`

func defaultConfigRaw(t *testing.T) string {
	t.Helper()
	return defaultConfigJSON
}

func newTestServerWithConfig(t *testing.T, config string, staticDir string) *httptest.Server {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "rules.db"))
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	if err := st.SaveConfig(context.Background(), config); err != nil {
		t.Fatalf("写入规则配置失败: %v", err)
	}
	handler, err := httpapi.NewHandler(st, staticDir)
	if err != nil {
		t.Fatalf("初始化服务失败: %v", err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(func() {
		server.Close()
		st.Close()
	})
	return server
}

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	return newTestServerWithConfig(t, defaultConfigRaw(t), "")
}

func doJSON(t *testing.T, method, url string, payload any) (int, []byte) {
	t.Helper()
	var body io.Reader
	switch value := payload.(type) {
	case nil:
	case string:
		body = strings.NewReader(value)
	default:
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatalf("序列化请求失败: %v", err)
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("读取响应失败: %v", err)
	}
	return resp.StatusCode, raw
}

func decode[T any](t *testing.T, raw []byte) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("解析响应失败: %v (%s)", err, raw)
	}
	return value
}

type scopeMetaResponse struct {
	Value      string        `json:"value"`
	ConfigList []meta.Config `json:"configList"`
	Connectors []struct {
		Value string `json:"value"`
	} `json:"connectors"`
	DataFields []struct {
		Key       string `json:"key"`
		Label     string `json:"label"`
		Component string `json:"component"`
	} `json:"dataFields"`
}
