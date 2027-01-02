package httpapi_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStaticServing(t *testing.T) {
	staticDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(staticDir, "assets"), 0o755); err != nil {
		t.Fatalf("创建静态目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "index.html"), []byte("<html>ruleloom-shell</html>"), 0o644); err != nil {
		t.Fatalf("写入首页失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "assets", "app.js"), []byte("console.log('ruleloom')"), 0o644); err != nil {
		t.Fatalf("写入静态资源失败: %v", err)
	}

	server := newTestServerWithConfig(t, defaultConfigRaw(t), staticDir)

	status, raw := doJSON(t, http.MethodGet, server.URL+"/", nil)
	if status != http.StatusOK || !strings.Contains(string(raw), "ruleloom-shell") {
		t.Fatalf("首页响应不正确: %d %s", status, raw)
	}
	resp, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatalf("请求首页失败: %v", err)
	}
	resp.Body.Close()
	if resp.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("首页应禁用缓存: %q", resp.Header.Get("Cache-Control"))
	}
	status, raw = doJSON(t, http.MethodGet, server.URL+"/rules/42", nil)
	if status != http.StatusOK || !strings.Contains(string(raw), "ruleloom-shell") {
		t.Fatalf("前端路由回退不正确: %d %s", status, raw)
	}
	status, raw = doJSON(t, http.MethodGet, server.URL+"/assets/app.js", nil)
	if status != http.StatusOK || !strings.Contains(string(raw), "ruleloom") {
		t.Fatalf("静态资源响应不正确: %d %s", status, raw)
	}
}
