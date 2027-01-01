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

	"github.com/oxyuan/ruleloom/internal/httpapi"
	"github.com/oxyuan/ruleloom/internal/rules"
	"github.com/oxyuan/ruleloom/internal/store"
)

func main() {
	addr := flag.String("addr", envOr("RULELOOM_ADDR", "127.0.0.1:8080"), "监听地址")
	dbPath := flag.String("db", envOr("RULELOOM_DB", "data/ruleloom.db"), "SQLite 数据库文件")
	webDir := flag.String("web", envOr("RULELOOM_WEB", "web/dist"), "前端构建产物目录")
	configPath := flag.String("config", envOr("RULELOOM_CONFIG", "config/ruleset.json"), "规则集配置文件")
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
	if configs, err := rules.Parse([]byte(rawConfig)); err == nil {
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
	log.Printf("RuleLoom 已启动: http://%s (数据库 %s, 前端目录 %s, 初始配置 %s, 作用域 %s)", *addr, *dbPath, *webDir, *configPath, strings.Join(scopeNames, ", "))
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
	seed, err := os.ReadFile(seedPath)
	if err != nil {
		return "", fmt.Errorf("读取初始规则配置失败: %w", err)
	}
	configs, err := rules.Parse(seed)
	if err != nil {
		return "", err
	}
	if _, err := rules.Build(configs); err != nil {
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
