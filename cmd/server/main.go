package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/oxyuan/ruleforge/config"
	"github.com/oxyuan/ruleloom/internal/httpapi"
	"github.com/oxyuan/ruleloom/internal/store"
)

func main() {
	addr := flag.String("addr", envOr("RULELOOM_ADDR", "127.0.0.1:8080"), "监听地址")
	dbPath := flag.String("db", envOr("RULELOOM_DB", "data/ruleloom.db"), "SQLite 数据库文件")
	webDir := flag.String("web", envOr("RULELOOM_WEB", "web/dist"), "前端构建产物目录")
	configPath := flag.String("config", envOr("RULELOOM_CONFIG", ""), "数据库无规则配置时导入的初始规则集文件")
	flag.Parse()

	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("打开数据库失败: %v", err)
	}
	defer st.Close()

	rawConfig, err := ensureConfig(st, *configPath)
	if err != nil {
		log.Fatalf("加载规则配置失败: %v", err)
	}
	handler, err := httpapi.NewHandler(st, *webDir)
	if err != nil {
		log.Fatalf("初始化规则配置失败: %v", err)
	}
	scopeNames := make([]string, 0)
	if configs, err := config.Parse([]byte(rawConfig)); err == nil {
		for _, cfg := range configs {
			scopeNames = append(scopeNames, strings.TrimSpace(cfg.Scope))
		}
	}

	server := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("服务关闭失败: %v", err)
		}
	}()
	seedLabel := strings.TrimSpace(*configPath)
	if seedLabel == "" {
		seedLabel = "内置配置"
	}
	log.Printf("RuleLoom 已启动: http://%s (数据库 %s, 前端目录 %s, 初始配置 %s, 作用域 %s)", *addr, *dbPath, *webDir, seedLabel, strings.Join(scopeNames, ", "))
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("服务启动失败: %v", err)
	}
}

func ensureConfig(st *store.Store, seedPath string) (string, error) {
	raw, err := st.GetConfig(context.Background())
	if err == nil {
		return raw, nil
	}
	if !errors.Is(err, store.ErrConfigMissing) {
		return "", err
	}
	var seed []byte
	if seedPath == "" {
		seed = []byte(defaultSeedConfig)
	} else {
		read, err := os.ReadFile(seedPath)
		if err != nil {
			return "", fmt.Errorf("读取初始规则配置失败: %w", err)
		}
		seed = read
	}
	configs, err := config.Parse(seed)
	if err != nil {
		return "", err
	}
	if _, err := config.Build(configs); err != nil {
		return "", err
	}
	if err := st.SaveConfig(context.Background(), string(seed)); err != nil {
		return "", err
	}
	return string(seed), nil
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

const defaultSeedConfig = `[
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
